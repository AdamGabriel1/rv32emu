//go:build !js

// Comando rv32emu: executa, desmonta e depura programas RV32I.
package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"rv32emu/internal/asm"
	"rv32emu/internal/cpu"
	"rv32emu/internal/disasm"
	"rv32emu/internal/loader"
)

// Códigos de saída do processo (docs/SPEC.md, seção 5).
const (
	exitOK       = 0
	exitFailure  = 1
	exitUsage    = 2
	exitMaxSteps = 124
	exitHalted   = 125
)

const usage = `uso:
  rv32emu asm <programa.s> [-o programa.bin] [--base 0x80000000]
  rv32emu run <imagem> [--base 0x80000000] [--max-steps N] [--trace] [--uart-out arquivo] [--uart-in arquivo]
  rv32emu disasm <imagem> [--base 0x80000000] [--count N]
  rv32emu debug <imagem> [--base 0x80000000]
  rv32emu gdb <imagem> [--base 0x80000000] [--port 1234]
Uma <imagem> terminada em .s é montada na hora.
`

func main() { os.Exit(cli(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

func cli(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}
	var code int
	var err error
	switch args[0] {
	case "run":
		code, err = cmdRun(args[1:], stdout, stderr)
	case "asm":
		err = cmdAsm(args[1:], stdout)
	case "disasm":
		err = cmdDisasm(args[1:], stdout)
	case "debug":
		err = cmdDebug(args[1:], stdin, stdout)
	case "gdb":
		err = cmdGDB(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
	default:
		err = usageError(fmt.Sprintf("comando desconhecido %q", args[0]))
	}
	var ue usageError
	switch {
	case err == nil:
		return code
	case errors.Is(err, flag.ErrHelp):
		fmt.Fprint(stdout, usage)
		return exitOK
	case errors.As(err, &ue):
		fmt.Fprintf(stderr, "rv32emu: %v\n%s", err, usage)
		return exitUsage
	}
	fmt.Fprintf(stderr, "rv32emu: %v\n", err)
	return exitFailure
}

type usageError string

func (e usageError) Error() string { return string(e) }

// addrFlag é um endereço de 32 bits, decimal ou com prefixo 0x.
type addrFlag uint32

func (a *addrFlag) String() string { return fmt.Sprintf("0x%08x", uint32(*a)) }
func (a *addrFlag) Set(s string) error {
	v, err := strconv.ParseUint(s, 0, 32)
	if err != nil {
		return errors.New("endereço de 32 bits inválido")
	}
	*a = addrFlag(v)
	return nil
}

// newFlags cria o conjunto de opções com --base, comum a todos os comandos.
func newFlags(name string) (*flag.FlagSet, *addrFlag) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard) // cli imprime o erro e o uso
	base := addrFlag(0x80000000)
	fs.Var(&base, "base", "endereço de carga")
	return fs, &base
}

// parseImage interpreta args, com opções antes ou depois da imagem.
func parseImage(fs *flag.FlagSet, args []string) (string, error) {
	var image string
	for {
		if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
			return "", err
		} else if err != nil {
			return "", usageError(err.Error())
		}
		if fs.NArg() == 0 {
			break
		}
		if image != "" {
			return "", usageError(fmt.Sprintf("argumento inesperado %q", fs.Arg(0)))
		}
		image, args = fs.Arg(0), fs.Args()[1:]
	}
	if image == "" {
		return "", usageError("falta a imagem")
	}
	return image, nil
}

