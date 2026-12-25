#!/bin/sh
# Compila e executa a suítes oficiais rv32ui, rv32um e rv32ua (modo M, ambiente "p").
# Uso: scripts/riscv-tests.sh <clone de riscv-software-src/riscv-tests, com submódulos>
# Requer clang e lld com suporte a RISC-V. Não faz parte de go test.
set -eu
suite=$1
here=$(cd "$(dirname "$0")" && pwd)
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
(cd "$here/.." && go build -o "$out/rv32emu" ./cmd/rv32emu)
pass=0 failed=0
for src in "$suite"/isa/rv32u[ima]/*.S; do
  name=$(basename "$(dirname "$src")")-$(basename "$src" .S)
  case $name in
    *-ma_data) echo "FORA DO ESCOPO $name"; continue ;; # acesso desalinhado gera trap
  esac
  clang --target=riscv32 -march=rv32ima_zicsr_zifencei -mabi=ilp32 -nostdlib -static -fuse-ld=lld \
    -I"$suite/env/p" -I"$suite/isa/macros/scalar" -T"$here/riscv-tests.ld" "$src" -o "$out/$name.elf"
  if "$out/rv32emu" run "$out/$name.elf" --max-steps 1000000 2>"$out/log"; then
    echo "PASS $name"; pass=$((pass + 1))
  else
    echo "FAIL $name: $(cat "$out/log")"; failed=$((failed + 1))
  fi
done
echo "aprovados=$pass reprovados=$failed"
[ "$failed" -eq 0 ] && [ "$pass" -gt 0 ]
