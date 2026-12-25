// Package bus implementa o barramento de 32 bits: RAM com faixas somente
// leitura e dispositivos MMIO plugáveis.
package bus

import (
	"encoding/binary"
	"fmt"
)

// Device é um dispositivo mapeado em memória. O barramento garante que
// off+size cabe na região e que size é 1, 2 ou 4. Devolver false significa
// falha de acesso.
type Device interface {
	Load(off, size uint32) (uint32, bool)
	Store(off, size, val uint32) bool
}

type region struct {
	base, size uint32
	dev        Device
}

func (r region) contains(addr, size uint32) bool {
	off := addr - r.base
	return addr >= r.base && off < r.size && size <= r.size-off
}

// Bus liga uma RAM principal a dispositivos MMIO.
type Bus struct {
	ram     *Memory
	devices []region
}

// New cria um barramento cuja memória principal é ram.
func New(ram *Memory) *Bus { return &Bus{ram: ram} }

// Map conecta dev em [base, base+size). Sobreposição é erro.
func (b *Bus) Map(base, size uint32, dev Device) error {
	end := uint64(base) + uint64(size)
	if size == 0 || end > 1<<32 {
		return fmt.Errorf("bus: região inválida 0x%08x+0x%x", base, size)
	}
	regions := append([]region{{b.ram.base, uint32(len(b.ram.data)), nil}}, b.devices...)
	for _, r := range regions {
		if uint64(base) < uint64(r.base)+uint64(r.size) && uint64(r.base) < end {
			return fmt.Errorf("bus: região 0x%08x+0x%x sobrepõe 0x%08x+0x%x", base, size, r.base, r.size)
		}
	}
	b.devices = append(b.devices, region{base, size, dev})
	return nil
}

// Load lê size bytes (1, 2 ou 4) em little-endian, com extensão de zeros.
func (b *Bus) Load(addr, size uint32) (uint32, bool) {
	if v, ok := b.ram.Load(addr, size); ok {
		return v, true
	}
	for _, r := range b.devices {
		if r.contains(addr, size) {
			return r.dev.Load(addr-r.base, size)
		}
	}
	return 0, false
}

// Store grava os size bytes baixos de val em little-endian.
func (b *Bus) Store(addr, size, val uint32) bool {
	if b.ram.Contains(addr, size) {
		return b.ram.Store(addr, size, val)
	}
	for _, r := range b.devices {
		if r.contains(addr, size) {
			return r.dev.Store(addr-r.base, size, val)
		}
	}
	return false
}

// Peek lê somente da RAM, sem efeitos colaterais. É usado na busca de
// instruções e na inspeção pelo debugger.
func (b *Bus) Peek(addr, size uint32) (uint32, bool) { return b.ram.Load(addr, size) }

// Poke grava na RAM a pedido de um depurador, inclusive em faixas somente
// leitura. Não alcança dispositivos.
func (b *Bus) Poke(addr uint32, data []byte) bool { return b.ram.Program(addr, data) }

type span struct{ base, size uint32 }

// Memory é a RAM, endereçada por endereço absoluto.
type Memory struct {
	base     uint32
	data     []byte
	readOnly []span
}

// NewMemory cria uma RAM zerada em [base, base+size), truncada em 2^32.
func NewMemory(base, size uint32) *Memory {
	if room := 1<<32 - uint64(base); uint64(size) > room {
		size = uint32(room)
	}
	return &Memory{base: base, data: make([]byte, size)}
}

// Contains informa se [addr, addr+size) está inteiro na RAM.
func (m *Memory) Contains(addr, size uint32) bool {
	off, n := addr-m.base, uint32(len(m.data))
	return addr >= m.base && off <= n && size <= n-off
}

// Load lê size bytes em little-endian.
func (m *Memory) Load(addr, size uint32) (uint32, bool) {
	if !m.Contains(addr, size) {
		return 0, false
	}
	p := m.data[addr-m.base:]
	switch size {
	case 1:
		return uint32(p[0]), true
	case 2:
		return uint32(binary.LittleEndian.Uint16(p)), true
	case 4:
		return binary.LittleEndian.Uint32(p), true
	}
	return 0, false
}

// Store grava size bytes em little-endian; falha em faixas somente leitura.
func (m *Memory) Store(addr, size, val uint32) bool {
	if !m.Contains(addr, size) {
		return false
	}
	for _, r := range m.readOnly {
		if uint64(addr) < uint64(r.base)+uint64(r.size) && uint64(r.base) < uint64(addr)+uint64(size) {
			return false
		}
	}
	p := m.data[addr-m.base:]
	switch size {
	case 1:
		p[0] = byte(val)
	case 2:
		binary.LittleEndian.PutUint16(p, uint16(val))
	case 4:
		binary.LittleEndian.PutUint32(p, val)
	default:
		return false
	}
	return true
}

// Program copia data para addr, ignorando a proteção de escrita. Serve ao
// carregador de imagens, não ao programa emulado.
func (m *Memory) Program(addr uint32, data []byte) bool {
	if uint64(len(data)) > uint64(len(m.data)) || !m.Contains(addr, uint32(len(data))) {
		return false
	}
	copy(m.data[addr-m.base:], data)
	return true
}

// Protect torna [addr, addr+size) somente leitura (ROM).
func (m *Memory) Protect(addr, size uint32) {
	m.readOnly = append(m.readOnly, span{addr, size})
}
