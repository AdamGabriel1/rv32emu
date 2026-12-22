# Exercício 1: some 1 + 2 + ... + 10 e termine com o resultado (55) como código de saída.
        li   a0, 0              # soma
        li   a1, 10             # contador
laco:
        # TODO: some a1 em a0, diminua a1 e volte a laco enquanto a1 não for zero

sair:   slli a0, a0, 1          # tohost espera (código << 1) | 1
        ori  a0, a0, 1
        li   t0, 0x10001000
        sw   a0, 0(t0)
