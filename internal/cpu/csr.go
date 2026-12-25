package cpu

// Endereços dos CSRs implementados.
const (
	CSRMstatus  = 0x300
	CSRMisa     = 0x301
	CSRMie      = 0x304
	CSRMtvec    = 0x305
	CSRMscratch = 0x340
	CSRMepc     = 0x341
	CSRMcause   = 0x342
	CSRMtval    = 0x343
	CSRMip      = 0x344
	CSRCycle    = 0xc00
	CSRInstret  = 0xc02
	CSRCycleH   = 0xc80
	CSRInstretH = 0xc82
	CSRMhartid  = 0xf14
)

const (
	mstatusMIE  = 1 << 3
	mstatusMPIE = 1 << 7
	mstatusMPP  = 3 << 11 // fixo: só existe o modo M
	misaRV32IMA = 1<<30 | 1<<12 | 1<<8 | 1<<0
)

// CSR lê um CSR; ok é false se ele não existe.
func (h *Hart) CSR(addr uint32) (v uint32, ok bool) {
	switch addr {
	case CSRMstatus:
		return h.mstatus | mstatusMPP, true
	case CSRMisa:
		return misaRV32IMA, true
	case CSRMtvec:
		return h.mtvec, true
	case CSRMscratch:
		return h.mscratch, true
	case CSRMepc:
		return h.mepc, true
	case CSRMcause:
		return h.mcause, true
	case CSRMtval:
		return h.mtval, true
	case CSRCycle:
		return uint32(h.cycle), true
	case CSRCycleH:
		return uint32(h.cycle >> 32), true
	case CSRInstret:
		return uint32(h.instret), true
	case CSRInstretH:
		return uint32(h.instret >> 32), true
	case CSRMhartid, CSRMie, CSRMip: // sem interrupções, mie e mip são fixos em 0
		return 0, true
	}
	return 0, false
}

// SetCSR grava um CSR a pedido de um depurador; false indica CSR inexistente
// ou somente leitura.
func (h *Hart) SetCSR(addr, v uint32) bool {
	_, ok := h.CSR(addr)
	return ok && h.setCSR(addr, v)
}

// setCSR grava um CSR existente; false indica CSR somente leitura.
func (h *Hart) setCSR(addr, v uint32) bool {
	if addr>>10 == 3 {
		return false
	}
	switch addr {
	case CSRMstatus:
		h.mstatus = v & (mstatusMIE | mstatusMPIE)
	case CSRMtvec:
		h.mtvec = v &^ 3
	case CSRMscratch:
		h.mscratch = v
	case CSRMepc:
		h.mepc = v &^ 3
	case CSRMcause:
		h.mcause = v
	case CSRMtval:
		h.mtval = v
	}
	return true
}

// execCSR executa CSRRW/S/C e as variantes imediatas. Devolve o valor antigo.
func (h *Hart) execCSR(in Inst) (old uint32, ok bool) {
	old, ok = h.CSR(in.Imm)
	if !ok {
		return 0, false
	}
	src := h.regs[in.Rs1]
	if in.Op >= CSRRWI {
		src = uint32(in.Rs1)
	}
	switch in.Op {
	case CSRRW, CSRRWI:
		return old, h.setCSR(in.Imm, src)
	case CSRRS, CSRRSI:
		src = old | src
	default:
		src = old &^ src
	}
	if in.Rs1 == 0 {
		return old, true
	}
	return old, h.setCSR(in.Imm, src)
}
