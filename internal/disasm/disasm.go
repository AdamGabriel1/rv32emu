// Package disasm formata instruções RV32IMA em texto estável, com nomes ABI.
package disasm

import (
	"fmt"

	"rv32emu/internal/cpu"
)

var regNames = [32]string{
	"zero", "ra", "sp", "gp", "tp", "t0", "t1", "t2",
	"s0", "s1", "a0", "a1", "a2", "a3", "a4", "a5",
	"a6", "a7", "s2", "s3", "s4", "s5", "s6", "s7",
	"s8", "s9", "s10", "s11", "t3", "t4", "t5", "t6",
}

var csrNames = map[uint32]string{
	cpu.CSRMstatus: "mstatus", cpu.CSRMisa: "misa", cpu.CSRMtvec: "mtvec",
	cpu.CSRMscratch: "mscratch", cpu.CSRMepc: "mepc", cpu.CSRMcause: "mcause",
	cpu.CSRMtval: "mtval", cpu.CSRMie: "mie", cpu.CSRMip: "mip", cpu.CSRMhartid: "mhartid",
	cpu.CSRCycle: "cycle", cpu.CSRInstret: "instret",
	cpu.CSRCycleH: "cycleh", cpu.CSRInstretH: "instreth",
}

// CSRByName devolve o endereço de um CSR pelo nome.
func CSRByName(name string) (uint32, bool) {
	for addr, n := range csrNames {
		if n == name {
			return addr, true
		}
	}
	return 0, false
}

// Reg devolve o nome ABI do registrador i.
func Reg(i uint8) string { return regNames[i&31] }

// Inst formata a palavra raw como se estivesse no endereço pc.
func Inst(pc, raw uint32) string {
	in := cpu.Decode(raw)
	rd, rs1, rs2 := Reg(in.Rd), Reg(in.Rs1), Reg(in.Rs2)
	var args string
	switch op := in.Op; {
	case op == cpu.ILLEGAL:
		return fmt.Sprintf("%-7s 0x%08x", ".word", raw)
	case op == cpu.LUI || op == cpu.AUIPC:
		args = fmt.Sprintf("%s, 0x%x", rd, in.Imm>>12)
	case op == cpu.JAL:
		args = fmt.Sprintf("%s, 0x%08x", rd, pc+in.Imm)
	case op == cpu.JALR || op >= cpu.LB && op <= cpu.LHU:
		args = fmt.Sprintf("%s, %d(%s)", rd, int32(in.Imm), rs1)
	case op >= cpu.BEQ && op <= cpu.BGEU:
		args = fmt.Sprintf("%s, %s, 0x%08x", rs1, rs2, pc+in.Imm)
	case op >= cpu.SB && op <= cpu.SW:
		args = fmt.Sprintf("%s, %d(%s)", rs2, int32(in.Imm), rs1)
	case op >= cpu.ADDI && op <= cpu.SRAI:
		args = fmt.Sprintf("%s, %s, %d", rd, rs1, int32(in.Imm))
	case op >= cpu.ADD && op <= cpu.REMU:
		args = fmt.Sprintf("%s, %s, %s", rd, rs1, rs2)
	case op >= cpu.LRW && op <= cpu.AMOMAXUW:
		name := op.String() + [4]string{"", ".rl", ".aq", ".aqrl"}[raw>>25&3]
		if op == cpu.LRW {
			return fmt.Sprintf("%-7s %s, (%s)", name, rd, rs1)
		}
		return fmt.Sprintf("%-7s %s, %s, (%s)", name, rd, rs2, rs1)
	case op == cpu.FENCE:
		if raw>>20 == 0x833 {
			return "fence.tso"
		}
		args = fenceSet(raw>>24) + ", " + fenceSet(raw>>20)
	case op >= cpu.CSRRW && op <= cpu.CSRRC:
		args = fmt.Sprintf("%s, %s, %s", rd, csr(in.Imm), rs1)
	case op >= cpu.CSRRWI:
		args = fmt.Sprintf("%s, %s, %d", rd, csr(in.Imm), in.Rs1)
	default: // ecall, ebreak, mret, wfi, fence.i
		return op.String()
	}
	return fmt.Sprintf("%-7s %s", in.Op, args)
}

// Line formata endereço, palavra e instrução: a linha única usada por disasm,
// trace e debugger.
func Line(addr, raw uint32) string {
	return fmt.Sprintf("%08x: %08x  %s", addr, raw, Inst(addr, raw))
}

func csr(addr uint32) string {
	if n, ok := csrNames[addr]; ok {
		return n
	}
	return fmt.Sprintf("0x%03x", addr)
}

func fenceSet(bits uint32) string {
	s := ""
	for i, c := range "iorw" {
		if bits&(8>>i) != 0 {
			s += string(c)
		}
	}
	if s == "" {
		return "0"
	}
	return s
}
