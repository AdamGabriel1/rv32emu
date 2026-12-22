package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"rv32emu/internal/disasm"
)

const debugHelp = `comandos:
  step | s                 executa uma instrução
  continue | c             executa até um breakpoint ou parada
  break <addr_hex>         cria um breakpoint
  del <addr_hex>           remove um breakpoint
  regs                     mostra pc e x0..x31
  mem <addr_hex> <len>     mostra bytes da RAM
  dis <addr_hex> <count>   desmonta instruções
  quit | q                 sai
`

// maxDump limita mem (bytes) e dis (instruções) para conter erros de digitação.
const maxDump = 1 << 16

type debugger struct {
	m           *machine
	out         *bufio.Writer
	breakpoints map[uint32]bool
}

// debug lê comandos de in até quit ou fim da entrada.
func debug(m *machine, in io.Reader, out io.Writer) error {
	d := &debugger{m, bufio.NewWriter(out), map[uint32]bool{}}
	d.printf("%s\n", d.dis(m.hart.PC()))
	lines := bufio.NewScanner(in)
	for {
		d.printf("(rv32) ")
		if err := d.out.Flush(); err != nil {
			return err
		}
		if !lines.Scan() {
			d.printf("\n")
			return errors.Join(lines.Err(), d.out.Flush())
		}
		args := strings.Fields(lines.Text())
		if len(args) == 0 {
			continue
		}
		if args[0] == "quit" || args[0] == "q" {
			return d.out.Flush()
		}
		if err := d.exec(args[0], args[1:]); err != nil {
			d.printf("erro: %v\n", err)
		}
	}
}

func (d *debugger) printf(format string, args ...any) { fmt.Fprintf(d.out, format, args...) }

func (d *debugger) exec(cmd string, args []string) error {
	want, known := map[string]int{
		"step": 0, "s": 0, "continue": 0, "c": 0, "regs": 0, "help": 0,
		"break": 1, "del": 1, "mem": 2, "dis": 2,
	}[cmd]
	if !known {
		return fmt.Errorf("comando desconhecido %q (use help)", cmd)
	}
	if len(args) != want {
		return fmt.Errorf("%s espera %d argumento(s)", cmd, want)
	}
	var addr, count uint32
	var err error
	if want >= 1 {
		if addr, err = parseHex(args[0]); err != nil {
			return err
		}
		if addr&3 != 0 && cmd != "mem" {
			return fmt.Errorf("endereço 0x%08x não é múltiplo de 4", addr)
		}
	}
	if want == 2 {
		n, err := strconv.ParseUint(args[1], 0, 32)
		if err != nil || n == 0 || n > maxDump {
			return fmt.Errorf("quantidade inválida %q (1 a %d)", args[1], maxDump)
		}
		count = uint32(n)
	}

	switch cmd {
	case "step", "s":
		return d.step()
	case "continue", "c":
		return d.cont()
	case "break":
		d.breakpoints[addr] = true
		d.printf("breakpoint em 0x%08x\n", addr)
	case "del":
		if !d.breakpoints[addr] {
			return fmt.Errorf("não há breakpoint em 0x%08x", addr)
		}
		delete(d.breakpoints, addr)
		d.printf("breakpoint removido de 0x%08x\n", addr)
	case "regs":
		d.regs()
	case "mem":
		d.mem(addr, count)
	case "dis":
		for i := uint32(0); i < count; i++ {
			d.printf("%s\n", d.dis(addr+4*i))
		}
	case "help":
		d.printf("%s", debugHelp)
	}
	return nil
}

func parseHex(s string) (uint32, error) {
	digits := strings.TrimPrefix(strings.ToLower(s), "0x")
	v, err := strconv.ParseUint(digits, 16, 32)
	if err != nil {
		return 0, fmt.Errorf("endereço hexadecimal inválido %q", s)
	}
	return uint32(v), nil
}

func (d *debugger) step() error {
	if d.m.hart.Halted() {
		return fmt.Errorf("HART parada: %s", d.m.hart.Halt())
	}
	d.printf("%s\n", formatEvent(d.m.hart.Step()))
	d.status()
	return d.m.uart.Err()
}

func (d *debugger) cont() error {
	h := d.m.hart
	if h.Halted() {
		return fmt.Errorf("HART parada: %s", h.Halt())
	}
	// Executa ao menos um passo, para sair de um breakpoint no pc atual.
	for {
		h.Step()
		if h.Halted() || d.breakpoints[h.PC()] || d.m.uart.Err() != nil {
			break
		}
	}
	if !h.Halted() && d.breakpoints[h.PC()] {
		d.printf("breakpoint em 0x%08x\n", h.PC())
	}
	d.status()
	return d.m.uart.Err()
}

// status mostra a próxima instrução ou o motivo da parada.
func (d *debugger) status() {
	h := d.m.hart
	if h.Halted() {
		d.printf("halt: %s pc=0x%08x\n", h.Halt(), h.PC())
		return
	}
	d.printf("%s\n", d.dis(h.PC()))
}

func (d *debugger) dis(addr uint32) string {
	if w, ok := d.m.bus.Peek(addr, 4); ok {
		return disasm.Line(addr, w)
	}
	return fmt.Sprintf("%08x: --------  (não mapeado como RAM)", addr)
}

func (d *debugger) regs() {
	d.printf("pc        = 0x%08x\n", d.m.hart.PC())
	for i := uint8(0); i < 32; i++ {
		sep := "  "
		if i%4 == 3 {
			sep = "\n"
		}
		d.printf("%-9s = 0x%08x%s", fmt.Sprintf("x%d(%s)", i, disasm.Reg(i)), d.m.hart.Reg(i), sep)
	}
}

// mem mostra 16 bytes por linha. Fora da RAM aparece "??": ler MMIO aqui
// teria efeitos colaterais.
func (d *debugger) mem(addr, count uint32) {
	for i := uint32(0); i < count; i++ {
		if i%16 == 0 {
			d.printf("%08x:", addr+i)
		}
		if b, ok := d.m.bus.Peek(addr+i, 1); ok {
			d.printf(" %02x", b)
		} else {
			d.printf(" ??")
		}
		if i%16 == 15 || i == count-1 {
			d.printf("\n")
		}
	}
}
