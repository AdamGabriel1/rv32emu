package cpu_test

import (
	"testing"

	"rv32emu/internal/bus"
	"rv32emu/internal/cpu"
	as "rv32emu/internal/rvasm"
)

const base = 0x1000

func newHart(t *testing.T, words ...uint32) (*cpu.Hart, *bus.Bus) {
	t.Helper()
	ram := bus.NewMemory(base, 0x1000)
	if !ram.Program(base, as.Bytes(words...)) {
		t.Fatal("programa não cabe")
	}
	b := bus.New(ram)
	return cpu.New(b, base), b
}

// eval executa inst com x1=a, x2=b e devolve x3.
func eval(t *testing.T, inst, a, b uint32) uint32 {
	t.Helper()
	h, _ := newHart(t, inst)
	h.SetReg(1, a)
	h.SetReg(2, b)
	if ev := h.Step(); ev.Trapped {
		t.Fatalf("trap inesperado: %v", ev.Trap)
	}
	return h.Reg(3)
}

const (
	minInt = 0x80000000
	maxInt = 0x7fffffff
	neg1   = 0xffffffff
)

func TestRegisterOps(t *testing.T) {
	for _, c := range []struct {
		name             string
		inst, a, b, want uint32
	}{
		{"ADD volta", as.ADD(3, 1, 2), maxInt, 1, minInt},
		{"ADD -1", as.ADD(3, 1, 2), neg1, 1, 0},
		{"SUB volta", as.SUB(3, 1, 2), minInt, 1, maxInt},
		{"SUB ordem", as.SUB(3, 1, 2), 3, 5, 0xfffffffe},
		{"SLL", as.SLL(3, 1, 2), 1, 31, minInt},
		{"SLL usa 5 bits", as.SLL(3, 1, 2), 1, 33, 2},
		{"SRL lógico", as.SRL(3, 1, 2), minInt, 31, 1},
		{"SRL -1", as.SRL(3, 1, 2), neg1, 4, 0x0fffffff},
		{"SRL usa 5 bits", as.SRL(3, 1, 2), minInt, 32, minInt},
		{"SRA aritmético", as.SRA(3, 1, 2), minInt, 31, neg1},
		{"SRA positivo", as.SRA(3, 1, 2), maxInt, 30, 1},
		{"SRA usa 5 bits", as.SRA(3, 1, 2), minInt, 0xffffffe1, 0xc0000000},
		{"SLT min<max", as.SLT(3, 1, 2), minInt, maxInt, 1},
		{"SLT max<min", as.SLT(3, 1, 2), maxInt, minInt, 0},
		{"SLT -1<0", as.SLT(3, 1, 2), neg1, 0, 1},
		{"SLT iguais", as.SLT(3, 1, 2), neg1, neg1, 0},
		{"SLTU min<max", as.SLTU(3, 1, 2), minInt, maxInt, 0},
		{"SLTU max<min", as.SLTU(3, 1, 2), maxInt, minInt, 1},
		{"SLTU 0<-1", as.SLTU(3, 1, 2), 0, neg1, 1},
		{"XOR", as.XOR(3, 1, 2), 0xff00ff00, 0x0ff00ff0, 0xf0f0f0f0},
		{"OR", as.OR(3, 1, 2), 0xff00ff00, 0x0ff00ff0, 0xfff0fff0},
		{"AND", as.AND(3, 1, 2), 0xff00ff00, 0x0ff00ff0, 0x0f000f00},
	} {
		if got := eval(t, c.inst, c.a, c.b); got != c.want {
			t.Errorf("%s: %#x, quero %#x", c.name, got, c.want)
		}
	}
}

