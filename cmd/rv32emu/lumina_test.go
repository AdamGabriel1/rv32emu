package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Precisa do compilador do Lumina; sem LUMINA_DIR o teste é pulado.
func TestLuminaProgram(t *testing.T) {
	if os.Getenv("LUMINA_DIR") == "" {
		t.Skip("defina LUMINA_DIR (e LUMINA_PYTHON) para rodar")
	}
	elf := filepath.Join(t.TempDir(), "p.elf")
	if out, err := exec.Command("../../scripts/compilar-lumina.sh", "../../examples/lumina/peixes.lm", elf).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	code, out, errs := runCLI("", "run", elf)
	if want := "Lumina no RISC-V\ntambaqui\n45.000000\n47.750000\n1307674368000\n"; code != 0 || out != want {
		t.Fatalf("código=%d saída=%q erro=%q", code, out, errs)
	}
}
