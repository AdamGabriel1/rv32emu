# rv32emu

Emulador RISC-V RV32IMA em Go 1.22+, sem dependências externas: execução, trace,
disassembler e debugger de linha de comando. O comportamento exato (ISA, mapa de
memória, CSRs, traps, formatos e códigos de saída) está em [docs/SPEC.md](docs/SPEC.md).

## Ver funcionando no navegador

`web/` tem a CPU de caixinha: o mesmo emulador, compilado para WebAssembly. Cada
instrução é uma linha de 32 furos numa fita, cada registrador é um dente do
pente, e uma frase conta o que cada passo fez. Dá para voltar passos, editar o
programa e ligar o som.

Ela também toca programas em OFS (Obsidian Fault Script). `web/compilador.js`
traduz um pedaço da linguagem para RV32I: inteiros de 32 bits, textos, listas,
`if`, `cycle`, `while` e `vein`. Cada variável mora em um registrador, com o nome
gravado no dente. Multiplicar e dividir viram rotinas, porque o RV32I não tem
essas instruções. Os testes rodam cada programa no emulador e comparam a saída
com a da execução direta; `web/ofs.js` vem do projeto ofs-por-dentro.

    ./scripts/montar-site.sh
    python3 -m http.server -d web 8000     # abra http://localhost:8000

`web/pipeline.html` mostra as mesmas instruções em um pipeline de cinco etapas,
ciclo a ciclo: esperas, adiantamentos e buscas jogadas fora. É um modelo de livro,
calculado em `web/pipeline.js` sobre o que o emulador executou. O emulador em si
não conta ciclos.

O workflow `site.yml` monta e publica a página no GitHub Pages.

## Compilar e testar

    go build -o rv32emu ./cmd/rv32emu
    go vet ./...
    go test ./...
    go test -race ./...        # requer cgo e um compilador C

## Experimentar

Este programa escreve `Oi` na UART e termina com código 0:

    printf '\267\005\000\020\023\005\360\004\043\200\245\000\023\005\220\006\043\200\245\000\023\005\240\000\043\200\245\000\267\025\000\020\023\005\020\000\043\240\245\000' > oi.bin
    ./rv32emu run oi.bin
    ./rv32emu run oi.bin --trace
    ./rv32emu disasm oi.bin
    ./rv32emu debug oi.bin

## Comandos

| Comando | Opções |
|---|---|
| `run <imagem>` | `--base`, `--max-steps N`, `--trace` (stderr), `--uart-out arquivo`, `--uart-in arquivo` |
| `disasm <imagem>` | `--base`, `--count N` |
| `debug <imagem>` | `--base` |
| `gdb <imagem>` | `--base`, `--port N` (padrão 1234; 0 escolhe uma livre) |

A imagem é um ELF32 RISC-V ou um binário cru. `--base` (padrão `0x80000000`) é o
início da RAM de 16 MiB e o endereço de carga do binário cru.

No debugger: `step`/`s`, `continue`/`c`, `break <hex>`, `del <hex>`, `regs`,
`mem <hex> <len>`, `dis <hex> <count>`, `help`, `quit`/`q`.

## Depurar com o GDB

O comando `gdb` espera o GDB em `127.0.0.1` e deixa depurar C linha a linha, com
variáveis, pilha de chamadas, breakpoints e watchpoints. Serve o `gdb` comum, se
tiver sido compilado com suporte a RISC-V, ou o `riscv64-elf-gdb`.

    scripts/compilar-c.sh examples/c/fatorial.c fatorial.elf   # requer clang e lld
    ./rv32emu gdb fatorial.elf

Em outro terminal:

    gdb fatorial.elf
    (gdb) target remote :1234
    (gdb) break fatorial
    (gdb) continue
    (gdb) backtrace
    (gdb) watch total          # para quando o valor mudar; rwatch e awatch também valem
    (gdb) info registers pc mcause

Ctrl+C no GDB interrompe o programa. Se ele parar por um trap sem tratador, o motivo
aparece no GDB; `jump` retoma em outro ponto. O protocolo não tem senha, por isso a
porta só atende este computador. Detalhes na seção 6 de [docs/SPEC.md](docs/SPEC.md).

## Programas em Lumina

O [Lumina](https://github.com/AdamGabriel1/Lumina) gera código para RISC-V de 32 bits, e `examples/lumina/apoio.c` faz o papel da libc: `printf`, `malloc`, textos, inteiros de 64 bits e decimais por software. Requer clang, lld e o Python com `llvmlite`.

```sh
export LUMINA_DIR=~/Lumina            # onde está o compilador
scripts/compilar-lumina.sh examples/lumina/peixes.lm peixes.elf
./rv32emu run peixes.elf
```

Dos 71 exemplos do Lumina, 53 compilam e 51 dão a mesma saída que no PC. Os outros dois são o `cast_test`, que imprime um endereço de memória, e o `gc_test`, que não terminou no tempo do teste. Os 18 que não compilam usam arquivos, rede, threads ou bibliotecas externas, que o emulador não tem. `free` não devolve memória, então um programa pode alocar no máximo cerca de 15 MiB ao longo da execução.

## Assembler e exercícios

    ./rv32emu run examples/ola.s           # monta e executa
    ./rv32emu asm examples/ola.s -o ola.bin

Comece por [docs/EXERCICIOS.md](docs/EXERCICIOS.md).

## Programas em C

Com clang e lld, compile com `--target=riscv32 -march=rv32i -mabi=ilp32 -nostdlib -static`
e um linker script que comece em `0x80000000`; sem ele, o lld usa um endereço fora da
RAM e a carga falha com `out-of-range`. O programa deve inicializar `sp` e terminar
escrevendo `(código << 1) | 1` em `0x10001000`.

## Suíte oficial (opcional)

    git clone --recurse-submodules https://github.com/riscv-software-src/riscv-tests
    scripts/riscv-tests.sh riscv-tests

Requer clang e lld. `ma_data` é pulado por estar fora do escopo.

## Organização

| Pacote | Papel |
|---|---|
| `internal/bus` | RAM, faixas ROM, UART, `tohost`, contadores |
| `internal/cpu` | decodificação, execução, CSRs, traps |
| `internal/disasm` | texto das instruções |
| `internal/loader` | binário cru e ELF32 |
| `internal/asm` | assembler didático de duas passadas |
| `internal/rvasm` | codificador usado pelo assembler e pelos testes |
| `internal/gdb` | servidor do protocolo remoto do GDB |
| `cmd/rv32emu` | CLI e debugger |

## Limitações

- Sem extensões M, A, F, D, C e Zifencei; código comprimido é recusado na carga.
- Só modo M: sem S/U, PMP, MMU, interrupções ou timer com comparação. O assembler de `.s` e o
  site aceitam só RV32I.
- Acesso desalinhado gera trap; não há emulação.
- `cycle` conta passos, não o tempo de um processador real.
- No `debug`, `continue` não pode ser interrompido sem encerrar o debugger; um laço de mais de uma
  instrução sem breakpoint roda até Ctrl+C. No `gdb`, Ctrl+C só pausa.
- `gdb` atende uma sessão por execução e não lê MMIO, para não alterar os dispositivos.
- O trace usa buffer: ao interromper `run --trace` com Ctrl+C, as últimas linhas se
  perdem. Use `--max-steps`.

## Licença

MIT. Veja [LICENSE](LICENSE).
