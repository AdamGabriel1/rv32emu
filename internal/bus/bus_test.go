package bus

import (
	"bytes"
	"errors"
	"testing"
)

func TestMemoryLittleEndian(t *testing.T) {
	b := New(NewMemory(0x80000000, 64))
	if !b.Store(0x80000000, 4, 0x11223344) {
		t.Fatal("store falhou")
	}
	for _, c := range []struct{ addr, size, want uint32 }{
		{0x80000000, 1, 0x44}, {0x80000003, 1, 0x11},
		{0x80000000, 2, 0x3344}, {0x80000002, 2, 0x1122},
		{0x80000000, 4, 0x11223344},
	} {
		if got, ok := b.Load(c.addr, c.size); !ok || got != c.want {
			t.Errorf("Load(%#x,%d) = %#x,%v; quero %#x", c.addr, c.size, got, ok, c.want)
		}
	}
	b.Store(0x80000001, 1, 0xffffffaa)
	if got, _ := b.Load(0x80000000, 4); got != 0x1122aa44 {
		t.Errorf("SB alterou bytes vizinhos: %#x", got)
	}
}

func TestMemoryBounds(t *testing.T) {
	b := New(NewMemory(0x1000, 8))
	for _, c := range []struct {
		addr, size uint32
		ok         bool
	}{
		{0x1000, 4, true}, {0x1004, 4, true}, {0x1007, 1, true},
		{0x1008, 1, false}, {0x1006, 4, false}, {0x0fff, 1, false},
		{0, 4, false}, {0xffffffff, 4, false},
	} {
		if _, ok := b.Load(c.addr, c.size); ok != c.ok {
			t.Errorf("Load(%#x,%d) ok=%v", c.addr, c.size, ok)
		}
		if ok := b.Store(c.addr, c.size, 0); ok != c.ok {
			t.Errorf("Store(%#x,%d) ok=%v", c.addr, c.size, ok)
		}
	}
}

func TestMemoryTopOfAddressSpace(t *testing.T) {
	m := NewMemory(0xfffffff0, 1<<20)
	if !m.Store(0xfffffffc, 4, 7) {
		t.Error("última palavra deveria ser gravável")
	}
	if m.Contains(0xfffffffe, 4) || m.Contains(0, 1) {
		t.Error("endereços não podem dar a volta em 2^32")
	}
}

func TestReadOnlyRange(t *testing.T) {
	m := NewMemory(0, 32)
	m.Program(8, []byte{1, 2, 3, 4})
	m.Protect(8, 4)
	for _, c := range []struct {
		addr, size uint32
		ok         bool
	}{{7, 1, true}, {8, 1, false}, {11, 1, false}, {10, 2, false}, {8, 4, false}, {12, 4, true}} {
		if ok := m.Store(c.addr, c.size, 0); ok != c.ok {
			t.Errorf("Store(%d,%d) ok=%v", c.addr, c.size, ok)
		}
	}
	if v, _ := m.Load(8, 4); v != 0x04030201 {
		t.Errorf("ROM alterada: %#x", v)
	}
}

func TestMapRejectsOverlap(t *testing.T) {
	b := New(NewMemory(0x1000, 0x1000))
	uart := NewUART(&bytes.Buffer{}, nil)
	if err := b.Map(0x3000, 8, uart); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ base, size uint32 }{
		{0x1ffc, 8}, {0x0ffc, 8}, {0x3004, 8}, {0x2ffc, 0x100}, {0x5000, 0}, {0xfffffffc, 8},
	} {
		if b.Map(c.base, c.size, uart) == nil {
			t.Errorf("Map(%#x,%#x) deveria falhar", c.base, c.size)
		}
	}
	if err := b.Map(0x3008, 8, uart); err != nil {
		t.Errorf("região adjacente recusada: %v", err)
	}
}

func TestPeekIgnoresDevices(t *testing.T) {
	b := New(NewMemory(0, 16))
	uart := NewUART(&bytes.Buffer{}, []byte("x"))
	if err := b.Map(UARTBase, UARTSize, uart); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.Peek(UARTBase, 1); ok {
		t.Error("Peek não deve ler MMIO")
	}
	if v, _ := b.Load(UARTBase, 1); v != 'x' {
		t.Errorf("Peek consumiu RX: %#x", v)
	}
}

func TestUART(t *testing.T) {
	var tx bytes.Buffer
	u := NewUART(&tx, []byte("ab"))
	for _, want := range []struct{ off, val uint32 }{{5, 0x61}, {0, 'a'}, {0, 'b'}, {5, 0x60}, {0, 0}} {
		if v, ok := u.Load(want.off, 1); !ok || v != want.val {
			t.Errorf("Load(%d) = %#x; quero %#x", want.off, v, want.val)
		}
	}
	u.Store(3, 1, 0x80) // DLAB: o próximo byte é divisor, não dado
	u.Store(0, 1, 0x01)
	u.Store(3, 1, 0x03)
	u.Store(0, 4, 0x12345600|'k')
	if tx.String() != "k" {
		t.Errorf("TX = %q", tx.String())
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("disco cheio") }

func TestUARTReportsWriteError(t *testing.T) {
	u := NewUART(brokenWriter{}, nil)
	u.Store(0, 1, 'x')
	if u.Err() == nil {
		t.Error("erro de escrita perdido")
	}
}

func TestExit(t *testing.T) {
	var codes []uint32
	e := NewExit(func(c uint32) { codes = append(codes, c) })
	if !e.Store(0, 4, 0) || !e.Store(4, 4, 1) {
		t.Error("zero e a metade alta devem ser aceitos")
	}
	if e.Store(0, 4, 2) {
		t.Error("comando HTIF deveria falhar")
	}
	if len(codes) != 0 {
		t.Fatalf("término indevido: %v", codes)
	}
	e.Store(0, 4, 1)
	e.Store(0, 4, 42<<1|1)
	if len(codes) != 2 || codes[0] != 0 || codes[1] != 42 {
		t.Errorf("códigos = %v", codes)
	}
}

func TestCounters(t *testing.T) {
	c := NewCounters(func() (uint64, uint64) { return 0x1_00000002, 0x3_00000004 })
	for i, want := range []uint32{2, 1, 4, 3} {
		if v, ok := c.Load(uint32(i)*4, 4); !ok || v != want {
			t.Errorf("palavra %d = %d", i, v)
		}
	}
	if _, ok := c.Load(0, 1); ok {
		t.Error("leitura de byte deveria falhar")
	}
	if c.Store(0, 4, 0) {
		t.Error("contadores são somente leitura")
	}
}
