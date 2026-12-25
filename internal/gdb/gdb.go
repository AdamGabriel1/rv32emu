// Package gdb implementa o lado servidor do protocolo serial remoto do GDB
// (RSP), para depurar o programa emulado com "target remote".
package gdb

import (
	"bufio"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"rv32emu/internal/bus"
	"rv32emu/internal/cpu"
)

const (
	// maxPacket é o maior pacote aceito, anunciado em PacketSize.
	maxPacket = 0x4000
	// pollSteps é de quantos em quantos passos se procura um Ctrl+C.
	pollSteps = 4096
)

// Sinais do GDB (include/gdb/signals.def).
const (
	sigINT  = 2
	sigILL  = 4
	sigTRAP = 5
	sigBUS  = 10
	sigSEGV = 11
	sigSYS  = 12
)

// Tipos de watchpoint, com o número usado nos pacotes Z e z.
const (
	watchWrite  = 2
	watchRead   = 3
	watchAccess = 4
)

type watchpoint struct {
	kind      int
	addr, len uint32
}

// Target é a máquina depurada.
type Target struct {
	Hart *cpu.Hart
	Bus  *bus.Bus
	// Err, se definido, interrompe a execução quando devolve erro (saída da UART).
	Err func() error
}

type session struct {
	Target
	in    <-chan message
	out   *bufio.Writer
	noAck bool
	stop  string // última resposta de parada
	// O GDB pode inserir o mesmo ponto como Z0 e Z1; cada tipo é removido à parte.
	breaks  map[uint32]uint8
	watches map[watchpoint]bool
	exited  bool
}

// Serve atende uma conexão até o GDB sair, desconectar ou o programa terminar.
func Serve(conn io.ReadWriter, t Target) error {
	in, done := make(chan message, 16), make(chan struct{})
	defer close(done)
	go receive(conn, in, done)
	s := &session{
		Target: t, in: in, out: bufio.NewWriter(conn),
		stop: fmt.Sprintf("S%02x", sigTRAP), breaks: map[uint32]uint8{}, watches: map[watchpoint]bool{},
	}
	for msg := range in {
		if msg.kind == msgClosed {
			return msg.err
		}
		if msg.kind == msgInterrupt {
			continue // o programa já está parado
		}
		if !s.noAck {
			if msg.kind == msgBad {
				s.out.WriteByte('-')
				if err := s.out.Flush(); err != nil {
					return err
				}
				continue
			}
			s.out.WriteByte('+')
		} else if msg.kind == msgBad {
			continue
		}
		reply, end := s.handle(msg.data)
		if reply != nil {
			s.send(*reply)
		}
		if err := s.out.Flush(); err != nil {
			return err
		}
		if msg.data == "QStartNoAckMode" {
			s.noAck = true
		}
		if err := s.targetErr(); err != nil || end || s.exited {
			return err
		}
	}
	return nil
}

func (s *session) targetErr() error {
	if s.Err == nil {
		return nil
	}
	return s.Err()
}

func (s *session) send(data string) {
	var sum byte
	for i := 0; i < len(data); i++ {
		sum += data[i]
	}
	fmt.Fprintf(s.out, "$%s#%02x", data, sum)
}

// console mostra um texto no terminal do GDB. Só vale com o programa rodando.
func (s *session) console(text string) { s.send("O" + hex.EncodeToString([]byte(text))) }

func errno(n int) string { return fmt.Sprintf("E%02x", n) }

var (
	errArg   = errno(22) // EINVAL
	errFault = errno(14) // EFAULT
)

// handle executa um pacote. Resposta nil significa não responder; resposta
// vazia, "não suportado". end encerra a sessão.
func (s *session) handle(p string) (reply *string, end bool) {
	if p == "k" {
		return nil, true
	}
	if p == "D" || strings.HasPrefix(p, "D;") {
		r := "OK"
		return &r, true
	}
	r := s.dispatch(p)
	return &r, false
}

