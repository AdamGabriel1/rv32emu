package main

import (
	"os"
	"path/filepath"
	"testing"

	"rv32emu/internal/cpu"
)

// Os programas da página precisam montar e terminar com o código que o comentário promete.
func TestWebPrograms(t *testing.T) {
	want := map[string]uint32{"contagem.s": 55, "alegria.s": 0, "fatorial.s": 120, "ordenar.s": 0}
	sorted := []uint32{0x10, 0x20, 0x30, 0x40, 0x60, 0x70, 0x80, 0x90}
	files, err := filepath.Glob("../../web/programas/*.s")
	if err != nil || len(files) < len(want) {
		t.Fatalf("programas: %v, %v", files, err)
	}
	for _, f := range files {
		if _, ok := want[filepath.Base(f)]; !ok {
			continue // ola.s, copiado de examples/ pela montagem do site
		}
		img, err := loadImage(f, 0x80000000)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		m, err := newMachine(img, 0x80000000, os.Stderr, nil)
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 10000 && !m.hart.Halted(); i++ {
			m.hart.Step()
		}
		if h := m.hart.Halt(); h.Kind != cpu.HaltExit || h.Code != want[filepath.Base(f)] {
			t.Errorf("%s: %s", f, h)
		}
		if filepath.Base(f) == "ordenar.s" {
			n := uint32(len(img.Segments[0].Data))
			for i := uint32(0); i < 8; i++ {
				if v, _ := m.bus.Peek(0x80000000+n-8+i, 1); v != sorted[i] {
					t.Errorf("ordenar: byte %d é %#x", i, v)
				}
			}
		}
	}
}
