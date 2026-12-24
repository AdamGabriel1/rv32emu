// Package asm é um assembler RV32I de duas passadas, para fins didáticos.
//
// Aceita rótulos, comentários (# e //), as instruções da ISA suportada, as
// pseudoinstruções mais comuns e as diretivas .word, .half, .byte, .ascii,
// .asciz/.string, .space e .align. A saída é um binário cru.
package asm

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"rv32emu/internal/disasm"
	rv "rv32emu/internal/rvasm"
)

// maxSize é a RAM do emulador.
const maxSize = 16 << 20

type stmt struct {
	line int
	addr uint32
	op   string
	args []string
}

type assembler struct {
	labels map[string]uint32
	stmts  []stmt
	base   uint32
	size   uint32
}

// Assemble monta src para execução em base. Os erros começam com o número da linha.
func Assemble(src string, base uint32) ([]byte, error) {
	out, _, err := AssembleLines(src, base)
	return out, err
}

// Line liga uma linha do fonte ao trecho que ela gerou.
type Line struct {
	Source     int // número da linha, a partir de 1
	Addr, Size uint32
	Code       bool // instrução, e não dados
}

// AssembleLines é Assemble com a origem de cada trecho, na ordem dos endereços.
func AssembleLines(src string, base uint32) ([]byte, []Line, error) {
	var lines []Line
	a := &assembler{labels: map[string]uint32{}, base: base}
	// Primeira passada: endereços e rótulos.
	for i, text := range strings.Split(src, "\n") {
		if err := a.scan(i+1, text); err != nil {
			return nil, nil, fmt.Errorf("%d: %w", i+1, err)
		}
	}
	// Segunda passada: codificação.
	out := make([]byte, 0, a.size)
	for _, s := range a.stmts {
		b, err := a.encode(s)
		if err != nil {
			return nil, nil, fmt.Errorf("%d: %s: %w", s.line, s.op, err)
		}
		out = append(out, b...)
		if len(b) > 0 {
			lines = append(lines, Line{s.line, s.addr, uint32(len(b)), s.op[0] != '.'})
		}
	}
	if len(out) == 0 {
		return nil, nil, errors.New("1: programa vazio")
	}
	return out, lines, nil
}

func (a *assembler) scan(line int, text string) error {
	text = strings.TrimSpace(stripComment(text))
	for {
		i := strings.IndexByte(text, ':')
		if i < 0 || !isName(strings.TrimSpace(text[:i])) {
			break
		}
		name := strings.TrimSpace(text[:i])
		if _, dup := a.labels[name]; dup {
			return fmt.Errorf("rótulo %q repetido", name)
		}
		a.labels[name] = a.base + a.size
		text = strings.TrimSpace(text[i+1:])
	}
	if text == "" {
		return nil
	}
	op, rest := text, ""
	if i := strings.IndexAny(text, " \t"); i >= 0 {
		op, rest = text[:i], strings.TrimSpace(text[i:])
	}
	s := stmt{line: line, addr: a.base + a.size, op: strings.ToLower(op), args: splitArgs(rest)}
	n, err := size(s)
	if err != nil {
		return fmt.Errorf("%s: %w", s.op, err)
	}
	if uint64(a.size)+uint64(n) > maxSize {
		return errors.New("o programa passa dos 16 MiB de RAM")
	}
	a.size += n
	a.stmts = append(a.stmts, s)
	return nil
}

// size diz quantos bytes o comando ocupa, sem depender de rótulos.
func size(s stmt) (uint32, error) {
	switch s.op {
	case ".globl", ".global", ".text", ".section":
		return 0, nil
	case ".word", ".half", ".byte":
		return uint32(len(s.args)) * width[s.op], nil
	case ".ascii", ".asciz", ".string":
		b, err := text(s)
		return uint32(len(b)), err
	case ".space", ".align":
		if len(s.args) != 1 {
			return 0, errors.New("espera 1 operando")
		}
		n, err := number(s.args[0])
		if err != nil {
			return 0, err
		}
		if s.op == ".space" {
			if n < 0 || n > maxSize {
				return 0, errors.New("tamanho inválido")
			}
			return uint32(n), nil
		}
		if n < 0 || n > 12 {
			return 0, errors.New("o expoente vai de 0 a 12")
		}
		return -s.addr & (1<<n - 1), nil
	case "la":
		return 8, nil
	case "li":
		if len(s.args) == 2 {
			if v, err := number(s.args[1]); err == nil && !fits12(v) {
				return 8, nil
			}
		}
	}
	return 4, nil
}

