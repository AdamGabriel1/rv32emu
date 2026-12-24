//go:build js

// No navegador, o emulador vira o objeto global rv32, usado por web/pagina.js.
package main

import (
	"bytes"
	"strconv"
	"strings"
	"syscall/js"

	"rv32emu/internal/asm"
	"rv32emu/internal/cpu"
	"rv32emu/internal/disasm"
	"rv32emu/internal/loader"
)

const base = 0x80000000

type sessao struct {
	img *loader.Image
	m   *machine
	tx  bytes.Buffer
}

func (s *sessao) reiniciar() error {
	s.tx.Reset()
	m, err := newMachine(s.img, base, &s.tx, nil)
	s.m = m
	return err
}

func main() {
	var s sessao
	obj := js.Global().Get("Object")
	js.Global().Set("rv32", obj.New())
	rv := js.Global().Get("rv32")

	// montar(fonte) devolve {erro, linha} ou {fita: [{pc, raw, texto, linha, codigo}]}.
	rv.Set("montar", js.FuncOf(func(_ js.Value, a []js.Value) any {
		falha := func(err error) any {
			num, texto, _ := strings.Cut(err.Error(), ": ")
			linha, e := strconv.Atoi(num)
			if e != nil {
				texto = err.Error()
			}
			return map[string]any{"erro": texto, "linha": linha}
		}
		data, lines, err := asm.AssembleLines(a[0].String(), base)
		if err != nil {
			return falha(err)
		}
		img, err := loader.ParseBin(data, base)
		if err != nil {
			return falha(err)
		}
		s = sessao{img: img}
		if err := s.reiniciar(); err != nil {
			return falha(err)
		}
		fita := []any{}
		for _, l := range lines {
			for off := uint32(0); off < l.Size; off += 4 {
				pc := l.Addr + off
				raw, _ := s.m.bus.Peek(pc&^3, 4)
				texto := "dados"
				if l.Code {
					texto = disasm.Inst(pc, raw)
				}
				if n := len(fita); n > 0 && fita[n-1].(map[string]any)["pc"] == pc&^3 {
					continue // dois dados pequenos na mesma palavra
				}
				fita = append(fita, map[string]any{"pc": pc &^ 3, "raw": raw, "texto": texto, "linha": l.Source, "codigo": l.Code})
			}
		}
		return map[string]any{"fita": fita}
	}))

	// passo() executa uma instrução e devolve o que mudou.
	rv.Set("passo", js.FuncOf(func(js.Value, []js.Value) any {
		if s.m == nil || s.m.hart.Halted() {
			return nil
		}
		ev := s.m.hart.Step()
		r := map[string]any{"seq": float64(ev.Seq), "pc": ev.PC, "raw": ev.Raw, "reg": -1, "bytes": ev.StoreSize}
		if ev.RegWritten {
			r["reg"], r["valor"] = int(ev.Reg), ev.RegValue
		}
		if ev.StoreSize > 0 {
			r["endereco"], r["gravado"] = ev.StoreAddr, ev.StoreValue
		}
		if ev.Trapped {
			r["trap"] = ev.Trap.String()
		}
		return r
	}))

	// ir(n) recomeça e executa até n passos, ou até parar. Devolve quantos deu.
	rv.Set("ir", js.FuncOf(func(_ js.Value, a []js.Value) any {
		if s.img == nil || s.reiniciar() != nil {
			return 0
		}
		n, limite := 0, a[0].Int()
		for n < limite && !s.m.hart.Halted() {
			s.m.hart.Step()
			n++
		}
		return n
	}))

	rv.Set("estado", js.FuncOf(func(js.Value, []js.Value) any {
		if s.m == nil {
			return nil
		}
		regs := make([]any, 32)
		for i := range regs {
			regs[i] = s.m.hart.Reg(uint8(i))
		}
		r := map[string]any{"pc": s.m.hart.PC(), "regs": regs, "saida": s.tx.String(), "parado": s.m.hart.Halted()}
		if h := s.m.hart.Halt(); s.m.hart.Halted() {
			r["motivo"] = h.String()
			if h.Kind == cpu.HaltExit {
				r["fim"] = h.Code
			}
		}
		return r
	}))

	// memoria(endereco, n) devolve n bytes; -1 onde não há RAM.
	rv.Set("memoria", js.FuncOf(func(_ js.Value, a []js.Value) any {
		out := make([]any, min(a[1].Int(), 4096))
		for i := range out {
			out[i] = -1
			if s.m != nil {
				if v, ok := s.m.bus.Peek(uint32(a[0].Float())+uint32(i), 1); ok {
					out[i] = v
				}
			}
		}
		return out
	}))
	select {}
}
