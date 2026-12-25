package gdb

import (
	"bufio"
	"errors"
	"io"
	"strconv"
)

type msgKind uint8

const (
	msgPacket    msgKind = iota
	msgBad               // soma de verificação errada
	msgInterrupt         // Ctrl+C no GDB
	msgClosed            // conexão encerrada; é sempre a última
)

type message struct {
	kind msgKind
	data string
	err  error
}

// receive separa a entrada em mensagens. Ctrl+C segue na mesma fila dos
// pacotes, então não se perde se chegar logo depois de um "continue".
func receive(r io.Reader, out chan<- message, done <-chan struct{}) {
	in := bufio.NewReader(r)
	for {
		msg, err := next(in)
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				err = nil
			}
			msg = message{kind: msgClosed, err: err}
		}
		select {
		case out <- msg:
		case <-done:
			return
		}
		if msg.kind == msgClosed {
			return
		}
	}
}

func next(in *bufio.Reader) (message, error) {
	for {
		c, err := in.ReadByte()
		if err != nil {
			return message{}, err
		}
		switch c {
		case 0x03:
			return message{kind: msgInterrupt}, nil
		case '$':
			return packet(in)
		}
		// '+' e '-' são dispensáveis sobre TCP, que já garante a entrega.
	}
}

func packet(in *bufio.Reader) (message, error) {
	var data []byte
	var sum byte
	escaped := false
	for {
		c, err := in.ReadByte()
		if err != nil {
			return message{}, err
		}
		if c == '#' {
			break
		}
		sum += c
		switch {
		case escaped:
			data, escaped = append(data, c^0x20), false
		case c == '}':
			escaped = true
		default:
			data = append(data, c)
		}
		if len(data) > maxPacket {
			return message{}, errors.New("gdb: pacote grande demais")
		}
	}
	var check [2]byte
	if _, err := io.ReadFull(in, check[:]); err != nil {
		return message{}, err
	}
	want, err := strconv.ParseUint(string(check[:]), 16, 8)
	if err != nil || byte(want) != sum || escaped {
		return message{kind: msgBad}, nil
	}
	return message{data: string(data)}, nil
}