var width = map[string]uint32{".word": 4, ".half": 2, ".byte": 1}

type (
	rrr    = func(rd, rs1, rs2 uint32) uint32
	rri    = func(rd, rs1 uint32, imm int32) uint32
	branch = func(rs1, rs2 uint32, off int32) uint32
)

var (
	regReg = map[string]rrr{"add": rv.ADD, "sub": rv.SUB, "sll": rv.SLL, "slt": rv.SLT, "sltu": rv.SLTU,
		"xor": rv.XOR, "srl": rv.SRL, "sra": rv.SRA, "or": rv.OR, "and": rv.AND}
	regImm = map[string]rri{"addi": rv.ADDI, "slti": rv.SLTI, "sltiu": rv.SLTIU, "xori": rv.XORI, "ori": rv.ORI, "andi": rv.ANDI}
	shifts = map[string]rrr{"slli": rv.SLLI, "srli": rv.SRLI, "srai": rv.SRAI}
	// memory: em SB/SH/SW o primeiro registrador é o valor gravado.
	memory = map[string]rri{"lb": rv.LB, "lh": rv.LH, "lw": rv.LW, "lbu": rv.LBU, "lhu": rv.LHU,
		"sb": rv.SB, "sh": rv.SH, "sw": rv.SW, "jalr": rv.JALR}
	branches = map[string]branch{"beq": rv.BEQ, "bne": rv.BNE, "blt": rv.BLT, "bge": rv.BGE, "bltu": rv.BLTU, "bgeu": rv.BGEU}
	csrReg   = map[string]rrr{"csrrw": rv.CSRRW, "csrrs": rv.CSRRS, "csrrc": rv.CSRRC}
	csrImm   = map[string]rrr{"csrrwi": rv.CSRRWI, "csrrsi": rv.CSRRSI, "csrrci": rv.CSRRCI}
	plain    = map[string]uint32{"ecall": rv.ECALL, "ebreak": rv.EBREAK, "mret": rv.MRET, "wfi": rv.WFI, "fence": rv.FENCE,
		"nop": 0x13, "ret": 0x8067}
	// alias reescreve pseudoinstruções; $1, $2... são os operandos recebidos.
	alias = map[string]string{
		"mv": "addi $1 $2 0", "not": "xori $1 $2 -1", "neg": "sub $1 zero $2",
		"seqz": "sltiu $1 $2 1", "snez": "sltu $1 zero $2",
		"j": "jal zero $1", "call": "jal ra $1", "jr": "jalr zero 0($1)",
		"beqz": "beq $1 zero $2", "bnez": "bne $1 zero $2", "bltz": "blt $1 zero $2", "bgez": "bge $1 zero $2",
		"blez": "bge zero $1 $2", "bgtz": "blt zero $1 $2",
		"bgt": "blt $2 $1 $3", "ble": "bge $2 $1 $3", "bgtu": "bltu $2 $1 $3", "bleu": "bgeu $2 $1 $3",
		"csrr": "csrrs $1 $2 zero", "csrw": "csrrw zero $1 $2",
	}
)

