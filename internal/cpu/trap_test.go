package cpu_test

import (
	"testing"

	"rv32emu/internal/cpu"
	as "rv32emu/internal/rvasm"
)

const handler = base + 0x200

func csr(t *testing.T, h *cpu.Hart, addr uint32) uint32 {
	t.Helper()
	v, ok := h.CSR(addr)
	if !ok {
		t.Fatalf("CSR %#x inexistente", addr)
	}
	return v
}

// TestTrapsVectorToMtvec cobre cada causa, em pc = base+12, com MIE ligado.
func TestTrapsVectorToMtvec(t *testing.T) {
	for _, c := range []struct {
		name             string
		inst, x1         uint32
		cause, wantMtval uint32
	}{
		{"ECALL", as.ECALL, 0, cpu.CauseEcallM, 0},
		{"EBREAK", as.EBREAK, 0, cpu.CauseBreakpoint, 0},
		{"ilegal", 0xffffffff, 0, cpu.CauseIllegal, 0xffffffff},
		{"LH ímpar", as.LH(3, 1, 0), base + 1, cpu.CauseLoadMisaligned, base + 1},
		{"LW mod 2", as.LW(3, 1, 2), base, cpu.CauseLoadMisaligned, base + 2},
		{"SH ímpar", as.SH(3, 1, 1), base, cpu.CauseStoreMisaligned, base + 1},
		{"SW mod 1", as.SW(3, 1, 0), base + 3, cpu.CauseStoreMisaligned, base + 3},
		{"LW não mapeado", as.LW(3, 1, 0), 0x40000000, cpu.CauseLoadAccess, 0x40000000},
		{"SW não mapeado", as.SW(3, 1, 0), 0x40000000, cpu.CauseStoreAccess, 0x40000000},
		{"desalinhado e não mapeado", as.LW(3, 1, 1), 0x40000000, cpu.CauseLoadMisaligned, 0x40000001},
		{"JAL desalinhado", as.JAL(3, 6), 0, cpu.CauseInstMisaligned, base + 12 + 6},
		{"JALR desalinhado", as.JALR(3, 1, 0), base + 2, cpu.CauseInstMisaligned, base + 2},
		{"BEQ desalinhado", as.BEQ(0, 0, 6), 0, cpu.CauseInstMisaligned, base + 12 + 6},
		{"CSR inexistente", as.CSRRW(3, 0x7ff, 0), 0, cpu.CauseIllegal, as.CSRRW(3, 0x7ff, 0)},
		{"CSR somente leitura", as.CSRRW(3, cpu.CSRCycle, 0), 0, cpu.CauseIllegal, as.CSRRW(3, cpu.CSRCycle, 0)},
	} {
		h, _ := newHart(t,
			as.ADDI(5, 6, 1), // mtvec com bit 0 ligado: deve ser descartado
			as.CSRRW(0, cpu.CSRMtvec, 5),
			as.CSRRWI(0, cpu.CSRMstatus, 8),
			c.inst)
		h.SetReg(6, handler)
		h.SetReg(1, c.x1)
		h.SetReg(3, 0x5a5a5a5a)
		for i := 0; i < 3; i++ {
			h.Step()
		}
		ev := h.Step()
		if !ev.Trapped || h.Halted() || h.PC() != handler {
			t.Errorf("%s: trapped=%v halt=%v pc=%#x", c.name, ev.Trapped, h.Halt(), h.PC())
			continue
		}
		if got := [3]uint32{csr(t, h, cpu.CSRMcause), csr(t, h, cpu.CSRMepc), csr(t, h, cpu.CSRMtval)}; got != [3]uint32{c.cause, base + 12, c.wantMtval} {
			t.Errorf("%s: mcause,mepc,mtval = %#x", c.name, got)
		}
		if s := csr(t, h, cpu.CSRMstatus); s != 0x1880 {
			t.Errorf("%s: mstatus=%#x, quero MPIE=1 MIE=0 MPP=3", c.name, s)
		}
		if h.Reg(3) != 0x5a5a5a5a {
			t.Errorf("%s: rd alterado para %#x", c.name, h.Reg(3))
		}
		if cycle, instret := h.Counters(); cycle != 4 || instret != 3 {
			t.Errorf("%s: cycle=%d instret=%d", c.name, cycle, instret)
		}
	}
}

func TestBranchNotTakenIgnoresMisalignedTarget(t *testing.T) {
	h, _ := newHart(t, as.BNE(0, 0, 6))
	if ev := h.Step(); ev.Trapped || h.PC() != base+4 {
		t.Errorf("evento=%+v pc=%#x", ev, h.PC())
	}
}

func TestFetchFault(t *testing.T) {
	h, _ := newHart(t, as.CSRRW(0, cpu.CSRMtvec, 6), as.JALR(0, 1, 0))
	h.SetReg(6, handler)
	h.SetReg(1, 0x40000000)
	h.Step()
	h.Step()
	ev := h.Step()
	if ev.Fetched || ev.Trap != (cpu.Trap{Cause: cpu.CauseInstAccess, PC: 0x40000000, Value: 0x40000000}) || h.PC() != handler {
		t.Errorf("evento=%+v pc=%#x", ev, h.PC())
	}
}

