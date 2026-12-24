package asm

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"rv32emu/internal/disasm"
	rv "rv32emu/internal/rvasm"
)

const base = 0x80000000

// O desmontador é independente do codificador: ida e volta confere os dois.
func TestRoundTrip(t *testing.T) {
	lines := []string{
		"lui a0, 0xfffff", "auipc t6, 0x1", "add s11, a1, a2", "sra a0, a1, a2", "addi sp, sp, -2048",
		"sltiu a0, a1, 2047", "srai a0, a1, 31", "lw ra, -4(sp)", "sb a0, 2047(gp)", "jalr zero, 0(ra)",
		"csrrw zero, mtvec, t0", "csrrsi a0, mstatus, 8", "ecall", "mret",
	}
	out, err := Assemble(strings.Join(lines, "\n"), base)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range lines {
		got := strings.Join(strings.Fields(disasm.Inst(base, binary.LittleEndian.Uint32(out[4*i:]))), " ")
		if got != want {
			t.Errorf("%q virou %q", want, got)
		}
	}
}

func TestLabelsPseudoAndData(t *testing.T) {
	src := `
start:  li   a0, 5          # cabe em 12 bits
        li   a1, 0x80000fff // precisa de duas
loop:   addi a0, a0, -1
        bnez a0, loop
        la   a2, msg
        j    end
msg:    .asciz "a#,\n"
        .byte '#', -1
        .align 2
end:    ret
        .word msg, 0xffffffff`
	want := append(rv.Bytes(rv.ADDI(rv.A0, 0, 5), rv.LUI(rv.A1, 0x80001), rv.ADDI(rv.A1, rv.A1, -1),
		rv.ADDI(rv.A0, rv.A0, -1), rv.BNE(rv.A0, 0, -4),
		rv.AUIPC(rv.A2, 0), rv.ADDI(rv.A2, rv.A2, 12), rv.JAL(0, 12)),
		'a', '#', ',', '\n', 0, '#', 0xff, 0)
	want = append(want, rv.Bytes(rv.JALR(0, rv.RA, 0), base+32, 0xffffffff)...)
	got, err := Assemble(src, base)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("%v\nveio %x\nquer %x", err, got, want)
	}
}

func TestErrorsPointToTheLine(t *testing.T) {
	for src, want := range map[string]string{
		"nop\naddi a0, a0, 2048": "2: addi: 2048 fora",
		"add a0, a1":             "espera 3",
		"add a0, a1, q9":         `"q9"`,
		"j nada":                 `"nada" não existe`,
		"a: nop\na: nop":         "2: rótulo",
		"mul a0, a0, a0":         "desconhecida",
		".byte 256":              "fora do intervalo",
		".byte 1\nnop":           "múltiplo de 4",
		"mv a0":                  "espera 2",
		".space 99999999":        "tamanho",
		"lw a0, a1":              "0(registrador)",
		"la a0":                  "espera 2",
		".asciz abc":             "aspas",
		"":                       "vazio",
		"a: .space 4096\nbeqz a0, a\n beqz a0, a": "longe demais",
	} {
		if _, err := Assemble(src, base); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v (esperava %q)", src, err, want)
		}
	}
}

func TestAssembleLinesMapsSource(t *testing.T) {
	_, got, err := AssembleLines("# nada\n li a0, 0x12345\nx: .byte 1, 2, 3, 4\n j x\n", 0x80000000)
	want := []Line{{2, 0x80000000, 8, true}, {3, 0x80000008, 4, false}, {4, 0x8000000c, 4, true}}
	if err != nil || len(got) != len(want) {
		t.Fatalf("got %v, %v", got, err)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("linha %d: got %v, want %v", i, got[i], want[i])
		}
	}
}