func (a *assembler) encode(s stmt) ([]byte, error) {
	if tpl, ok := alias[s.op]; ok {
		if want := strings.Count(tpl, "$"); len(s.args) != want {
			return nil, fmt.Errorf("espera %d operando(s)", want)
		}
		f := strings.Fields(tpl)
		for i := range f {
			for j, arg := range s.args {
				f[i] = strings.Replace(f[i], "$"+strconv.Itoa(j+1), arg, 1)
			}
		}
		s.op, s.args = f[0], f[1:]
	}
	p := &operands{a: a, s: s}
	var words []uint32
	switch op := s.op; {
	case op[0] == '.':
		return a.data(s)
	case op == "li":
		p.want(2)
		rd, v := p.reg(0), p.num(1, math.MinInt32, math.MaxUint32)
		if fits12(v) {
			words = []uint32{rv.ADDI(rd, 0, int32(v))}
		} else {
			hi, lo := split(uint32(v))
			words = []uint32{rv.LUI(rd, hi), rv.ADDI(rd, rd, lo)}
		}
	case op == "la":
		p.want(2)
		hi, lo := split(p.label(1) - s.addr)
		words = []uint32{rv.AUIPC(p.reg(0), hi), rv.ADDI(p.reg(0), p.reg(0), lo)}
	case op == "lui" || op == "auipc":
		p.want(2)
		code := rv.LUI
		if op == "auipc" {
			code = rv.AUIPC
		}
		words = []uint32{code(p.reg(0), uint32(p.num(1, 0, 0xfffff)))}
	case op == "jal":
		if len(s.args) == 1 {
			p.s.args = []string{"ra", s.args[0]}
		}
		p.want(2)
		words = []uint32{rv.JAL(p.reg(0), p.offset(1, 1<<20))}
	case regReg[op] != nil:
		p.want(3)
		words = []uint32{regReg[op](p.reg(0), p.reg(1), p.reg(2))}
	case regImm[op] != nil:
		p.want(3)
		words = []uint32{regImm[op](p.reg(0), p.reg(1), int32(p.num(2, -2048, 2047)))}
	case shifts[op] != nil:
		p.want(3)
		words = []uint32{shifts[op](p.reg(0), p.reg(1), uint32(p.num(2, 0, 31)))}
	case memory[op] != nil:
		p.want(2)
		base, off := p.mem(1)
		words = []uint32{memory[op](p.reg(0), base, off)}
	case branches[op] != nil:
		p.want(3)
		words = []uint32{branches[op](p.reg(0), p.reg(1), p.offset(2, 1<<12))}
	case csrReg[op] != nil:
		p.want(3)
		words = []uint32{csrReg[op](p.reg(0), p.csr(1), p.reg(2))}
	case csrImm[op] != nil:
		p.want(3)
		words = []uint32{csrImm[op](p.reg(0), p.csr(1), uint32(p.num(2, 0, 31)))}
	case plain[op] != 0:
		p.want(0)
		words = []uint32{plain[op]}
	default:
		return nil, errors.New("instrução desconhecida")
	}
	if p.err == nil && s.addr&3 != 0 {
		p.err = errors.New("instrução em endereço não múltiplo de 4; use .align 2 antes")
	}
	return rv.Bytes(words...), p.err
}

func (a *assembler) data(s stmt) ([]byte, error) {
	switch s.op {
	case ".word", ".half", ".byte":
		if len(s.args) == 0 {
			return nil, errors.New("espera ao menos 1 valor")
		}
		w := width[s.op]
		p := &operands{a: a, s: s}
		var out []byte
		for i := range s.args {
			var v int64
			if addr, ok := a.labels[s.args[i]]; ok && w == 4 {
				v = int64(addr)
			} else {
				v = p.num(i, -(1 << (8*w - 1)), 1<<(8*w)-1)
			}
			out = append(out, binary.LittleEndian.AppendUint32(nil, uint32(v))[:w]...)
		}
		return out, p.err
	case ".ascii", ".asciz", ".string":
		return text(s)
	case ".globl", ".global", ".text", ".section", ".space", ".align":
		n, err := size(s)
		return make([]byte, n), err
	}
	return nil, errors.New("diretiva desconhecida")
}

func text(s stmt) ([]byte, error) {
	if len(s.args) != 1 {
		return nil, errors.New("espera 1 texto entre aspas")
	}
	v, err := strconv.Unquote(s.args[0])
	if err != nil || s.args[0][0] != '"' {
		return nil, errors.New("texto inválido; use aspas duplas")
	}
	if s.op != ".ascii" {
		v += "\x00"
	}
	return []byte(v), nil
}

// operands lê operandos guardando o primeiro erro.
type operands struct {
	a   *assembler
	s   stmt
	err error
}

func (p *operands) fail(format string, args ...any) {
	if p.err == nil {
		p.err = fmt.Errorf(format, args...)
	}
}

func (p *operands) want(n int) {
	if len(p.s.args) != n {
		p.fail("espera %d operando(s)", n)
	}
}

func (p *operands) arg(i int) string {
	if i < len(p.s.args) {
		return p.s.args[i]
	}
	return "" // want já registrou o erro
}

func (p *operands) reg(i int) uint32 { return p.regName(p.arg(i)) }

func (p *operands) regName(name string) uint32 {
	if r, ok := registers[strings.ToLower(name)]; ok {
		return r
	}
	p.fail("registrador inválido %q", name)
	return 0
}

