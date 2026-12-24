# Soma 1 + 2 + ... + 10 e termina com o resultado.
        li   a0, 0              # a soma começa vazia
        li   a1, 10             # quem vai ser somado
laco:
        add  a0, a0, a1
        addi a1, a1, -1
        bnez a1, laco           # volta enquanto a1 não for zero

        slli a0, a0, 1          # para encerrar, grava (código << 1) | 1
        ori  a0, a0, 1
        li   t0, 0x10001000
        sw   a0, 0(t0)
