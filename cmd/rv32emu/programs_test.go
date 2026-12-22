package main

import (
	"bytes"
	"testing"

	"rv32emu/internal/bus"
	"rv32emu/internal/cpu"
	"rv32emu/internal/loader"
	as "rv32emu/internal/rvasm"
)

const ramBase = 0x80000000

// words junta instruções avulsas e blocos.
func words(parts ...any) []uint32 {
	var out []uint32
	for _, p := range parts {
		switch p := p.(type) {
		case uint32:
			out = append(out, p)
		case []uint32:
			out = append(out, p...)
		}
	}
	return out
}

// exitWith encerra via tohost com o código que está em reg. Usa t1 e t2.
func exitWith(reg uint32) []uint32 {
	return []uint32{
		as.SLLI(as.T1, reg, 1),
		as.ORI(as.T1, as.T1, 1),
		as.LUI(as.T2, bus.ExitBase>>12),
		as.SW(as.T1, as.T2, 0),
	}
}

func boot(t *testing.T, image []byte, rx string) (*machine, *bytes.Buffer) {
	t.Helper()
	img, err := loader.ParseBin(image, ramBase)
	if err != nil {
		t.Fatal(err)
	}
	var tx bytes.Buffer
	m, err := newMachine(img, ramBase, &tx, []byte(rx))
	if err != nil {
		t.Fatal(err)
	}
	return m, &tx
}

func runToHalt(t *testing.T, m *machine, want string) {
	t.Helper()
	for i := 0; i < 100000 && !m.hart.Halted(); i++ {
		m.hart.Step()
	}
	if got := m.hart.Halt().String(); got != want {
		t.Fatalf("parada %q em pc=%#x, quero %q", got, m.hart.PC(), want)
	}
}

func TestFibonacci(t *testing.T) {
	m, _ := boot(t, as.Bytes(words(
		as.ADDI(as.A0, as.Zero, 0),
		as.ADDI(as.A1, as.Zero, 1),
		as.ADDI(as.T0, as.Zero, 24),
		// laço:
		as.ADD(as.A2, as.A0, as.A1),
		as.ADDI(as.A0, as.A1, 0),
		as.ADDI(as.A1, as.A2, 0),
		as.ADDI(as.T0, as.T0, -1),
		as.BNE(as.T0, as.Zero, -16),
		exitWith(as.A0),
	)...), "")
	runToHalt(t, m, "exit code=46368") // F(24)
}

// Fibonacci recursivo: exercita pilha, JAL e JALR.
func TestRecursiveFibonacci(t *testing.T) {
	m, _ := boot(t, as.Bytes(words(
		as.AUIPC(as.SP, 1),
		as.ADDI(as.A0, as.Zero, 10),
		as.JAL(as.RA, 20),
		exitWith(as.A0),
		// fib(a0), em 0x1c:
		as.SLTI(as.T0, as.A0, 2),
		as.BEQ(as.T0, as.Zero, 8),
		as.JALR(as.Zero, as.RA, 0),
		as.ADDI(as.SP, as.SP, -12),
		as.SW(as.RA, as.SP, 0),
		as.SW(as.A0, as.SP, 4),
		as.ADDI(as.A0, as.A0, -1),
		as.JAL(as.RA, -28),
		as.SW(as.A0, as.SP, 8),
		as.LW(as.A0, as.SP, 4),
		as.ADDI(as.A0, as.A0, -2),
		as.JAL(as.RA, -44),
		as.LW(as.T0, as.SP, 8),
		as.ADD(as.A0, as.A0, as.T0),
		as.LW(as.RA, as.SP, 0),
		as.ADDI(as.SP, as.SP, 12),
		as.JALR(as.Zero, as.RA, 0),
	)...), "")
	runToHalt(t, m, "exit code=55")
}

func TestMemcpy(t *testing.T) {
	const srcOff, dstOff = 0x100, 0x203 // destino desalinhado: cópia por byte
	msg := []byte("copiando \x00\x80\xff bytes")
	image := make([]byte, srcOff+len(msg))
	copy(image, as.Bytes(words(
		as.AUIPC(as.S0, 0),
		as.ADDI(as.A0, as.S0, dstOff),
		as.ADDI(as.A1, as.S0, srcOff),
		as.ADDI(as.A2, as.Zero, int32(len(msg))),
		// laço:
		as.LBU(as.T0, as.A1, 0),
		as.SB(as.T0, as.A0, 0),
		as.ADDI(as.A0, as.A0, 1),
		as.ADDI(as.A1, as.A1, 1),
		as.ADDI(as.A2, as.A2, -1),
		as.BLT(as.Zero, as.A2, -20),
		exitWith(as.Zero),
	)...))
	copy(image[srcOff:], msg)
	m, _ := boot(t, image, "")
	runToHalt(t, m, "exit code=0")
	for i, want := range append(msg, 0) { // o byte seguinte fica intacto
		if v, _ := m.bus.Peek(ramBase+dstOff+uint32(i), 1); byte(v) != want {
			t.Errorf("byte %d = %#x, quero %#x", i, v, want)
		}
	}
}