func (s *session) dispatch(p string) string {
	if p == "" {
		return ""
	}
	args := p[1:]
	switch p[0] {
	case '?':
		return s.stop
	case 'g':
		var b strings.Builder
		for n := uint32(0); n <= regPC; n++ {
			v, _ := s.reg(n)
			b.WriteString(word(v))
		}
		return b.String()
	case 'G':
		return s.writeAllRegs(args)
	case 'p':
		n, err := parseHex(args)
		if err != nil {
			return errArg
		}
		if v, ok := s.reg(n); ok {
			return word(v)
		}
		return errArg
	case 'P':
		num, val, ok := strings.Cut(args, "=")
		n, err := parseHex(num)
		v, vok := parseWord(val)
		if !ok || err != nil || !vok || !s.setReg(n, v) {
			return errArg
		}
		return "OK"
	case 'm':
		addr, n, err := parsePair(args)
		if err != nil {
			return errArg
		}
		return s.readMem(addr, n)
	case 'M', 'X':
		where, data, _ := strings.Cut(args, ":")
		addr, n, err := parsePair(where)
		raw := []byte(data)
		if err == nil && p[0] == 'M' {
			raw, err = hex.DecodeString(data)
		}
		if err != nil || uint32(len(raw)) != n {
			return errArg
		}
		if !s.Bus.Poke(addr, raw) {
			return errFault
		}
		return "OK"
	case 'c', 's':
		if args != "" {
			addr, err := parseHex(args)
			if err != nil {
				return errArg
			}
			s.Hart.SetPC(addr)
		}
		return s.resume(p[0] == 's')
	case 'Z', 'z':
		return s.point(p[0] == 'Z', args)
	case 'H', 'T': // há uma única thread
		return "OK"
	case 'v':
		return s.verbose(p)
	case 'q', 'Q':
		return s.query(p)
	}
	return ""
}

func (s *session) verbose(p string) string {
	if p == "vCont?" {
		return "vCont;c;C;s;S"
	}
	actions, ok := strings.CutPrefix(p, "vCont;")
	if !ok || actions == "" {
		return ""
	}
	// Com uma thread só, vale a primeira ação. Sinais (C e S) não têm como ser
	// entregues a um programa sem sistema operacional e são ignorados.
	switch actions[0] {
	case 'c', 'C':
		return s.resume(false)
	case 's', 'S':
		return s.resume(true)
	}
	return errArg
}

func (s *session) query(p string) string {
	switch {
	case strings.HasPrefix(p, "qSupported"):
		return fmt.Sprintf("PacketSize=%x;qXfer:features:read+;QStartNoAckMode+;vContSupported+;swbreak+;hwbreak+", maxPacket)
	case p == "QStartNoAckMode":
		return "OK"
	case p == "qAttached":
		return "1" // ao sair, o GDB desconecta em vez de matar
	case p == "qC":
		return "QC1"
	case p == "qfThreadInfo":
		return "m1"
	case p == "qsThreadInfo":
		return "l"
	}
	if rng, ok := strings.CutPrefix(p, "qXfer:features:read:target.xml:"); ok {
		off, n, err := parsePair(rng)
		if err != nil {
			return errArg
		}
		if uint64(off) >= uint64(len(targetXML)) {
			return "l"
		}
		rest := targetXML[off:]
		if n = min(n, maxPacket-8); uint64(n) < uint64(len(rest)) {
			return "m" + rest[:n]
		}
		return "l" + rest
	}
	return ""
}

func (s *session) readMem(addr, n uint32) string {
	var b strings.Builder
	for i := uint32(0); i < min(n, maxPacket/2-8); i++ {
		// Peek só lê a RAM: ler MMIO teria efeitos colaterais no programa.
		v, ok := s.Bus.Peek(addr+i, 1)
		if !ok {
			break
		}
		fmt.Fprintf(&b, "%02x", v)
	}
	if b.Len() == 0 && n > 0 {
		return errFault
	}
	return b.String()
}

// point trata Z (insere) e z (remove): "tipo,endereço,tamanho".
func (s *session) point(insert bool, args string) string {
	kind, rest, _ := strings.Cut(args, ",")
	addr, n, err := parsePair(rest)
	if err != nil {
		return errArg
	}
	switch kind {
	case "0", "1":
		bit := uint8(1) << (kind[0] - '0')
		if !insert {
			if s.breaks[addr] &^= bit; s.breaks[addr] == 0 {
				delete(s.breaks, addr)
			}
			return "OK"
		}
		if addr&3 != 0 {
			return errArg
		}
		if _, ok := s.Bus.Peek(addr, 4); !ok {
			return errFault
		}
		s.breaks[addr] |= bit
		return "OK"
	case "2", "3", "4":
		w := watchpoint{int(kind[0] - '0'), addr, n}
		if !insert {
			delete(s.watches, w)
			return "OK"
		}
		if n == 0 || uint64(addr)+uint64(n) > 1<<32 {
			return errArg
		}
		s.watches[w] = true
		return "OK"
	}
	return ""
}

