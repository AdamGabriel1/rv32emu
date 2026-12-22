package loader

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"rv32emu/internal/bus"
)

// phdr descreve um PT_LOAD de teste; os dados ficam após os cabeçalhos.
type phdr struct {
	addr, memsz, flags uint32
	data               []byte
}

func buildELF(entry uint32, segs ...phdr) []byte {
	le := binary.LittleEndian
	h := make([]byte, 52+32*len(segs))
	copy(h, "\x7fELF\x01\x01\x01")
	le.PutUint16(h[16:], 2)
	le.PutUint16(h[18:], 243)
	le.PutUint32(h[24:], entry)
	le.PutUint32(h[28:], 52)
	le.PutUint16(h[42:], 32)
	le.PutUint16(h[44:], uint16(len(segs)))
	var body []byte
	for i, s := range segs {
		p := h[52+32*i:]
		le.PutUint32(p, 1)
		le.PutUint32(p[4:], uint32(len(h)+len(body)))
		le.PutUint32(p[8:], 0xdead0000) // p_vaddr: não deve ser usado
		le.PutUint32(p[12:], s.addr)
		le.PutUint32(p[16:], uint32(len(s.data)))
		le.PutUint32(p[20:], s.memsz)
		le.PutUint32(p[24:], s.flags)
		body = append(body, s.data...)
	}
	return append(h, body...)
}

func validELF() []byte {
	return buildELF(0x1000,
		phdr{0x1000, 4, 5, []byte{1, 2, 3, 4}},
		phdr{0x1004, 8, 6, []byte{9}})
}

func TestELF(t *testing.T) {
	img, err := ParseELF(validELF())
	if err != nil {
		t.Fatal(err)
	}
	ram := bus.NewMemory(0x1000, 0x100)
	if err := img.Place(ram); err != nil {
		t.Fatal(err)
	}
	if v, _ := ram.Load(0x1000, 4); img.Entry != 0x1000 || v != 0x04030201 {
		t.Errorf("entry=%#x palavra=%#x", img.Entry, v)
	}
	if v, _ := ram.Load(0x1004, 4); v != 9 {
		t.Errorf("dados/bss = %#x", v)
	}
	if ram.Store(0x1000, 4, 0) {
		t.Error("segmento sem PF_W deveria ser ROM")
	}
	if !ram.Store(0x1004, 4, 0) {
		t.Error("segmento com PF_W deveria ser gravável")
	}
}

func TestELFErrors(t *testing.T) {
	code := phdr{0x1000, 4, 5, []byte{1, 2, 3, 4}}
	patch := func(off int, v byte) []byte {
		d := validELF()
		d[off] = v
		return d
	}
	for _, c := range []struct {
		name string
		data []byte
		want Kind
	}{
		{"vazio", nil, KindTruncated},
		{"magic", []byte("MZ\x00\x00\x00\x00"), KindBadMagic},
		{"cabeçalho curto", validELF()[:51], KindTruncated},
		{"classe 64", patch(4, 2), KindUnsupported},
		{"big-endian", patch(5, 2), KindUnsupported},
		{"versão", patch(6, 0), KindUnsupported},
		{"ET_DYN", patch(16, 3), KindUnsupported},
		{"x86", patch(18, 3), KindUnsupported},
		{"RVC", patch(36, 1), KindUnsupported},
		{"phentsize", patch(42, 16), KindUnsupported},
		{"tabela truncada", validELF()[:60], KindTruncated},
		{"phoff enorme", patch(31, 0xff), KindTruncated},
		{"dados truncados", validELF()[:52+64+2], KindTruncated},
		{"sem segmentos", buildELF(0), KindEmpty},
		{"memsz<filesz", buildELF(0x1000, phdr{0x1000, 2, 5, code.data}), KindBadSegment},
		{"passa de 2^32", buildELF(0x1000, code, phdr{0xfffffffc, 8, 6, nil}), KindBadSegment},
		{"sobreposição", buildELF(0x1000, code, phdr{0x1002, 4, 6, nil}), KindBadSegment},
		{"entrada fora", buildELF(0x2000, code), KindBadEntry},
		{"entrada em dados", buildELF(0x1000, phdr{0x1000, 4, 6, code.data}), KindBadEntry},
		{"entrada desalinhada", buildELF(0x1002, code), KindBadEntry},
	} {
		_, err := ParseELF(c.data)
		var le *Error
		if !errors.As(err, &le) || le.Kind != c.want {
			t.Errorf("%s: %v, quero tipo %s", c.name, err, c.want)
		}
	}
}

func TestBinAndPlace(t *testing.T) {
	for _, c := range []struct {
		data []byte
		base uint32
		want Kind
	}{{nil, 0, KindEmpty}, {[]byte{1}, 2, KindBadEntry}, {make([]byte, 8), 0xfffffffc, KindBadSegment}} {
		_, err := ParseBin(c.data, c.base)
		var le *Error
		if !errors.As(err, &le) || le.Kind != c.want {
			t.Errorf("base %#x: %v, quero %s", c.base, err, c.want)
		}
	}
	img, err := ParseBin(make([]byte, 32), 0x1000)
	if err != nil {
		t.Fatal(err)
	}
	var le *Error
	if err := img.Place(bus.NewMemory(0x1000, 16)); !errors.As(err, &le) || le.Kind != KindOutOfRange {
		t.Errorf("imagem maior que a RAM: %v", err)
	}
}

func TestLoadFileDetectsFormat(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if img, err := LoadFile(write("sem_extensao", validELF()), 0); err != nil || len(img.Segments) != 2 {
		t.Errorf("ELF por conteúdo: %v", err)
	}
	if img, err := LoadFile(write("a.bin", []byte{1, 2, 3, 4}), 0x4000); err != nil || img.Entry != 0x4000 {
		t.Errorf("binário cru: %v", err)
	}
	var le *Error
	if _, err := LoadFile(write("ruim.elf", []byte("texto")), 0); !errors.As(err, &le) || le.Kind != KindBadMagic {
		t.Errorf(".elf sem magic: %v", err)
	}
	if _, err := LoadFile(filepath.Join(dir, "nada"), 0); !errors.As(err, &le) || le.Kind != KindIO {
		t.Errorf("arquivo ausente: %v", err)
	}
}

// FuzzELF garante que entradas arbitrárias nunca causam panic.
func FuzzELF(f *testing.F) {
	f.Add(validELF())
	f.Add([]byte("\x7fELF"))
	f.Fuzz(func(t *testing.T, data []byte) {
		img, err := ParseELF(data)
		if err != nil {
			return
		}
		if err := img.Place(bus.NewMemory(0x1000, 0x1000)); err != nil {
			var le *Error
			if !errors.As(err, &le) {
				t.Errorf("erro fora do formato único: %v", err)
			}
		}
	})
}
