# Põe oito bytes em ordem, trocando vizinhos. Olhe a memória.
        la   s0, lista
        li   s1, 7              # quantos pares olhar
volta:
        mv   t0, s0
        mv   t1, s1
par:
        lbu  t2, 0(t0)
        lbu  t3, 1(t0)
        bgeu t3, t2, certo
        sb   t3, 0(t0)          # fora de ordem: troca
        sb   t2, 1(t0)
certo:
        addi t0, t0, 1
        addi t1, t1, -1
        bnez t1, par
        addi s1, s1, -1
        bnez s1, volta

        li   t0, 0x10001000
        li   t1, 1
        sw   t1, 0(t0)

lista:  .byte 0x70, 0x20, 0x90, 0x10, 0x60, 0x30, 0x80, 0x40
