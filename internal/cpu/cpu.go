package cpu

import "fmt"

// Bus é o que a HART exige do barramento. false significa falha de acesso.
type Bus interface {
	Load(addr, size uint32) (uint32, bool)
	Store(addr, size, val uint32) bool
	// Peek lê sem efeitos colaterais e só de memória executável.
	Peek(addr, size uint32) (uint32, bool)
}

// Valores de mcause gerados.
const (
	CauseInstMisaligned  = 0
	CauseInstAccess      = 1
	CauseIllegal         = 2
	CauseBreakpoint      = 3
	CauseLoadMisaligned  = 4
	CauseLoadAccess      = 5
	CauseStoreMisaligned = 6
	CauseStoreAccess     = 7
	CauseEcallM          = 11
)

// HaltKind é o motivo da parada; o zero significa "em execução".
type HaltKind uint8

const (
	Running HaltKind = iota
	HaltExit
	HaltUnhandledTrap
	HaltTrapLoop
	HaltInfiniteLoop
)

// Trap descreve uma exceção.
type Trap struct{ Cause, PC, Value uint32 }

func (t Trap) String() string {
	return fmt.Sprintf("mcause=%d mepc=0x%08x mtval=0x%08x", t.Cause, t.PC, t.Value)
}

// Halt descreve por que a HART parou.
type Halt struct {
	Kind HaltKind
	Code uint32 // válido em HaltExit
	Trap Trap   // válido em HaltUnhandledTrap e HaltTrapLoop
}

func (h Halt) String() string {
	switch h.Kind {
	case HaltExit:
		return fmt.Sprintf("exit code=%d", h.Code)
	case HaltUnhandledTrap:
		return "unhandled-trap " + h.Trap.String()
	case HaltTrapLoop:
		return "trap-loop " + h.Trap.String()
	case HaltInfiniteLoop:
		return "infinite-loop"
	}
	return "running"
}

// Event é o registro de um passo, base do trace.
type Event struct {
	Seq     uint64 // número do passo, a partir de 1
	PC, Raw uint32
	Fetched bool // false se a busca falhou; Raw é inválido

	RegWritten bool // nunca verdadeiro para x0
	Reg        uint8
	RegValue   uint32

	StoreSize  uint32 // 0 se não houve armazenamento
	StoreAddr  uint32
	StoreValue uint32

	LoadSize uint32 // 0 se não houve carga
	LoadAddr uint32

	Trapped bool
	Trap    Trap
}

// Hart é uma HART RV32IMA em modo máquina.
type Hart struct {
	bus            Bus
	pc             uint32
	regs           [32]uint32
	cycle, instret uint64
	halt           Halt

	// Reserva do LR.W, consumida pelo SC.W e desfeita por qualquer trap.
	reserved    bool
	reservation uint32

	mstatus, mtvec, mscratch, mepc, mcause, mtval uint32
}

// New cria uma HART em estado de reset, com pc = entry.
func New(bus Bus, entry uint32) *Hart { return &Hart{bus: bus, pc: entry} }

func (h *Hart) PC() uint32                        { return h.pc }
func (h *Hart) Reg(i uint8) uint32                { return h.regs[i&31] }
func (h *Hart) Counters() (cycle, instret uint64) { return h.cycle, h.instret }
func (h *Hart) Halted() bool                      { return h.halt.Kind != Running }
func (h *Hart) Halt() Halt                        { return h.halt }

// SetReg escreve em um registrador; x0 é ignorado.
func (h *Hart) SetReg(i uint8, v uint32) {
	if i &= 31; i != 0 {
		h.regs[i] = v
	}
}

// SetPC muda o pc a pedido de um depurador. Também retoma uma HART parada por
// trap ou laço, já que o motivo da parada ficou para trás; um programa que
// encerrou por tohost continua encerrado.
func (h *Hart) SetPC(v uint32) {
	h.pc = v
	if h.halt.Kind != HaltExit {
		h.halt = Halt{}
	}
}

// Exit para a HART com um código de saída. É chamado pelo dispositivo tohost.
func (h *Hart) Exit(code uint32) { h.halt = Halt{Kind: HaltExit, Code: code} }

