// Package rvasm codifica instruções RV32I. É usado pelo assembler (internal/asm)
// e pelos testes, e é independente do decodificador.
package rvasm

import "encoding/binary"

// Números de registrador usados nos programas de teste.
const (
	Zero = 0
	RA   = 1
	SP   = 2
	T0   = 5
	T1   = 6
	T2   = 7
	S0   = 8
	A0   = 10
	A1   = 11
	A2   = 12
	A3   = 13
	A4   = 14
)

// Codificadores por formato.

func R(f7, rs2, rs1, f3, rd, op uint32) uint32 {
	return f7<<25 | rs2<<20 | rs1<<15 | f3<<12 | rd<<7 | op
}

func I(imm int32, rs1, f3, rd, op uint32) uint32 {
	return uint32(imm)<<20 | rs1<<15 | f3<<12 | rd<<7 | op
}

func S(imm int32, rs2, rs1, f3, op uint32) uint32 {
	u := uint32(imm)
	return u>>5<<25 | rs2<<20 | rs1<<15 | f3<<12 | u&31<<7 | op
}

func B(off int32, rs2, rs1, f3 uint32) uint32 {
	u := uint32(off)
	return u>>12&1<<31 | u>>5&63<<25 | rs2<<20 | rs1<<15 | f3<<12 | u>>1&15<<8 | u>>11&1<<7 | 0x63
}

func U(imm20, rd, op uint32) uint32 { return imm20<<12 | rd<<7 | op }

// Instruções.

func LUI(rd, imm20 uint32) uint32   { return U(imm20, rd, 0x37) }
func AUIPC(rd, imm20 uint32) uint32 { return U(imm20, rd, 0x17) }

func JAL(rd uint32, off int32) uint32 {
	u := uint32(off)
	return u>>20&1<<31 | u>>1&0x3ff<<21 | u>>11&1<<20 | u>>12&0xff<<12 | rd<<7 | 0x6f
}
func JALR(rd, rs1 uint32, imm int32) uint32 { return I(imm, rs1, 0, rd, 0x67) }

func BEQ(rs1, rs2 uint32, off int32) uint32  { return B(off, rs2, rs1, 0) }
func BNE(rs1, rs2 uint32, off int32) uint32  { return B(off, rs2, rs1, 1) }
func BLT(rs1, rs2 uint32, off int32) uint32  { return B(off, rs2, rs1, 4) }
func BGE(rs1, rs2 uint32, off int32) uint32  { return B(off, rs2, rs1, 5) }
func BLTU(rs1, rs2 uint32, off int32) uint32 { return B(off, rs2, rs1, 6) }
func BGEU(rs1, rs2 uint32, off int32) uint32 { return B(off, rs2, rs1, 7) }

func LB(rd, rs1 uint32, imm int32) uint32  { return I(imm, rs1, 0, rd, 0x03) }
func LH(rd, rs1 uint32, imm int32) uint32  { return I(imm, rs1, 1, rd, 0x03) }
func LW(rd, rs1 uint32, imm int32) uint32  { return I(imm, rs1, 2, rd, 0x03) }
func LBU(rd, rs1 uint32, imm int32) uint32 { return I(imm, rs1, 4, rd, 0x03) }
func LHU(rd, rs1 uint32, imm int32) uint32 { return I(imm, rs1, 5, rd, 0x03) }

func SB(rs2, rs1 uint32, imm int32) uint32 { return S(imm, rs2, rs1, 0, 0x23) }
func SH(rs2, rs1 uint32, imm int32) uint32 { return S(imm, rs2, rs1, 1, 0x23) }
func SW(rs2, rs1 uint32, imm int32) uint32 { return S(imm, rs2, rs1, 2, 0x23) }

func ADDI(rd, rs1 uint32, imm int32) uint32  { return I(imm, rs1, 0, rd, 0x13) }
func SLTI(rd, rs1 uint32, imm int32) uint32  { return I(imm, rs1, 2, rd, 0x13) }
func SLTIU(rd, rs1 uint32, imm int32) uint32 { return I(imm, rs1, 3, rd, 0x13) }
func XORI(rd, rs1 uint32, imm int32) uint32  { return I(imm, rs1, 4, rd, 0x13) }
func ORI(rd, rs1 uint32, imm int32) uint32   { return I(imm, rs1, 6, rd, 0x13) }
func ANDI(rd, rs1 uint32, imm int32) uint32  { return I(imm, rs1, 7, rd, 0x13) }
func SLLI(rd, rs1, sh uint32) uint32         { return R(0, sh, rs1, 1, rd, 0x13) }
func SRLI(rd, rs1, sh uint32) uint32         { return R(0, sh, rs1, 5, rd, 0x13) }
func SRAI(rd, rs1, sh uint32) uint32         { return R(0x20, sh, rs1, 5, rd, 0x13) }

func ADD(rd, rs1, rs2 uint32) uint32  { return R(0, rs2, rs1, 0, rd, 0x33) }
func SUB(rd, rs1, rs2 uint32) uint32  { return R(0x20, rs2, rs1, 0, rd, 0x33) }
func SLL(rd, rs1, rs2 uint32) uint32  { return R(0, rs2, rs1, 1, rd, 0x33) }
func SLT(rd, rs1, rs2 uint32) uint32  { return R(0, rs2, rs1, 2, rd, 0x33) }
func SLTU(rd, rs1, rs2 uint32) uint32 { return R(0, rs2, rs1, 3, rd, 0x33) }
func XOR(rd, rs1, rs2 uint32) uint32  { return R(0, rs2, rs1, 4, rd, 0x33) }
func SRL(rd, rs1, rs2 uint32) uint32  { return R(0, rs2, rs1, 5, rd, 0x33) }
func SRA(rd, rs1, rs2 uint32) uint32  { return R(0x20, rs2, rs1, 5, rd, 0x33) }
func OR(rd, rs1, rs2 uint32) uint32   { return R(0, rs2, rs1, 6, rd, 0x33) }
func AND(rd, rs1, rs2 uint32) uint32  { return R(0, rs2, rs1, 7, rd, 0x33) }

func CSRRW(rd, csr, rs1 uint32) uint32  { return R(0, 0, rs1, 1, rd, 0x73) | csr<<20 }
func CSRRS(rd, csr, rs1 uint32) uint32  { return R(0, 0, rs1, 2, rd, 0x73) | csr<<20 }
func CSRRC(rd, csr, rs1 uint32) uint32  { return R(0, 0, rs1, 3, rd, 0x73) | csr<<20 }
func CSRRWI(rd, csr, imm uint32) uint32 { return R(0, 0, imm, 5, rd, 0x73) | csr<<20 }
func CSRRSI(rd, csr, imm uint32) uint32 { return R(0, 0, imm, 6, rd, 0x73) | csr<<20 }
func CSRRCI(rd, csr, imm uint32) uint32 { return R(0, 0, imm, 7, rd, 0x73) | csr<<20 }

// Instruções sem operandos.
const (
	FENCE  uint32 = 0x0ff0000f // fence iorw, iorw
	ECALL  uint32 = 0x00000073
	EBREAK uint32 = 0x00100073
	MRET   uint32 = 0x30200073
	WFI    uint32 = 0x10500073
)

// Bytes serializa as palavras em little-endian.
func Bytes(words ...uint32) []byte {
	var out []byte
	for _, w := range words {
		out = binary.LittleEndian.AppendUint32(out, w)
	}
	return out
}