func cmdRun(args []string, stdout, stderr io.Writer) (code int, err error) {
	fs, base := newFlags("run")
	maxSteps := fs.Uint64("max-steps", 0, "limite de passos (0 = sem limite)")
	trace := fs.Bool("trace", false, "registra cada passo em stderr")
	uartOut := fs.String("uart-out", "", "arquivo para a saída da UART")
	uartIn := fs.String("uart-in", "", "arquivo com a entrada da UART")
	path, err := parseImage(fs, args)
	if err != nil {
		return 0, err
	}
	img, err := loadImage(path, uint32(*base))
	if err != nil {
		return 0, err
	}
	var rx []byte
	if *uartIn != "" {
		if rx, err = os.ReadFile(*uartIn); err != nil {
			return 0, err
		}
	}
	tx := stdout
	if *uartOut != "" {
		f, cerr := os.Create(*uartOut)
		if cerr != nil {
			return 0, cerr
		}
		defer func() {
			if cerr := f.Close(); err == nil {
				err = cerr
			}
		}()
		tx = f
	}
	m, err := newMachine(img, uint32(*base), tx, rx)
	if err != nil {
		return 0, err
	}

	log := bufio.NewWriter(stderr)
	var steps uint64
	for !m.hart.Halted() && (*maxSteps == 0 || steps < *maxSteps) && m.uart.Err() == nil {
		ev := m.hart.Step()
		steps++
		if *trace {
			fmt.Fprintln(log, formatEvent(ev))
		}
	}

	reason := "max-steps"
	code = exitMaxSteps
	if m.hart.Halted() {
		h := m.hart.Halt()
		reason, code = h.String(), exitHalted
		if h.Kind == cpu.HaltExit {
			code = int(min(h.Code, 255))
		}
	}
	if err := m.uart.Err(); err != nil {
		log.Flush()
		return 0, fmt.Errorf("saída da UART: %w", err)
	}
	fmt.Fprintf(log, "halt: %s pc=0x%08x steps=%d\n", reason, m.hart.PC(), steps)
	return code, log.Flush()
}

// loadImage carrega uma imagem; um arquivo .s é montado antes.
func loadImage(path string, base uint32) (*loader.Image, error) {
	if filepath.Ext(path) != ".s" {
		return loader.LoadFile(path, base)
	}
	data, err := assemble(path, base)
	if err != nil {
		return nil, err
	}
	return loader.ParseBin(data, base)
}

func assemble(path string, base uint32) ([]byte, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	data, err := asm.Assemble(string(src), base)
	if err != nil {
		return nil, fmt.Errorf("%s:%w", path, err)
	}
	return data, nil
}

func cmdAsm(args []string, stdout io.Writer) error {
	fs, base := newFlags("asm")
	dest := fs.String("o", "", "arquivo de saída (padrão: o nome do programa com .bin)")
	path, err := parseImage(fs, args)
	if err != nil {
		return err
	}
	data, err := assemble(path, uint32(*base))
	if err != nil {
		return err
	}
	if *dest == "" {
		*dest = strings.TrimSuffix(path, ".s") + ".bin"
	}
	if err := os.WriteFile(*dest, data, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%s: %d bytes\n", *dest, len(data))
	return nil
}

func cmdDisasm(args []string, stdout io.Writer) error {
	fs, base := newFlags("disasm")
	count := fs.Uint64("count", 0, "máximo de linhas (0 = todas)")
	path, err := parseImage(fs, args)
	if err != nil {
		return err
	}
	img, err := loadImage(path, uint32(*base))
	if err != nil {
		return err
	}
	out := bufio.NewWriter(stdout)
	var lines uint64
	for _, s := range img.Segments {
		if !s.Executable {
			continue
		}
		for off := 0; off < len(s.Data); off += 4 {
			if *count != 0 && lines == *count {
				return out.Flush()
			}
			lines++
			addr, rest := s.Addr+uint32(off), s.Data[off:]
			if len(rest) >= 4 && addr&3 == 0 {
				fmt.Fprintln(out, disasm.Line(addr, binary.LittleEndian.Uint32(rest)))
				continue
			}
			// Cauda incompleta ou segmento desalinhado: avança byte a byte.
			fmt.Fprintf(out, "%08x: %02x        %-7s 0x%02x\n", addr, rest[0], ".byte", rest[0])
			off -= 3
		}
	}
	return out.Flush()
}

func cmdDebug(args []string, stdin io.Reader, stdout io.Writer) error {
	fs, base := newFlags("debug")
	path, err := parseImage(fs, args)
	if err != nil {
		return err
	}
	img, err := loadImage(path, uint32(*base))
	if err != nil {
		return err
	}
	m, err := newMachine(img, uint32(*base), stdout, nil)
	if err != nil {
		return err
	}
	return debug(m, stdin, stdout)
}
