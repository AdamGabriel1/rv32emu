package cpu

import "testing"

type ram map[uint32]uint32

func (r ram) Load(a, _ uint32) (uint32, bool) { return r[a], true }
func (r ram) Store(a, _, v uint32) bool       { r[a] = v; return true }
func (r ram) Peek(a, _ uint32) (uint32, bool) { return r[a], true }

// Os casos que a suíte oficial cobre ficam em scripts/riscv-tests.sh; aqui vão
// os que dão pânico em Go se mal tratados e a regra da reserva.
func TestDivisionEdgeCasesAndReservation(t *testing.T) {
	const minInt = 0x80000000
	for _, c := range []struct {
		op         Op
		a, b, want uint32
	}{
		{DIV, minInt, ^uint32(0), minInt}, {REM, minInt, ^uint32(0), 0},
		{DIV, 7, 0, ^uint32(0)}, {DIVU, 7, 0, ^uint32(0)}, {REM, 7, 0, 7}, {REMU, 7, 0, 7},
		{MULHSU, ^uint32(0), ^uint32(0), ^uint32(0)},
	} {
		h := New(ram{}, 0)
		h.SetReg(1, c.a)
		h.SetReg(2, c.b)
		h.exec(Inst{Op: c.op, Rd: 3, Rs1: 1, Rs2: 2}, &Event{})
		if h.Reg(3) != c.want {
			t.Errorf("%s 0x%x, 0x%x = 0x%x, quer 0x%x", c.op, c.a, c.b, h.Reg(3), c.want)
		}
	}

	m := ram{0x100: 5}
	h := New(m, 0)
	sc := func() uint32 { rd, _, _ := h.atomic(SCW, 0x100, 9, &Event{}); return rd }
	if sc() != 1 || m[0x100] != 5 {
		t.Error("SC sem LR não pode gravar")
	}
	h.atomic(LRW, 0x100, 0, &Event{})
	h.trap(Trap{}, &Event{})
	if sc() != 1 {
		t.Error("um trap desfaz a reserva")
	}
	h = New(m, 0)
	h.atomic(LRW, 0x100, 0, &Event{})
	if sc() != 0 || m[0x100] != 9 || sc() != 1 {
		t.Error("SC grava uma vez depois do LR")
	}
}