func TestImmediateOps(t *testing.T) {
	for _, c := range []struct {
		name          string
		inst, a, want uint32
	}{
		{"ADDI -1", as.ADDI(3, 1, -1), 0, neg1},
		{"ADDI -2048", as.ADDI(3, 1, -2048), 0, 0xfffff800},
		{"ADDI 2047", as.ADDI(3, 1, 2047), maxInt, 0x800007fe},
		{"SLTI negativo", as.SLTI(3, 1, -1), minInt, 1},
		{"SLTI positivo", as.SLTI(3, 1, -1), 0, 0},
		{"SLTIU estende sinal", as.SLTIU(3, 1, -1), 0x1000, 1},
		{"SLTIU -1<-1", as.SLTIU(3, 1, -1), neg1, 0},
		{"SLTIU seqz", as.SLTIU(3, 1, 1), 0, 1},
		{"XORI not", as.XORI(3, 1, -1), 0x0f0f0f0f, 0xf0f0f0f0},
		{"ORI", as.ORI(3, 1, -256), 0x12, 0xffffff12},
		{"ANDI", as.ANDI(3, 1, -16), 0x1234567f, 0x12345670},
		{"SLLI", as.SLLI(3, 1, 31), 3, minInt},
		{"SRLI", as.SRLI(3, 1, 31), minInt, 1},
		{"SRAI", as.SRAI(3, 1, 31), minInt, neg1},
		{"SRAI 0", as.SRAI(3, 1, 0), minInt, minInt},
		{"LUI", as.LUI(3, 0xfffff), 0, 0xfffff000},
		{"AUIPC", as.AUIPC(3, 0x80000), 0, 0x80000000 + base},
		{"AUIPC volta", as.AUIPC(3, 0xfffff), 0, 0},
	} {
		if got := eval(t, c.inst, c.a, 0); got != c.want {
			t.Errorf("%s: %#x, quero %#x", c.name, got, c.want)
		}
	}
}

func TestBranches(t *testing.T) {
	type enc func(rs1, rs2 uint32, off int32) uint32
	for _, c := range []struct {
		name  string
		op    enc
		a, b  uint32
		taken bool
	}{
		{"BEQ", as.BEQ, 5, 5, true}, {"BEQ", as.BEQ, 5, 6, false},
		{"BNE", as.BNE, 5, 6, true}, {"BNE", as.BNE, 5, 5, false},
		{"BLT", as.BLT, neg1, 1, true}, {"BLT", as.BLT, 1, neg1, false},
		{"BLT", as.BLT, minInt, maxInt, true}, {"BLT", as.BLT, 7, 7, false},
		{"BGE", as.BGE, 1, neg1, true}, {"BGE", as.BGE, minInt, 0, false},
		{"BGE", as.BGE, 7, 7, true},
		{"BLTU", as.BLTU, 1, neg1, true}, {"BLTU", as.BLTU, neg1, 1, false},
		{"BLTU", as.BLTU, minInt, maxInt, false}, {"BLTU", as.BLTU, 7, 7, false},
		{"BGEU", as.BGEU, neg1, 1, true}, {"BGEU", as.BGEU, 1, neg1, false},
		{"BGEU", as.BGEU, 7, 7, true},
	} {
		for _, off := range []int32{4094 &^ 3, -4096} {
			h, _ := newHart(t, c.op(1, 2, off))
			h.SetReg(1, c.a)
			h.SetReg(2, c.b)
			h.Step()
			want := uint32(base + 4)
			if c.taken {
				want = base + uint32(off)
			}
			if h.PC() != want {
				t.Errorf("%s(%#x,%#x) off %d: pc=%#x, quero %#x", c.name, c.a, c.b, off, h.PC(), want)
			}
		}
	}
}

func TestJumps(t *testing.T) {
	for _, off := range []int32{8, -4, -1 << 20, 1<<20 - 4, 0x800} {
		h, _ := newHart(t, as.JAL(1, off))
		h.Step()
		if h.PC() != base+uint32(off) || h.Reg(1) != base+4 {
			t.Errorf("JAL %d: pc=%#x ra=%#x", off, h.PC(), h.Reg(1))
		}
	}
	// JALR limpa o bit 0 da soma e lê rs1 antes de escrever rd.
	h, _ := newHart(t, as.JALR(1, 1, 4))
	h.SetReg(1, 0x2001)
	h.Step()
	if h.PC() != 0x2004 || h.Reg(1) != base+4 {
		t.Errorf("JALR: pc=%#x ra=%#x", h.PC(), h.Reg(1))
	}
	h, _ = newHart(t, as.JALR(0, 1, -1))
	h.SetReg(1, 0x2002)
	h.Step()
	if h.PC() != 0x2000 {
		t.Errorf("JALR com soma ímpar: pc=%#x", h.PC())
	}
}

