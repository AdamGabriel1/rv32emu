# Exercícios guiados de RISC-V

Os programas ficam em `examples/`. `run`, `debug` e `disasm` aceitam um `.s` direto; `asm` gera o binário.

## 0. Ver um programa rodar

    ./rv32emu run examples/ola.s
    ./rv32emu run examples/ola.s --trace 2>&1 | head -20
    ./rv32emu disasm examples/ola.s

No `disasm`, veja que `li s0, 0x10000000` virou `lui` + `addi` e que `la` virou `auipc` + `addi`: são
pseudoinstruções. O texto no fim também aparece como "instruções", porque para a memória são só bytes.

## 1. Laço: `examples/soma.s`

Troque o `TODO` por três instruções. Para conferir:

    ./rv32emu run examples/soma.s; echo $?      # 55

Se der outro número, acompanhe os registradores:

    ./rv32emu debug examples/soma.s
    (rv32) step
    (rv32) regs

<details><summary>Solução</summary>

    add  a0, a0, a1
    addi a1, a1, -1
    bnez a1, laco

</details>

## 2. Pilha e recursão: `examples/pilha.s`

`call` guarda o endereço de volta em `ra`. Uma função que chama outra perde esse valor se não o salvar.
Antes do conserto, o programa sai com 5. O alvo é 120:

    ./rv32emu run examples/pilha.s --max-steps 100000; echo $?

O `--max-steps` protege de um retorno perdido, que costuma virar laço infinito (código 124).

<details><summary>Solução</summary>

    addi sp, sp, -8
    sw   ra, 0(sp)
    sw   a0, 4(sp)
    addi a0, a0, -1
    call fatorial
    lw   a1, 4(sp)
    lw   ra, 0(sp)
    addi sp, sp, 8
    j    vezes

`j vezes` no lugar de `call` + `ret`: `vezes` já volta para quem chamou `fatorial`.

</details>

## 3. Falha de propósito

Acrescente `lw a0, 1(sp)` a um programa e rode. A parada informa `mcause=4`, leitura desalinhada. A tabela
de causas está em [SPEC.md](SPEC.md).
