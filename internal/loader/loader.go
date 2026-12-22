// Package loader lê imagens cruas e ELF32 RISC-V.
package loader

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"rv32emu/internal/bus"
)

// Kind classifica uma falha de carga.
type Kind string

const (
	KindIO          Kind = "io"
	KindEmpty       Kind = "empty"
	KindBadMagic    Kind = "bad-magic"
	KindTruncated   Kind = "truncated"
	KindUnsupported Kind = "unsupported"
	KindBadSegment  Kind = "bad-segment"
	KindBadEntry    Kind = "bad-entry"
	KindOutOfRange  Kind = "out-of-range"
)

// Error é o único tipo de erro devolvido por este pacote.
type Error struct {
	Kind   Kind
	Detail string
}

func (e *Error) Error() string { return fmt.Sprintf("loader: %s: %s", e.Kind, e.Detail) }

func fail(k Kind, format string, args ...any) error {
	return &Error{k, fmt.Sprintf(format, args...)}
}

// Segment é um trecho contíguo. MemSize pode exceder len(Data): o resto é zero.
type Segment struct {
	Addr       uint32
	Data       []byte
	MemSize    uint32
	Writable   bool
	Executable bool
}

// Image é um programa pronto para ser colocado na RAM.
type Image struct {
	Entry    uint32
	Segments []Segment
}

const elfMagic = "\x7fELF"

// LoadFile lê path e escolhe o formato pelo conteúdo ou pela extensão .elf.
func LoadFile(path string, base uint32) (*Image, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fail(KindIO, "%v", err)
	}
	if strings.HasPrefix(string(data), elfMagic) || strings.EqualFold(filepath.Ext(path), ".elf") {
		return ParseELF(data)
	}
	return ParseBin(data, base)
}

// ParseBin trata data como binário cru carregado e iniciado em base.
func ParseBin(data []byte, base uint32) (*Image, error) {
	switch {
	case len(data) == 0:
		return nil, fail(KindEmpty, "imagem sem conteúdo")
	case base&3 != 0:
		return nil, fail(KindBadEntry, "base 0x%08x não é múltipla de 4", base)
	case uint64(base)+uint64(len(data)) > 1<<32:
		return nil, fail(KindBadSegment, "0x%08x+0x%x passa de 2^32", base, len(data))
	}
	return &Image{base, []Segment{{base, data, uint32(len(data)), true, true}}}, nil
}

// ParseELF aceita executáveis ELF32 little-endian para RISC-V.
func ParseELF(data []byte) (*Image, error) {
	const (
		ehSize, phSize = 52, 32
		ptLoad         = 1
		pfX, pfW       = 1, 2
		flagRVC        = 1
	)
	le := binary.LittleEndian
	if len(data) < 4 && strings.HasPrefix(elfMagic, string(data)) {
		return nil, fail(KindTruncated, "cabeçalho ELF com %d bytes", len(data))
	}
	if !strings.HasPrefix(string(data), elfMagic) {
		return nil, fail(KindBadMagic, "assinatura ELF ausente")
	}
	if len(data) < ehSize {
		return nil, fail(KindTruncated, "cabeçalho ELF com %d bytes, esperados %d", len(data), ehSize)
	}
	for _, c := range []struct {
		name      string
		got, want uint32
	}{
		{"classe", uint32(data[4]), 1},
		{"endianness", uint32(data[5]), 1},
		{"versão", uint32(data[6]), 1},
		{"tipo", uint32(le.Uint16(data[16:])), 2},
		{"máquina", uint32(le.Uint16(data[18:])), 243},
	} {
		if c.got != c.want {
			return nil, fail(KindUnsupported, "%s ELF %d, esperado %d", c.name, c.got, c.want)
		}
	}
	if le.Uint32(data[36:])&flagRVC != 0 {
		return nil, fail(KindUnsupported, "ELF usa a extensão C (instruções comprimidas)")
	}

	img := &Image{Entry: le.Uint32(data[24:])}
	phoff, phentsize, phnum := uint64(le.Uint32(data[28:])), uint64(le.Uint16(data[42:])), uint64(le.Uint16(data[44:]))
	if phnum > 0 && phentsize < phSize {
		return nil, fail(KindUnsupported, "e_phentsize %d, mínimo %d", phentsize, phSize)
	}
	if phoff+phnum*phentsize > uint64(len(data)) {
		return nil, fail(KindTruncated, "tabela de segmentos além do fim do arquivo")
	}
	for i := uint64(0); i < phnum; i++ {
		ph := data[phoff+i*phentsize:]
		filesz, memsz := le.Uint32(ph[16:]), le.Uint32(ph[20:])
		if le.Uint32(ph) != ptLoad || memsz == 0 && filesz == 0 {
			continue
		}
		off, addr, flags := uint64(le.Uint32(ph[4:])), le.Uint32(ph[12:]), le.Uint32(ph[24:])
		if memsz < filesz {
			return nil, fail(KindBadSegment, "segmento %d: memsz 0x%x < filesz 0x%x", i, memsz, filesz)
		}
		if uint64(addr)+uint64(memsz) > 1<<32 {
			return nil, fail(KindBadSegment, "segmento %d: 0x%08x+0x%x passa de 2^32", i, addr, memsz)
		}
		if off+uint64(filesz) > uint64(len(data)) {
			return nil, fail(KindTruncated, "segmento %d além do fim do arquivo", i)
		}
		for _, s := range img.Segments {
			if uint64(addr) < uint64(s.Addr)+uint64(s.MemSize) && uint64(s.Addr) < uint64(addr)+uint64(memsz) {
				return nil, fail(KindBadSegment, "segmento %d em 0x%08x sobrepõe outro em 0x%08x", i, addr, s.Addr)
			}
		}
		img.Segments = append(img.Segments, Segment{addr, data[off : off+uint64(filesz)], memsz, flags&pfW != 0, flags&pfX != 0})
	}
	if len(img.Segments) == 0 {
		return nil, fail(KindEmpty, "ELF sem segmentos PT_LOAD")
	}
	if img.Entry&3 != 0 {
		return nil, fail(KindBadEntry, "entrada 0x%08x não é múltipla de 4", img.Entry)
	}
	for _, s := range img.Segments {
		if s.Executable && img.Entry >= s.Addr && img.Entry-s.Addr < s.MemSize {
			return img, nil
		}
	}
	return nil, fail(KindBadEntry, "entrada 0x%08x fora de segmento executável", img.Entry)
}

// Place copia os segmentos para a RAM zerada e protege os não graváveis.
func (img *Image) Place(ram *bus.Memory) error {
	for _, s := range img.Segments {
		if !ram.Contains(s.Addr, s.MemSize) || !ram.Program(s.Addr, s.Data) {
			return fail(KindOutOfRange, "segmento 0x%08x+0x%x não cabe na RAM (veja --base)", s.Addr, s.MemSize)
		}
		if !s.Writable {
			ram.Protect(s.Addr, s.MemSize)
		}
	}
	return nil
}