func TestLoadsAndStores(t *testing.T) {
	const addr = base + 0x800
	for _, c := range []struct {
		name       string
		inst, want uint32
	}{
		{"LB", as.LB(3, 1, 0), 0xffffff80}, {"LBU", as.LBU(3, 1, 0), 0x80},
		{"LB +", as.LB(3, 1, 1), 0x7f}, {"LB desalinhado ok", as.LB(3, 1, 3), 0xffffff90},
		{"LH", as.LH(3, 1, 2), 0xffff9012}, {"LHU", as.LHU(3, 1, 2), 0x9012},
		{"LH +", as.LH(3, 1, 0), 0x7f80}, {"LW", as.LW(3, 1, 0), 0x90127f80},
	} {
		h, b := newHart(t, c.inst)
		b.Store(addr, 4, 0x90127f80)
		h.SetReg(1, addr)
		h.Step()
		if h.Reg(3) != c.want {
			t.Errorf("%s: %#x, quero %#x", c.name, h.Reg(3), c.want)
		}
	}
	for _, c := range []struct {
		name       string
		inst, want uint32
	}{
		{"SB", as.SB(2, 1, -4), 0x111111dd}, {"SH", as.SH(2, 1, -4), 0x1111ccdd},
		{"SH alto", as.SH(2, 1, -2), 0xccdd1111}, {"SW", as.SW(2, 1, -4), 0xaabbccdd},
	} {
		h, b := newHart(t, c.inst)
		b.Store(addr, 4, 0x11111111)
		h.SetReg(1, addr+4)
		h.SetReg(2, 0xaabbccdd)
		h.Step()
		if v, _ := b.Load(addr, 4); v != c.want {
			t.Errorf("%s: %#x, quero %#x", c.name, v, c.want)
		}
	}
}

func TestX0IsImmutable(t *testing.T) {
	for _, inst := range []uint32{
		as.ADDI(0, 1, 5), as.ADD(0, 1, 1), as.LUI(0, 0xfffff), as.AUIPC(0, 1),
		as.JAL(0, 8), as.JALR(0, 1, 0), as.LW(0, 1, 0), as.CSRRS(0, cpu.CSRMisa, 0),
	} {
		h, _ := newHart(t, inst, as.ADD(3, 0, 0))
		h.SetReg(1, base+0x100)
		h.SetReg(0, 0xdead) // a API também não pode alterar x0
		ev := h.Step()
		if h.Reg(0) != 0 || ev.RegWritten || ev.Trapped {
			t.Errorf("%08x: x0=%#x evento=%+v", inst, h.Reg(0), ev)
		}
	}
}

func TestFenceAndWFIAreNops(t *testing.T) {
	// A segunda FENCE tem campos reservados preenchidos.
	h, _ := newHart(t, as.FENCE, as.FENCE|0xf0000000|5<<15|6<<7, as.WFI)
	for i := 0; i < 3; i++ {
		if ev := h.Step(); ev.Trapped || ev.RegWritten {
			t.Fatalf("passo %d: %+v", i, ev)
		}
	}
	if h.PC() != base+12 {
		t.Errorf("pc=%#x", h.PC())
	}
}

func TestIllegalEncodings(t *testing.T) {
	for name, w := range map[string]uint32{
		"zeros": 0, "uns": neg1,
		"MUL":             as.R(1, 2, 1, 0, 3, 0x33),
		"SUB com funct3":  as.R(0x20, 2, 1, 1, 3, 0x33),
		"SLLI shamt[5]":   as.R(1, 0, 1, 1, 3, 0x13),
		"SLLI funct7":     as.R(0x20, 1, 1, 1, 3, 0x13),
		"SRAI funct7":     as.R(0x21, 1, 1, 5, 3, 0x13),
		"LD":              as.I(0, 1, 3, 3, 0x03),
		"LWU":             as.I(0, 1, 6, 3, 0x03),
		"SD":              as.S(0, 2, 1, 3, 0x23),
		"branch funct3=2": as.B(8, 2, 1, 2),
		"JALR funct3=1":   as.I(0, 1, 1, 3, 0x67),
		"FENCE.I":         0x0000100f,
		"ECALL com rd":    as.ECALL | 1<<7,
		"SRET":            0x10200073,
		"FLW":             as.I(0, 1, 2, 3, 0x07),
		"AMO":             as.R(0, 2, 1, 2, 3, 0x2f),
		"C.NOP":           0x00000001,
	} {
		h, _ := newHart(t, w)
		ev := h.Step()
		if !ev.Trapped || ev.Trap != (cpu.Trap{Cause: cpu.CauseIllegal, PC: base, Value: w}) {
			t.Errorf("%s: %+v", name, ev)
		}
	}
}
