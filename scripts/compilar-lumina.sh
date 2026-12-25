#!/bin/sh
# Compila um programa do Lumina para o rv32emu.
# Uso: scripts/compilar-lumina.sh programa.lm programa.elf     (requer clang e lld)
# LUMINA_DIR: pasta do compilador. LUMINA_PYTHON: Python com o llvmlite instalado.
set -eu
[ $# -eq 2 ] || { echo "uso: $0 programa.lm programa.elf" >&2; exit 2; }
aqui=$(cd "$(dirname "$0")" && pwd)
dir=${LUMINA_DIR:-$aqui/../../../linguagem-ofs/Lumina}
[ -d "$dir/lumina_cli" ] || { echo "Lumina não encontrado em $dir; defina LUMINA_DIR" >&2; exit 1; }
fonte=$(realpath "$1")
dir=$(cd "$dir" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
# O compilador grava um output.ll na pasta atual: roda na temporária.
(cd "$tmp" && PYTHONPATH=$dir "${LUMINA_PYTHON:-python3}" - "$fonte" p.ll) >"$tmp/log" 2>&1 <<'PY' || { cat "$tmp/log" >&2; exit 1; }
import sys
from lumina_cli.compiler import compile_lumina
ir = compile_lumina(sys.argv[1], use_cache=False, is_no_gc=True, on_error=print, target_triple="riscv32-unknown-elf")
if not ir:
    sys.exit(1)
open(sys.argv[2], "w").write(ir)
PY
clang --target=riscv32 -march=rv32i -mabi=ilp32 -mno-relax -O1 -ffreestanding -fno-builtin -nostdlib -static \
  -Wno-override-module -fuse-ld=lld -T"$aqui/../examples/c/rv32emu.ld" \
  "$tmp/p.ll" "$aqui/../examples/lumina/apoio.c" -o "$2"
