#!/bin/sh
# Compila o emulador para o navegador e deixa web/ pronta para publicar.
set -eu
cd "$(dirname "$0")/.."
GOOS=js GOARCH=wasm go build -trimpath -ldflags='-s -w' -o web/rv32.wasm ./cmd/rv32emu
raiz=$(go env GOROOT)
# o arquivo mudou de pasta no Go 1.24
cp "$raiz/lib/wasm/wasm_exec.js" web/ 2>/dev/null || cp "$raiz/misc/wasm/wasm_exec.js" web/
cp examples/ola.s web/programas/ola.s