func TestMretRestoresState(t *testing.T) {
	h, _ := newHart(t, as.CSRRW(0, cpu.CSRMepc, 1), as.CSRRW(0, cpu.CSRMstatus, 2), as.MRET)
	h.SetReg(1, base+0x103) // bits 1:0 de mepc são descartados
	h.SetReg(2, 0x80)       // MPIE=1, MIE=0
	for i := 0; i < 3; i++ {
		h.Step()
	}
	if h.PC() != base+0x100 || csr(t, h, cpu.CSRMstatus) != 0x1888 {
		t.Errorf("pc=%#x mstatus=%#x", h.PC(), csr(t, h, cpu.CSRMstatus))
	}
}

func TestCSROperations(t *testing.T) {
	h, _ := newHart(t,
		as.CSRRW(3, cpu.CSRMscratch, 1),
		as.CSRRS(4, cpu.CSRMscratch, 2),
		as.CSRRC(5, cpu.CSRMscratch, 1),
		as.CSRRWI(6, cpu.CSRMscratch, 31),
		as.CSRRSI(7, cpu.CSRMscratch, 0),
		as.CSRRCI(8, cpu.CSRMscratch, 1),
		as.CSRRS(9, cpu.CSRMscratch, 0),
		as.CSRRS(10, cpu.CSRMisa, 1), // escrita em misa é ignorada
		as.CSRRS(11, cpu.CSRMisa, 0),
		as.CSRRS(12, cpu.CSRCycle, 0),
		as.CSRRS(13, cpu.CSRInstret, 0),
		as.CSRRW(1, cpu.CSRMscratch, 1), // rd == rs1: troca
	)
	h.SetReg(1, 0xf0)
	h.SetReg(2, 0x0f)
	for i := 0; i < 12; i++ {
		if ev := h.Step(); ev.Trapped {
			t.Fatalf("passo %d: %v", i, ev.Trap)
		}
	}
	for r, want := range map[uint8]uint32{
		3: 0, 4: 0xf0, 5: 0xff, 6: 0x0f, 7: 31, 8: 31, 9: 30,
		10: 0x40001101, 11: 0x40001101, 12: 9, 13: 10, 1: 30,
	} {
		if h.Reg(r) != want {
			t.Errorf("x%d=%#x, quero %#x", r, h.Reg(r), want)
		}
	}
	if v := csr(t, h, cpu.CSRMscratch); v != 0xf0 {
		t.Errorf("mscratch=%#x", v)
	}
}

func TestHaltConditions(t *testing.T) {
	for _, c := range []struct {
		name  string
		words []uint32
		steps int
		want  string
		pc    uint32
	}{
		{"sem mtvec", []uint32{as.ECALL}, 1, "unhandled-trap mcause=11 mepc=0x00001000 mtval=0x00000000", base},
		{"tratador defeituoso", []uint32{as.CSRRW(0, cpu.CSRMtvec, 6), as.ECALL}, 3,
			"trap-loop mcause=2 mepc=0x00001200 mtval=0x00000000", handler},
		{"jal para si", []uint32{as.JAL(0, 0)}, 1, "infinite-loop", base},
		{"desvio para si", []uint32{as.BEQ(0, 0, 0)}, 1, "infinite-loop", base},
		{"desvio não tomado", []uint32{as.BNE(0, 0, 0)}, 1, "running", base + 4},
		{"jalr para si", []uint32{as.AUIPC(1, 0), as.JALR(0, 1, 4)}, 2, "infinite-loop", base + 4},
		{"jalr muda o alvo", []uint32{as.AUIPC(1, 0), as.JALR(1, 1, 4)}, 2, "running", base + 4},
	} {
		h, _ := newHart(t, c.words...)
		h.SetReg(6, handler)
		for i := 0; i < c.steps; i++ {
			h.Step()
		}
		if got := h.Halt().String(); got != c.want || h.PC() != c.pc {
			t.Errorf("%s: %q pc=%#x", c.name, got, h.PC())
		}
	}
	h, _ := newHart(t, as.ECALL)
	h.Step()
	if csr(t, h, cpu.CSRMcause) != cpu.CauseEcallM {
		t.Error("CSRs devem ser atualizados mesmo sem tratador")
	}
	if ev := h.Step(); ev != (cpu.Event{}) {
		t.Errorf("HART parada executou: %+v", ev)
	}
}

func TestEvents(t *testing.T) {
	h, _ := newHart(t, as.ADDI(1, 0, -1), as.SH(1, 2, 0))
	h.SetReg(2, base+0x100)
	if ev := h.Step(); ev.Seq != 1 || ev.PC != base || !ev.RegWritten || ev.Reg != 1 || ev.RegValue != neg1 {
		t.Errorf("ADDI: %+v", ev)
	}
	if ev := h.Step(); ev.Seq != 2 || ev.RegWritten || ev.StoreSize != 2 || ev.StoreAddr != base+0x100 || ev.StoreValue != 0xffff {
		t.Errorf("SH: %+v", ev)
	}
}