// resume executa um passo ou roda até haver motivo para parar.
func (s *session) resume(single bool) string {
	s.stop = s.run(single)
	return s.stop
}

func (s *session) run(single bool) string {
	h := s.Hart
	// Executa ao menos um passo, para sair de um breakpoint no pc atual.
	for n := 1; !h.Halted(); n++ {
		ev := h.Step()
		if h.Halted() {
			break
		}
		if r := s.watched(ev); r != "" {
			return r
		}
		if kinds := s.breaks[h.PC()]; kinds != 0 {
			if kinds&1 != 0 {
				return fmt.Sprintf("T%02xswbreak:;", sigTRAP)
			}
			return fmt.Sprintf("T%02xhwbreak:;", sigTRAP)
		}
		if single || s.targetErr() != nil {
			return fmt.Sprintf("S%02x", sigTRAP)
		}
		if n%pollSteps == 0 {
			select {
			case msg := <-s.in:
				// Com o programa rodando, o GDB só manda Ctrl+C ou fecha a conexão.
				if msg.kind == msgClosed {
					s.exited = true
				}
				return fmt.Sprintf("S%02x", sigINT)
			default:
			}
		}
	}
	return s.halted()
}

// halted traduz o motivo de parada da HART.
func (s *session) halted() string {
	halt := s.Hart.Halt()
	if halt.Kind == cpu.HaltExit {
		s.exited = true
		return fmt.Sprintf("W%02x", min(halt.Code, 255))
	}
	s.console(fmt.Sprintf("rv32emu: %s\n", halt))
	sig := sigTRAP
	if halt.Kind != cpu.HaltInfiniteLoop {
		switch halt.Trap.Cause {
		case cpu.CauseIllegal:
			sig = sigILL
		case cpu.CauseInstAccess, cpu.CauseLoadAccess, cpu.CauseStoreAccess:
			sig = sigSEGV
		case cpu.CauseInstMisaligned, cpu.CauseLoadMisaligned, cpu.CauseStoreMisaligned:
			sig = sigBUS
		case cpu.CauseEcallM:
			sig = sigSYS
		}
	}
	return fmt.Sprintf("S%02x", sig)
}

// watched devolve a resposta de parada se o passo tocou um watchpoint.
func (s *session) watched(ev cpu.Event) string {
	if len(s.watches) == 0 || ev.LoadSize == 0 && ev.StoreSize == 0 {
		return ""
	}
	addr, size, store := ev.LoadAddr, ev.LoadSize, false
	if ev.StoreSize != 0 {
		addr, size, store = ev.StoreAddr, ev.StoreSize, true
	}
	// Ordem fixa: o resultado não pode depender da ordem do mapa.
	best, name := watchpoint{}, ""
	for w := range s.watches {
		if uint64(addr) >= uint64(w.addr)+uint64(w.len) || uint64(w.addr) >= uint64(addr)+uint64(size) {
			continue
		}
		label := map[int]string{watchWrite: "watch", watchRead: "rwatch", watchAccess: "awatch"}[w.kind]
		if w.kind == watchWrite && !store || w.kind == watchRead && store {
			continue
		}
		if name == "" || w.kind < best.kind || w.kind == best.kind && w.addr < best.addr {
			best, name = w, label
		}
	}
	if name == "" {
		return ""
	}
	return fmt.Sprintf("T%02x%s:%x;", sigTRAP, name, max(addr, best.addr))
}

func parseHex(s string) (uint32, error) {
	v, err := strconv.ParseUint(s, 16, 32)
	return uint32(v), err
}

// parsePair lê "a,b", os dois em hexadecimal.
func parsePair(s string) (a, b uint32, err error) {
	x, y, ok := strings.Cut(s, ",")
	if !ok {
		return 0, 0, errors.New("faltou a vírgula")
	}
	if a, err = parseHex(x); err != nil {
		return 0, 0, err
	}
	b, err = parseHex(y)
	return a, b, err
}
