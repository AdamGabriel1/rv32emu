package disasm

import (
	"testing"

	as "rv32emu/internal/rvasm"
)

// Codificação → texto, com pc = 0x80000000.
func TestInst(t *testing.T) {
	for _, c := range []struct {
		raw  uint32
		want string
	}{
		{as.LUI(as.A0, 0xfffff), "lui     a0, 0xfffff"},
		{as.AUIPC(as.SP, 1), "auipc   sp, 0x1"},
		{as.JAL(as.RA, -4), "jal     ra, 0x7ffffffc"},
		{as.JAL(as.Zero, 1<<20-2), "jal     zero, 0x800ffffe"},
		{as.JALR(as.Zero, as.RA, -2048), "jalr    zero, -2048(ra)"},
		{as.BEQ(as.A0, as.A1, 16), "beq     a0, a1, 0x80000010"},
		{as.BNE(as.A0, as.A1, -4096), "bne     a0, a1, 0x7ffff000"},
		{as.BLT(as.A0, as.A1, 4094), "blt     a0, a1, 0x80000ffe"},
		{as.BGE(31, 30, 8), "bge     t6, t5, 0x80000008"},
		{as.BLTU(as.A0, as.A1, 2048), "bltu    a0, a1, 0x80000800"},
		{as.BGEU(as.A0, as.A1, 8), "bgeu    a0, a1, 0x80000008"},
		{as.LB(as.A0, as.SP, -1), "lb      a0, -1(sp)"},
		{as.LH(as.A0, as.SP, 2), "lh      a0, 2(sp)"},
		{as.LW(as.A0, as.SP, 2047), "lw      a0, 2047(sp)"},
		{as.LBU(as.A0, as.SP, 0), "lbu     a0, 0(sp)"},
		{as.LHU(as.A0, as.SP, 0), "lhu     a0, 0(sp)"},
		{as.SB(as.A0, as.S0, -2048), "sb      a0, -2048(s0)"},
		{as.SH(as.A0, as.S0, 34), "sh      a0, 34(s0)"},
		{as.SW(as.A0, as.S0, 2047), "sw      a0, 2047(s0)"},
		{as.ADDI(as.SP, as.SP, -16), "addi    sp, sp, -16"},
		{as.SLTI(as.A0, as.A1, -1), "slti    a0, a1, -1"},
		{as.SLTIU(as.A0, as.A1, 1), "sltiu   a0, a1, 1"},
		{as.XORI(as.A0, as.A1, -1), "xori    a0, a1, -1"},
		{as.ORI(as.A0, as.A1, 1), "ori     a0, a1, 1"},
		{as.ANDI(as.A0, as.A1, 255), "andi    a0, a1, 255"},
		{as.SLLI(as.A0, as.A1, 31), "slli    a0, a1, 31"},
		{as.SRLI(as.A0, as.A1, 1), "srli    a0, a1, 1"},
		{as.SRAI(as.A0, as.A1, 31), "srai    a0, a1, 31"},
		{as.ADD(3, 4, 5), "add     gp, tp, t0"},
		{as.SUB(as.A0, as.A1, as.A2), "sub     a0, a1, a2"},
		{as.SLL(as.A0, as.A1, as.A2), "sll     a0, a1, a2"},
		{as.SLT(as.A0, as.A1, as.A2), "slt     a0, a1, a2"},
		{as.SLTU(as.A0, as.A1, as.A2), "sltu    a0, a1, a2"},
		{as.XOR(as.A0, as.A1, as.A2), "xor     a0, a1, a2"},
		{as.SRL(as.A0, as.A1, as.A2), "srl     a0, a1, a2"},
		{as.SRA(as.A0, as.A1, as.A2), "sra     a0, a1, a2"},
		{as.OR(as.A0, as.A1, as.A2), "or      a0, a1, a2"},
		{as.AND(as.A0, as.A1, as.A2), "and     a0, a1, a2"},
		{as.FENCE, "fence   iorw, iorw"},
		{0x0310000f, "fence   rw, w"},
		{0x8330000f, "fence.tso"},
		{as.ECALL, "ecall"},
		{as.EBREAK, "ebreak"},
		{as.MRET, "mret"},
		{as.WFI, "wfi"},
		{as.CSRRW(as.Zero, 0x305, as.T0), "csrrw   zero, mtvec, t0"},
		{as.CSRRS(as.A0, 0xc82, as.Zero), "csrrs   a0, instreth, zero"},
		{as.CSRRC(as.A0, 0x7c0, as.A1), "csrrc   a0, 0x7c0, a1"},
		{as.CSRRWI(as.A0, 0x300, 8), "csrrwi  a0, mstatus, 8"},
		{as.CSRRSI(as.A0, 0x300, 31), "csrrsi  a0, mstatus, 31"},
		{as.CSRRCI(as.A0, 0x300, 0), "csrrci  a0, mstatus, 0"},
		{0, ".word   0x00000000"},
		{as.R(1, 2, 1, 0, 3, 0x33), "mul     gp, ra, sp"},
		{as.R(0x03, 2, 1, 2, 3, 0x2f), "amoadd.w.aqrl gp, sp, (ra)"}, // f7 = funct5<<2 | aq | rl
	} {
		if got := Inst(0x80000000, c.raw); got != c.want {
			t.Errorf("%08x: %q, quero %q", c.raw, got, c.want)
		}
	}
}

func TestLine(t *testing.T) {
	if got := Line(0x80000000, 0x00500093); got != "80000000: 00500093  addi    ra, zero, 5" {
		t.Errorf("%q", got)
	}
}
