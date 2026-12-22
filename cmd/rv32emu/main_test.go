package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	as "rv32emu/internal/rvasm"
)

func imageFile(t *testing.T, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "prog.bin")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func runCLI(stdin string, args ...string) (code int, stdout, stderr string) {
	var o, e bytes.Buffer
	code = cli(args, strings.NewReader(stdin), &o, &e)
	return code, o.String(), e.String()
}

func TestRunCommand(t *testing.T) {
	img := imageFile(t, helloProgram())
	code, out, errs := runCLI("", "run", img)
	if code != 3 || out != helloText || !strings.HasPrefix(errs, "halt: exit code=3 pc=0x80000040 steps=") {
		t.Errorf("code=%d out=%q err=%q", code, out, errs)
	}

	dest := filepath.Join(t.TempDir(), "uart.txt")
	code, out, _ = runCLI("", "run", "--uart-out", dest, img)
	got, err := os.ReadFile(dest)
	if err != nil || code != 3 || out != "" || string(got) != helloText {
		t.Errorf("--uart-out: code=%d out=%q arquivo=%q err=%v", code, out, got, err)
	}
}

func TestRunTraceIsExactAndDeterministic(t *testing.T) {
	img := imageFile(t, as.Bytes(as.LUI(as.A0, 0x80000), as.ADDI(as.A1, as.Zero, -1),
		as.SB(as.A1, as.A0, 64), as.BEQ(as.Zero, as.Zero, 4), as.ECALL))
	const want = `#1 80000000: 80000537  lui     a0, 0x80000 ; a0=0x80000000
#2 80000004: fff00593  addi    a1, zero, -1 ; a1=0xffffffff
#3 80000008: 04b50023  sb      a1, 64(a0) ; [0x80000040]=0xff
#4 8000000c: 00000263  beq     zero, zero, 0x80000010
#5 80000010: 00000073  ecall ; trap mcause=11 mepc=0x80000010 mtval=0x00000000
halt: unhandled-trap mcause=11 mepc=0x80000010 mtval=0x00000000 pc=0x80000010 steps=5
`
	for i := 0; i < 2; i++ {
		if code, _, errs := runCLI("", "run", img, "--trace"); code != exitHalted || errs != want {
			t.Errorf("code=%d trace:\n%s", code, errs)
		}
	}
}

func TestRunLimitsAndExitCodes(t *testing.T) {
	loop := imageFile(t, as.Bytes(as.ADDI(as.A0, as.A0, 1), as.JAL(as.Zero, -4)))
	if code, _, errs := runCLI("", "run", loop, "--max-steps", "7"); code != exitMaxSteps || errs != "halt: max-steps pc=0x80000004 steps=7\n" {
		t.Errorf("max-steps: %d %q", code, errs)
	}
	big := imageFile(t, as.Bytes(words(as.ADDI(as.A0, as.Zero, 256), exitWith(as.A0))...))
	if code, _, _ := runCLI("", "run", big); code != 255 {
		t.Errorf("código 256 deve saturar em 255, veio %d", code)
	}
	if code, _, _ := runCLI("", "run", big, "--base", "0x10000"); code != 255 {
		t.Errorf("--base alternativo: %d", code)
	}
}

func TestCLIErrors(t *testing.T) {
	img := imageFile(t, []byte{1, 2, 3, 4})
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{nil, exitUsage, "uso:"},
		{[]string{"voar"}, exitUsage, "comando desconhecido"},
		{[]string{"run"}, exitUsage, "falta a imagem"},
		{[]string{"run", img, "outro"}, exitUsage, "argumento inesperado"},
		{[]string{"run", img, "--base", "0x100000000"}, exitUsage, "endereço de 32 bits inválido"},
		{[]string{"run", img, "--max-steps", "-1"}, exitUsage, "max-steps"},
		{[]string{"disasm", img, "--trace"}, exitUsage, "trace"},
		{[]string{"run", img + ".nada"}, exitFailure, "rv32emu: loader: io:"},
		{[]string{"run", img, "--base", "2"}, exitFailure, "rv32emu: loader: bad-entry:"},
		{[]string{"run", img, "--base", "0x0ffff000"}, exitFailure, "sobrepõe"},
		{[]string{"run", img, "--uart-in", img + ".nada"}, exitFailure, "rv32emu: open"},
	} {
		if code, _, errs := runCLI("", c.args...); code != c.code || !strings.Contains(errs, c.want) {
			t.Errorf("%v: code=%d err=%q", c.args, code, errs)
		}
	}
	if code, out, _ := runCLI("", "run", "--help"); code != exitOK || !strings.HasPrefix(out, "uso:") {
		t.Errorf("--help: %d %q", code, out)
	}
}

