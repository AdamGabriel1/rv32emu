// Package cpu implementa a HART RV32I: decodificação, execução, CSRs e traps.
package cpu

// Op identifica uma instrução decodificada.
type Op uint8

const (
	ILLEGAL Op = iota
	LUI
	AUIPC
	JAL
	JALR
	BEQ
	BNE
	BLT
	BGE
	BLTU
	BGEU
	LB
	LH
	LW
	LBU
	LHU
	SB
	SH
	SW
	ADDI
	SLTI
	SLTIU
	XORI
	ORI
	ANDI
	SLLI
	SRLI
	SRAI
	ADD
	SUB
	SLL
	SLT
	SLTU
	XOR
	SRL
	SRA
	OR
	AND
	FENCE
	ECALL
	EBREAK
	MRET
	WFI
	CSRRW
	CSRRS
	CSRRC
	CSRRWI
	CSRRSI
	CSRRCI
)

var opNames = [...]string{
	"illegal", "lui", "auipc", "jal", "jalr",
	"beq", "bne", "blt", "bge", "bltu", "bgeu",
	"lb", "lh", "lw", "lbu", "lhu", "sb", "sh", "sw",
	"addi", "slti", "sltiu", "xori", "ori", "andi", "slli", "srli", "srai",
	"add", "sub", "sll", "slt", "sltu", "xor", "srl", "sra", "or", "and",
	"fence", "ecall", "ebreak", "mret", "wfi",
	"csrrw", "csrrs", "csrrc", "csrrwi", "csrrsi", "csrrci",
}

// String devolve o mnemônico em minúsculas.
func (o Op) String() string { return opNames[o] }

// Inst é uma instrução decodificada. Imm já tem o sinal estendido; em shifts
// imediatos é o shamt e, em instruções CSR, o endereço do CSR.
type Inst struct {
	Raw          uint32
	Imm          uint32
	Op           Op
	Rd, Rs1, Rs2 uint8
}

func immI(w uint32) uint32 { return uint32(int32(w) >> 20) }
func immS(w uint32) uint32 { return uint32(int32(w)>>25)<<5 | w>>7&0x1f }
func immB(w uint32) uint32 {
	return uint32(int32(w)>>31)<<12 | w>>7&1<<11 | w>>25&0x3f<<5 | w>>8&0xf<<1
}
func immU(w uint32) uint32 { return w & 0xfffff000 }
func immJ(w uint32) uint32 {
	return uint32(int32(w)>>31)<<20 | w&0xff000 | w>>20&1<<11 | w>>21&0x3ff<<1
}

// Tabelas indexadas por funct3; ILLEGAL (zero) marca codificações reservadas.
var (
	branchOps = [8]Op{BEQ, BNE, ILLEGAL, ILLEGAL, BLT, BGE, BLTU, BGEU}
	loadOps   = [8]Op{LB, LH, LW, ILLEGAL, LBU, LHU}
	storeOps  = [8]Op{SB, SH, SW}
	immOps    = [8]Op{ADDI, SLLI, SLTI, SLTIU, XORI, SRLI, ORI, ANDI}
	regOps    = [8]Op{ADD, SLL, SLT, SLTU, XOR, SRL, OR, AND}
	csrOps    = [8]Op{ILLEGAL, CSRRW, CSRRS, CSRRC, ILLEGAL, CSRRWI, CSRRSI, CSRRCI}
)

// Decode decodifica uma palavra de 32 bits. Codificações fora do escopo
// resultam em Op == ILLEGAL.
func Decode(w uint32) Inst {
	in := Inst{Raw: w, Rd: uint8(w >> 7 & 0x1f), Rs1: uint8(w >> 15 & 0x1f), Rs2: uint8(w >> 20 & 0x1f)}
	f3, f7 := w>>12&7, w>>25
	switch w & 0x7f {
	case 0x37:
		in.Op, in.Imm = LUI, immU(w)
	case 0x17:
		in.Op, in.Imm = AUIPC, immU(w)
	case 0x6f:
		in.Op, in.Imm = JAL, immJ(w)
	case 0x67:
		if f3 == 0 {
			in.Op, in.Imm = JALR, immI(w)
		}
	case 0x63:
		in.Op, in.Imm = branchOps[f3], immB(w)
	case 0x03:
		in.Op, in.Imm = loadOps[f3], immI(w)
	case 0x23:
		in.Op, in.Imm = storeOps[f3], immS(w)
	case 0x13:
		in.Op, in.Imm = immOps[f3], immI(w)
		if in.Op == SLLI || in.Op == SRLI {
			in.Imm = uint32(in.Rs2)
			switch {
			case f7 == 0x20 && in.Op == SRLI:
				in.Op = SRAI
			case f7 != 0:
				in.Op = ILLEGAL
			}
		}
	case 0x33:
		switch {
		case f7 == 0:
			in.Op = regOps[f3]
		case f7 == 0x20 && f3 == 0:
			in.Op = SUB
		case f7 == 0x20 && f3 == 5:
			in.Op = SRA
		}
	case 0x0f:
		if f3 == 0 {
			in.Op, in.Imm = FENCE, immI(w)
		}
	case 0x73:
		switch w {
		case 0x00000073:
			in.Op = ECALL
		case 0x00100073:
			in.Op = EBREAK
		case 0x30200073:
			in.Op = MRET
		case 0x10500073:
			in.Op = WFI
		default:
			in.Op, in.Imm = csrOps[f3], w>>20
		}
	}
	return in
}