// Step executa uma instrução. Com a HART parada, não faz nada e devolve um
// Event zerado.
func (h *Hart) Step() Event {
	if h.Halted() {
		return Event{}
	}
	ev := Event{Seq: h.cycle + 1, PC: h.pc}
	var cause, tval uint32
	ok := false
	if h.pc&3 != 0 {
		// Só é possível com ponto de entrada desalinhado: saltos são verificados.
		cause, tval = CauseInstMisaligned, h.pc
	} else if ev.Raw, ev.Fetched = h.bus.Peek(h.pc, 4); !ev.Fetched {
		cause, tval = CauseInstAccess, h.pc
	} else {
		cause, tval, ok = h.exec(Decode(ev.Raw), &ev)
	}
	h.cycle++
	if ok {
		h.instret++
	} else {
		h.trap(Trap{cause, ev.PC, tval}, &ev)
	}
	return ev
}

func (h *Hart) trap(t Trap, ev *Event) {
	ev.Trapped, ev.Trap = true, t
	h.reserved = false
	h.mepc, h.mcause, h.mtval = t.PC&^3, t.Cause, t.Value
	h.mstatus = h.mstatus & mstatusMIE << 4 // MPIE = MIE, MIE = 0
	switch h.mtvec {
	case 0:
		h.halt = Halt{Kind: HaltUnhandledTrap, Trap: t}
	case t.PC:
		h.halt = Halt{Kind: HaltTrapLoop, Trap: t}
	default:
		h.pc = h.mtvec
	}
}

// exec executa in e avança o pc. Se ok é false, nenhum estado arquitetural
// mudou e cause/tval descrevem o trap.
func (h *Hart) exec(in Inst, ev *Event) (cause, tval uint32, ok bool) {
	a, b := h.regs[in.Rs1], h.regs[in.Rs2]
	next := h.pc + 4
	var rd uint32
	writes := true

	switch in.Op {
	case LUI:
		rd = in.Imm
	case AUIPC:
		rd = h.pc + in.Imm
	case JAL:
		rd, next = next, h.pc+in.Imm
	case JALR:
		rd, next = next, (a+in.Imm)&^1
	case BEQ, BNE, BLT, BGE, BLTU, BGEU:
		writes = false
		if taken(in.Op, a, b) {
			next = h.pc + in.Imm
		}
	case LB, LH, LW, LBU, LHU:
		addr, size := a+in.Imm, accessSize(in.Op)
		if addr&(size-1) != 0 {
			return CauseLoadMisaligned, addr, false
		}
		v, ok := h.bus.Load(addr, size)
		if !ok {
			return CauseLoadAccess, addr, false
		}
		switch in.Op {
		case LB:
			v = uint32(int8(v))
		case LH:
			v = uint32(int16(v))
		}
		rd = v
		ev.LoadSize, ev.LoadAddr = size, addr
	case SB, SH, SW:
		writes = false
		addr, size := a+in.Imm, accessSize(in.Op)
		if addr&(size-1) != 0 {
			return CauseStoreMisaligned, addr, false
		}
		if !h.bus.Store(addr, size, b) {
			return CauseStoreAccess, addr, false
		}
		ev.StoreSize, ev.StoreAddr = size, addr
		ev.StoreValue = b & (1<<(8*size) - 1)
	case ADDI:
		rd = a + in.Imm
	case SLTI:
		rd = b2u(int32(a) < int32(in.Imm))
	case SLTIU:
		rd = b2u(a < in.Imm)
	case XORI:
		rd = a ^ in.Imm
	case ORI:
		rd = a | in.Imm
	case ANDI:
		rd = a & in.Imm
	case SLLI:
		rd = a << in.Imm
	case SRLI:
		rd = a >> in.Imm
	case SRAI:
		rd = uint32(int32(a) >> in.Imm)
	case ADD:
		rd = a + b
	case SUB:
		rd = a - b
	case SLL:
		rd = a << (b & 31)
	case SLT:
		rd = b2u(int32(a) < int32(b))
	case SLTU:
		rd = b2u(a < b)
	case XOR:
		rd = a ^ b
	case SRL:
		rd = a >> (b & 31)
	case SRA:
		rd = uint32(int32(a) >> (b & 31))
	case OR:
		rd = a | b
	case AND:
		rd = a & b
	case MUL:
		rd = a * b
	case MULH:
		rd = uint32(uint64(int64(int32(a))*int64(int32(b))) >> 32)
	case MULHSU:
		rd = uint32(uint64(int64(int32(a))*int64(b)) >> 32)
	case MULHU:
		rd = uint32(uint64(a) * uint64(b) >> 32)
	case DIV: // divisão por zero não gera trap; MinInt32 / -1 dá MinInt32
		if rd = ^uint32(0); b != 0 {
			rd = uint32(int32(a) / int32(b))
		}
	case DIVU:
		if rd = ^uint32(0); b != 0 {
			rd = a / b
		}
	case REM:
		if rd = a; b != 0 {
			rd = uint32(int32(a) % int32(b))
		}
	case REMU:
		if rd = a; b != 0 {
			rd = a % b
		}
	case LRW, SCW, AMOSWAPW, AMOADDW, AMOXORW, AMOANDW, AMOORW, AMOMINW, AMOMAXW, AMOMINUW, AMOMAXUW:
		if rd, cause, ok = h.atomic(in.Op, a, b, ev); !ok {
			return cause, a, false
		}
	case FENCE, FENCEI, WFI: // FENCE.I: não há cache de instruções
		writes = false
	case ECALL:
		return CauseEcallM, 0, false
	case EBREAK:
		return CauseBreakpoint, 0, false
	case MRET:
		writes = false
		next = h.mepc
		h.mstatus = h.mstatus&mstatusMPIE>>4 | mstatusMPIE // MIE = MPIE, MPIE = 1
	case CSRRW, CSRRS, CSRRC, CSRRWI, CSRRSI, CSRRCI:
		if rd, ok = h.execCSR(in); !ok {
			return CauseIllegal, in.Raw, false
		}
	default:
		return CauseIllegal, in.Raw, false
	}

	if next&3 != 0 {
		return CauseInstMisaligned, next, false
	}
	// JALR com rd == rs1 muda o próprio alvo, então não é laço garantido.
	// MRET para si mesmo também repete: mepc não muda.
	if next == h.pc && !h.Halted() && !(in.Op == JALR && in.Rd == in.Rs1 && in.Rd != 0) {
		h.halt = Halt{Kind: HaltInfiniteLoop}
	}
	if writes && in.Rd != 0 {
		h.regs[in.Rd] = rd
		ev.RegWritten, ev.Reg, ev.RegValue = true, in.Rd, rd
	}
	h.pc = next
	return 0, 0, true
}