func TestDisasmCommand(t *testing.T) {
	img := imageFile(t, append(as.Bytes(as.ADDI(1, 0, 5), as.JAL(0, -4)), 0xaa, 0xbb))
	const want = `00001000: 00500093  addi    ra, zero, 5
00001004: ffdff06f  jal     zero, 0x00001000
00001008: aa        .byte   0xaa
00001009: bb        .byte   0xbb
`
	if _, out, errs := runCLI("", "disasm", img, "--base", "0x1000"); out != want {
		t.Errorf("saída:\n%s%s", out, errs)
	}
	if _, out, _ := runCLI("", "disasm", img, "--count", "1", "--base", "4096"); out != want[:strings.Index(want, "\n")+1] {
		t.Errorf("--count 1:\n%s", out)
	}
}

func TestDebugSession(t *testing.T) {
	img := imageFile(t, as.Bytes(words(
		as.ADDI(as.A0, as.Zero, 2),
		as.ADDI(as.A0, as.A0, -1), // 0x80000004
		as.BNE(as.A0, as.Zero, -4),
		exitWith(as.A0),
	)...))
	session := strings.Join([]string{
		"break 80000008", "continue", "c", "del 0x80000008", "s", "regs",
		"mem 80000000 18", "mem 10000000 2", "dis 80000004 2",
		"", "break 80000002", "break xyz", "del 80000000", "mem 80000000 0", "mem 0", "pular",
		"c", "step", "q", "regs",
	}, "\n")
	code, out, errs := runCLI(session, "debug", img)
	const want = `80000000: 00200513  addi    a0, zero, 2
(rv32) breakpoint em 0x80000008
(rv32) breakpoint em 0x80000008
80000008: fe051ee3  bne     a0, zero, 0x80000004
(rv32) breakpoint em 0x80000008
80000008: fe051ee3  bne     a0, zero, 0x80000004
(rv32) breakpoint removido de 0x80000008
(rv32) #5 80000008: fe051ee3  bne     a0, zero, 0x80000004
8000000c: 00151313  slli    t1, a0, 1
(rv32) pc        = 0x8000000c
x0(zero)  = 0x00000000  x1(ra)    = 0x00000000  x2(sp)    = 0x00000000  x3(gp)    = 0x00000000
x4(tp)    = 0x00000000  x5(t0)    = 0x00000000  x6(t1)    = 0x00000000  x7(t2)    = 0x00000000
x8(s0)    = 0x00000000  x9(s1)    = 0x00000000  x10(a0)   = 0x00000000  x11(a1)   = 0x00000000
x12(a2)   = 0x00000000  x13(a3)   = 0x00000000  x14(a4)   = 0x00000000  x15(a5)   = 0x00000000
x16(a6)   = 0x00000000  x17(a7)   = 0x00000000  x18(s2)   = 0x00000000  x19(s3)   = 0x00000000
x20(s4)   = 0x00000000  x21(s5)   = 0x00000000  x22(s6)   = 0x00000000  x23(s7)   = 0x00000000
x24(s8)   = 0x00000000  x25(s9)   = 0x00000000  x26(s10)  = 0x00000000  x27(s11)  = 0x00000000
x28(t3)   = 0x00000000  x29(t4)   = 0x00000000  x30(t5)   = 0x00000000  x31(t6)   = 0x00000000
(rv32) 80000000: 13 05 20 00 13 05 f5 ff e3 1e 05 fe 13 13 15 00
80000010: 13 63
(rv32) 10000000: ?? ??
(rv32) 80000004: fff50513  addi    a0, a0, -1
80000008: fe051ee3  bne     a0, zero, 0x80000004
(rv32) (rv32) erro: endereço 0x80000002 não é múltiplo de 4
(rv32) erro: endereço hexadecimal inválido "xyz"
(rv32) erro: não há breakpoint em 0x80000000
(rv32) erro: quantidade inválida "0" (1 a 65536)
(rv32) erro: mem espera 2 argumento(s)
(rv32) erro: comando desconhecido "pular" (use help)
(rv32) halt: exit code=0 pc=0x8000001c
(rv32) erro: HART parada: exit code=0
(rv32) `
	if code != exitOK || errs != "" || out != want {
		t.Errorf("code=%d err=%q saída:\n%s", code, errs, out)
	}
}

func TestDebugEndsAtEOF(t *testing.T) {
	img := imageFile(t, as.Bytes(as.EBREAK))
	code, out, _ := runCLI("s\n", "debug", img)
	if code != exitOK || !strings.Contains(out, "halt: unhandled-trap mcause=3") {
		t.Errorf("code=%d out=%q", code, out)
	}
}
