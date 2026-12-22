package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Confere os exemplos e as soluções exatamente como estão no texto dos exercícios.
func TestExamplesAndSolutions(t *testing.T) {
	dir := "../../examples/"
	if code, out, errs := runCLI("", "run", dir+"ola.s"); code != 0 || out != "Ola, RISC-V!\n" {
		t.Fatalf("ola.s: %d %q %s", code, out, errs)
	}
	doc, err := os.ReadFile("../../docs/EXERCICIOS.md")
	if err != nil {
		t.Fatal(err)
	}
	solutions := regexp.MustCompile(`(?s)Solução</summary>\n\n((?:    [^\n]*\n)+)`).FindAllStringSubmatch(string(doc), -1)
	todo := regexp.MustCompile(`(?m)^ +# TODO.*\n(?: +#  .*\n)*`)
	for i, c := range []struct {
		file         string
		before, want int
	}{{"soma.s", 0, 55}, {"pilha.s", 5, 120}} {
		if code, _, _ := runCLI("", "run", dir+c.file); code != c.before {
			t.Errorf("%s sem solução: %d", c.file, code)
		}
		src, err := os.ReadFile(dir + c.file)
		if err != nil {
			t.Fatal(err)
		}
		solved := filepath.Join(t.TempDir(), c.file)
		if err := os.WriteFile(solved, []byte(todo.ReplaceAllLiteralString(string(src), solutions[i][1])), 0o600); err != nil {
			t.Fatal(err)
		}
		if code, _, errs := runCLI("", "run", solved, "--max-steps", "100000"); code != c.want {
			t.Errorf("%s resolvido: %d %s", c.file, code, errs)
		}
		if code, out, errs := runCLI("", "asm", solved); code != 0 || !strings.Contains(out, ".bin: ") {
			t.Errorf("asm: %d %q %q", code, out, errs)
		}
	}
}