func TestVectorSum(t *testing.T) {
	image := make([]byte, 0x80)
	copy(image, as.Bytes(words(
		as.AUIPC(as.A1, 0),
		as.ADDI(as.A1, as.A1, 0x80),
		as.ADDI(as.A2, as.A1, 5*4),
		as.ADDI(as.A0, as.Zero, 0),
		// laço:
		as.LW(as.T0, as.A1, 0),
		as.ADD(as.A0, as.A0, as.T0),
		as.ADDI(as.A1, as.A1, 4),
		as.BLTU(as.A1, as.A2, -12),
		exitWith(as.A0),
	)...))
	minus7 := ^uint32(6)
	m, _ := boot(t, append(image, as.Bytes(10, minus7, 100000, 0x80000000, 0x80000001)...), "")
	runToHalt(t, m, "exit code=100004")
}

const helloText = "Olá, RV32I!\n"

// helloProgram espera a UART ficar livre, imprime helloText e sai com código 3.
func helloProgram() []byte {
	code := words(
		as.AUIPC(as.A0, 0),
		as.ADDI(as.A0, as.A0, 0x40),
		as.LUI(as.A1, bus.UARTBase>>12),
		// laço:
		as.LBU(as.T0, as.A0, 0),
		as.BEQ(as.T0, as.Zero, 28),
		as.LBU(as.T1, as.A1, 5),
		as.ANDI(as.T1, as.T1, 0x20),
		as.BEQ(as.T1, as.Zero, -8),
		as.SB(as.T0, as.A1, 0),
		as.ADDI(as.A0, as.A0, 1),
		as.JAL(as.Zero, -28),
		// fim:
		as.ADDI(as.A0, as.Zero, 3),
		exitWith(as.A0),
	)
	return append(as.Bytes(code...), helloText+"\x00"...)
}

func TestUARTHello(t *testing.T) {
	m, tx := boot(t, helloProgram(), "")
	runToHalt(t, m, "exit code=3")
	if tx.String() != helloText {
		t.Errorf("UART = %q", tx.String())
	}
}

func TestUARTEcho(t *testing.T) {
	m, tx := boot(t, as.Bytes(words(
		as.LUI(as.A1, bus.UARTBase>>12),
		// laço:
		as.LBU(as.T0, as.A1, 5),
		as.ANDI(as.T0, as.T0, 1),
		as.BEQ(as.T0, as.Zero, 16),
		as.LBU(as.T0, as.A1, 0),
		as.SB(as.T0, as.A1, 0),
		as.JAL(as.Zero, -20),
		exitWith(as.Zero),
	)...), "eco\x00\xff")
	runToHalt(t, m, "exit code=0")
	if tx.String() != "eco\x00\xff" {
		t.Errorf("UART = %q", tx.String())
	}
}

func TestCountersMMIO(t *testing.T) {
	m, _ := boot(t, as.Bytes(words(
		as.LUI(as.A1, bus.CountersBase>>12),
		as.LW(as.A2, as.A1, 0),
		as.LW(as.A3, as.A1, 8),
		as.SW(as.Zero, as.A1, 0),
	)...), "")
	runToHalt(t, m, "unhandled-trap mcause=7 mepc=0x8000000c mtval=0x10002000")
	if m.hart.Reg(as.A2) != 1 || m.hart.Reg(as.A3) != 2 {
		t.Errorf("cycle=%d instret=%d", m.hart.Reg(as.A2), m.hart.Reg(as.A3))
	}
}

// Um tratador real atende ECALL, pula a instrução e retorna com MRET.
func TestTrapHandlerRoundTrip(t *testing.T) {
	m, _ := boot(t, as.Bytes(words(
		as.AUIPC(as.T0, 0),
		as.ADDI(as.T0, as.T0, 40),
		as.CSRRW(as.Zero, cpu.CSRMtvec, as.T0),
		as.ECALL,
		as.EBREAK,
		uint32(0xffffffff),
		exitWith(as.A0),
		// tratador, em 40: a0 = a0*16 + mcause; mepc += 4
		as.SLLI(as.A0, as.A0, 4),
		as.CSRRS(as.T0, cpu.CSRMcause, as.Zero),
		as.ADD(as.A0, as.A0, as.T0),
		as.CSRRS(as.T0, cpu.CSRMepc, as.Zero),
		as.ADDI(as.T0, as.T0, 4),
		as.CSRRW(as.Zero, cpu.CSRMepc, as.T0),
		as.MRET,
	)...), "")
	runToHalt(t, m, "exit code=2866") // 0xb32: causas 11, 3 e 2
}
