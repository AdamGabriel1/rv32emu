#!/bin/sh
# Compila um programa em C para o rv32emu, com símbolos para o GDB.
# Uso: scripts/compilar-c.sh programa.c programa.elf     (requer clang e lld)
set -eu
aqui=$(cd "$(dirname "$0")" && pwd)
clang --target=riscv32 -march=rv32i -mabi=ilp32 -mno-relax -O0 -g -ffreestanding -nostdlib -static \
  -fuse-ld=lld -T"$aqui/../examples/c/rv32emu.ld" "$1" -o "$2"