// atomic executa a extensão A no endereço addr. O resultado vai para rd.
func (h *Hart) atomic(op Op, addr, b uint32, ev *Event) (rd, cause uint32, ok bool) {
	misaligned, access := uint32(CauseStoreMisaligned), uint32(CauseStoreAccess)
	if op == LRW {
		misaligned, access = CauseLoadMisaligned, CauseLoadAccess
	}
	if addr&3 != 0 {
		return 0, misaligned, false
	}
	if op == SCW {
		if !h.reserved || h.reservation != addr {
			h.reserved = false
			return 1, 0, true
		}
	} else {
		if rd, ok = h.bus.Load(addr, 4); !ok {
			return 0, access, false
		}
		ev.LoadSize, ev.LoadAddr = 4, addr
	}
	var v uint32
	switch op {
	case LRW:
		h.reserved, h.reservation = true, addr
		return rd, 0, true
	case SCW, AMOSWAPW:
		v = b
	case AMOADDW:
		v = rd + b
	case AMOXORW:
		v = rd ^ b
	case AMOANDW:
		v = rd & b
	case AMOORW:
		v = rd | b
	case AMOMINW:
		v = uint32(min(int32(rd), int32(b)))
	case AMOMAXW:
		v = uint32(max(int32(rd), int32(b)))
	case AMOMINUW:
		v = min(rd, b)
	case AMOMAXUW:
		v = max(rd, b)
	}
	if !h.bus.Store(addr, 4, v) {
		return 0, CauseStoreAccess, false
	}
	if op == SCW {
		h.reserved = false
	}
	ev.StoreSize, ev.StoreAddr, ev.StoreValue = 4, addr, v
	return rd, 0, true
}

func taken(op Op, a, b uint32) bool {
	switch op {
	case BEQ:
		return a == b
	case BNE:
		return a != b
	case BLT:
		return int32(a) < int32(b)
	case BGE:
		return int32(a) >= int32(b)
	case BLTU:
		return a < b
	}
	return a >= b // BGEU
}

func accessSize(op Op) uint32 {
	switch op {
	case LB, LBU, SB:
		return 1
	case LH, LHU, SH:
		return 2
	}
	return 4
}

func b2u(c bool) uint32 {
	if c {
		return 1
	}
	return 0
}
