//go:build !js

package main

import (
	"fmt"
	"io"
	"net"
	"strconv"

	"rv32emu/internal/gdb"
)

// cmdGDB espera uma conexão do GDB e atende até o fim da sessão.
func cmdGDB(args []string, stdout, stderr io.Writer) error {
	fs, base := newFlags("gdb")
	port := fs.Uint("port", 1234, "porta TCP (0 = escolhe uma livre)")
	path, err := parseImage(fs, args)
	if err != nil {
		return err
	}
	if *port > 65535 {
		return usageError(fmt.Sprintf("porta inválida %d", *port))
	}
	img, err := loadImage(path, uint32(*base))
	if err != nil {
		return err
	}
	m, err := newMachine(img, uint32(*base), stdout, nil)
	if err != nil {
		return err
	}
	// Só neste computador: o protocolo não tem autenticação.
	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.FormatUint(uint64(*port), 10)))
	if err != nil {
		return err
	}
	defer l.Close()
	fmt.Fprintf(stderr, "gdb: esperando em %s (no GDB: target remote %s)\n", l.Addr(), l.Addr())
	conn, err := l.Accept()
	if err != nil {
		return err
	}
	defer conn.Close()
	l.Close() // uma sessão por execução
	err = gdb.Serve(conn, gdb.Target{Hart: m.hart, Bus: m.bus, Err: m.uart.Err})
	if m.hart.Halted() {
		fmt.Fprintf(stderr, "halt: %s pc=0x%08x\n", m.hart.Halt(), m.hart.PC())
	}
	return err
}