func (p *operands) num(i int, lo, hi int64) int64 {
	v, err := number(p.arg(i))
	if err != nil {
		p.fail("%w", err)
	} else if v < lo || v > hi {
		p.fail("%d fora do intervalo %d a %d", v, lo, hi)
	}
	return v
}

func (p *operands) label(i int) uint32 {
	addr, ok := p.a.labels[p.arg(i)]
	if !ok {
		p.fail("rótulo %q não existe", p.arg(i))
	}
	return addr
}

// offset é a distância até um rótulo. Números são recusados: não ficaria claro
// se são endereço ou distância.
func (p *operands) offset(i int, limit int64) int32 {
	off := int64(p.label(i)) - int64(p.s.addr)
	if off < -limit || off >= limit {
		p.fail("rótulo %q longe demais (%d bytes)", p.arg(i), off)
	} else if off&3 != 0 {
		p.fail("rótulo %q não é múltiplo de 4", p.arg(i))
	}
	return int32(off)
}

// mem lê "deslocamento(registrador)".
func (p *operands) mem(i int) (base uint32, off int32) {
	s := p.arg(i)
	open := strings.LastIndexByte(s, '(')
	if open < 0 || !strings.HasSuffix(s, ")") {
		p.fail("%q deveria ter a forma 0(registrador)", s)
		return 0, 0
	}
	base = p.regName(strings.TrimSpace(s[open+1 : len(s)-1]))
	if n := strings.TrimSpace(s[:open]); n != "" {
		v, err := number(n)
		if err != nil {
			p.fail("%w", err)
		} else if !fits12(v) {
			p.fail("deslocamento %d fora do intervalo -2048 a 2047", v)
		}
		off = int32(v)
	}
	return base, off
}

func (p *operands) csr(i int) uint32 {
	if addr, ok := disasm.CSRByName(p.arg(i)); ok {
		return addr
	}
	return uint32(p.num(i, 0, 0xfff))
}

var registers = func() map[string]uint32 {
	m := map[string]uint32{"fp": 8}
	for i := uint8(0); i < 32; i++ {
		m[disasm.Reg(i)] = uint32(i)
		m["x"+strconv.Itoa(int(i))] = uint32(i)
	}
	return m
}()

func number(s string) (int64, error) {
	if len(s) > 2 && s[0] == '\'' {
		if v, err := strconv.Unquote(s); err == nil && v != "" {
			if len(v) == 1 {
				return int64(v[0]), nil
			}
		}
		return 0, fmt.Errorf("caractere inválido %s", s)
	}
	v, err := strconv.ParseInt(s, 0, 64)
	if err != nil {
		return 0, fmt.Errorf("número inválido %q", s)
	}
	return v, nil
}

func fits12(v int64) bool { return v >= -2048 && v <= 2047 }

// split separa um valor em LUI/AUIPC + ADDI. O ADDI estende o sinal, por isso o arredondamento.
func split(v uint32) (hi uint32, lo int32) {
	hi = (v + 0x800) >> 12
	return hi & 0xfffff, int32(v - hi<<12)
}

func isName(s string) bool {
	for i, r := range s {
		if r != '_' && r != '.' && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (i == 0 || r < '0' || r > '9') {
			return false
		}
	}
	return s != ""
}

// quoted chama f para cada byte fora de aspas, até f devolver false.
func quoted(s string, f func(i int) bool) {
	var q byte
	for i := 0; i < len(s); i++ {
		switch {
		case q != 0 && s[i] == '\\':
			i++
		case q != 0:
			if s[i] == q {
				q = 0
			}
		case s[i] == '"' || s[i] == '\'':
			q = s[i]
		default:
			if !f(i) {
				return
			}
		}
	}
}

func stripComment(s string) string {
	end := len(s)
	quoted(s, func(i int) bool {
		if s[i] == '#' || strings.HasPrefix(s[i:], "//") {
			end = i
			return false
		}
		return true
	})
	return s[:end]
}

func splitArgs(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	start := 0
	quoted(s, func(i int) bool {
		if s[i] == ',' {
			out = append(out, strings.TrimSpace(s[start:i]))
			start = i + 1
		}
		return true
	})
	return append(out, strings.TrimSpace(s[start:]))
}
