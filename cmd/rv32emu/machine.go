package main

import (
	"fmt"
	"io"

	"rv32emu/internal/bus"
	"rv32emu/internal/cpu"
	"rv32emu/internal/disasm"
	"rv32emu/internal/loader"
)

const ramSize = 16 << 20

// machine é a placa emulada: HART, RAM e os dispositivos padrão.
type machine struct {
	hart *cpu.Hart
	bus  *bus.Bus
	uart *bus.UART
}

func newMachine(img *loader.Image, base uint32, tx io.Writer, rx []byte) (*machine, error) {
	ram := bus.NewMemory(base, ramSize)
	if err := img.Place(ram); err != nil {
		return nil, err
	}
	b := bus.New(ram)
	m := &machine{hart: cpu.New(b, img.Entry), bus: b, uart: bus.NewUART(tx, rx)}
	for _, d := range []struct {
		base, size uint32
		dev        bus.Device
	}{
		{bus.UARTBase, bus.UARTSize, m.uart},
		{bus.ExitBase, bus.ExitSize, bus.NewExit(m.hart.Exit)},
		{bus.CountersBase, bus.CountersSize, bus.NewCounters(m.hart.Counters)},
	} {
		if err := b.Map(d.base, d.size, d.dev); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// formatEvent produz a linha de trace de um passo.
func formatEvent(ev cpu.Event) string {
	inst := fmt.Sprintf("%08x: --------", ev.PC)
	if ev.Fetched {
		inst = disasm.Line(ev.PC, ev.Raw)
	}
	effect := ""
	switch {
	case ev.Trapped:
		effect = " ; trap " + ev.Trap.String()
	case ev.RegWritten:
		effect = fmt.Sprintf(" ; %s=0x%08x", disasm.Reg(ev.Reg), ev.RegValue)
	case ev.StoreSize != 0:
		effect = fmt.Sprintf(" ; [0x%08x]=0x%0*x", ev.StoreAddr, 2*ev.StoreSize, ev.StoreValue)
	}
	return fmt.Sprintf("#%d %s%s", ev.Seq, inst, effect)
}
