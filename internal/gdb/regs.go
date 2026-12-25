package gdb

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"

	"rv32emu/internal/cpu"
)

// Numeração de registradores do GDB para RISC-V: x0..x31, pc e, a partir de
// 65, os CSRs.
const (
	regPC  = 32
	regCSR = 65
)

var csrs = []struct {
	name string
	addr uint32
}{
	{"mstatus", cpu.CSRMstatus}, {"misa", cpu.CSRMisa}, {"mie", cpu.CSRMie}, {"mtvec", cpu.CSRMtvec},
	{"mscratch", cpu.CSRMscratch}, {"mepc", cpu.CSRMepc}, {"mcause", cpu.CSRMcause}, {"mtval", cpu.CSRMtval},
	{"mip", cpu.CSRMip}, {"cycle", cpu.CSRCycle}, {"instret", cpu.CSRInstret},
	{"cycleh", cpu.CSRCycleH}, {"instreth", cpu.CSRInstretH}, {"mhartid", cpu.CSRMhartid},
}

// targetXML descreve os registradores ao GDB, que assim dispensa "set architecture".
var targetXML = func() string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><!DOCTYPE target SYSTEM "gdb-target.dtd"><target version="1.0">` +
		`<architecture>riscv:rv32</architecture><feature name="org.gnu.gdb.riscv.cpu">`)
	names := strings.Fields("zero ra sp gp tp t0 t1 t2 fp s1 a0 a1 a2 a3 a4 a5 a6 a7 " +
		"s2 s3 s4 s5 s6 s7 s8 s9 s10 s11 t3 t4 t5 t6 pc")
	for i, name := range names {
		kind := "int"
		switch name {
		case "ra", "pc":
			kind = "code_ptr"
		case "sp", "gp", "tp", "fp":
			kind = "data_ptr"
		}
		fmt.Fprintf(&b, `<reg name="%s" bitsize="32" type="%s" regnum="%d"/>`, name, kind, i)
	}
	b.WriteString(`</feature><feature name="org.gnu.gdb.riscv.csr">`)
	for _, c := range csrs {
		fmt.Fprintf(&b, `<reg name="%s" bitsize="32" type="int" regnum="%d"/>`, c.name, regCSR+c.addr)
	}
	b.WriteString(`</feature></target>`)
	return b.String()
}()

func (s *session) reg(n uint32) (uint32, bool) {
	switch {
	case n < regPC:
		return s.Hart.Reg(uint8(n)), true
	case n == regPC:
		return s.Hart.PC(), true
	case n >= regCSR:
		return s.Hart.CSR(n - regCSR)
	}
	return 0, false
}

func (s *session) setReg(n, v uint32) bool {
	switch {
	case n < regPC:
		s.Hart.SetReg(uint8(n), v)
	case n == regPC:
		s.Hart.SetPC(v)
	case n >= regCSR:
		return s.Hart.SetCSR(n-regCSR, v)
	default:
		return false
	}
	return true
}

func (s *session) writeAllRegs(data string) string {
	if len(data) != 8*(regPC+1) {
		return errArg
	}
	var vals [regPC + 1]uint32
	for i := range vals {
		v, ok := parseWord(data[8*i : 8*i+8])
		if !ok {
			return errArg
		}
		vals[i] = v
	}
	for i, v := range vals {
		s.setReg(uint32(i), v)
	}
	return "OK"
}

// word codifica um valor na ordem de bytes do alvo (little-endian).
func word(v uint32) string {
	return hex.EncodeToString(binary.LittleEndian.AppendUint32(nil, v))
}

func parseWord(s string) (uint32, bool) {
	raw, err := hex.DecodeString(s)
	if err != nil || len(raw) != 4 {
		return 0, false
	}
	return binary.LittleEndian.Uint32(raw), true
}
