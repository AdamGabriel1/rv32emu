package main

import (
	"bufio"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestRealGDB depura um programa em C com o GDB de verdade. É pulado onde
// faltarem as ferramentas.
func TestRealGDB(t *testing.T) {
	for _, tool := range []string{"gdb", "clang", "ld.lld"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("sem %s", tool)
		}
	}
	if out, err := exec.Command("gdb", "-nx", "-batch", "-ex", "set architecture riscv:rv32").CombinedOutput(); err != nil ||
		strings.Contains(string(out), "Undefined item") {
		t.Skip("este GDB não conhece RISC-V")
	}
	dir := t.TempDir()
	emu, elf := filepath.Join(dir, "rv32emu"), filepath.Join(dir, "fatorial.elf")
	for _, cmd := range []*exec.Cmd{
		exec.Command("go", "build", "-o", emu, "."),
		exec.Command("../../scripts/compilar-c.sh", "../../examples/c/fatorial.c", elf),
	} {
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", cmd.Args, err, out)
		}
	}

	server := exec.Command(emu, "gdb", elf, "--port", "0")
	stderr, err := server.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer server.Process.Kill()
	log := bufio.NewReader(stderr)
	line, _ := log.ReadString('\n')
	addr := regexp.MustCompile(`127\.0\.0\.1:\d+`).FindString(line)
	if addr == "" {
		t.Fatalf("sem endereço em %q", line)
	}

	args := []string{"-nx", "-batch", elf}
	for _, c := range []string{
		"set remotetimeout 10", "target remote " + addr,
		"break fatorial if n == 3", "continue", "print n", "backtrace",
		"watch total", "continue", "continue",
		"info registers pc mcause", "stepi", "delete", "print total", "continue",
	} {
		args = append(args, "-ex", c)
	}
	out, err := exec.Command("gdb", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("gdb: %v\n%s", err, out)
	}
	for _, want := range []string{
		`Breakpoint 1, fatorial \(n=3\) at .*fatorial\.c:\d+`, `\$1 = 3`, `#1 .* main \(\) at .*fatorial\.c`,
		`Hardware watchpoint 2: total`, `Old value = 3\nNew value = 9`,
		`mcause +0x0`, `\$2 = 9`, `exited normally`,
	} {
		if !regexp.MustCompile(want).Match(out) {
			t.Errorf("faltou %q em:\n%s", want, out)
		}
	}
	rest, _ := log.ReadString('\n')
	if err := server.Wait(); err != nil || !strings.HasPrefix(rest, "halt: exit code=0") {
		t.Errorf("servidor: %v, %q", err, rest)
	}
}

func TestGDBUsage(t *testing.T) {
	img := imageFile(t, helloProgram())
	if code, _, errs := runCLI("", "gdb", img, "--port", "70000"); code != exitUsage || !strings.Contains(errs, "porta inválida") {
		t.Errorf("code=%d err=%q", code, errs)
	}
	if code, _, _ := runCLI("", "gdb"); code != exitUsage {
		t.Errorf("sem imagem: code=%d", code)
	}
}
