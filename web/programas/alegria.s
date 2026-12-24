# Ode à Alegria, de Beethoven. Ligue o som.
# Cada registrador é um dente do pente: mexer nele toca a nota.
# s0 é dó, s1 é ré, a0 é mi, a1 é fá, a2 é sol.
        addi a0, a0, 1
        addi a0, a0, 1
        addi a1, a1, 1
        addi a2, a2, 1
        addi a2, a2, 1
        addi a1, a1, 1
        addi a0, a0, 1
        addi s1, s1, 1
        addi s0, s0, 1
        addi s0, s0, 1
        addi s1, s1, 1
        addi a0, a0, 1
        addi a0, a0, 1
        nop
        addi s1, s1, 1
        addi s1, s1, 1
        nop
        nop
        addi a0, a0, 1
        addi a0, a0, 1
        addi a1, a1, 1
        addi a2, a2, 1
        addi a2, a2, 1
        addi a1, a1, 1
        addi a0, a0, 1
        addi s1, s1, 1
        addi s0, s0, 1
        addi s0, s0, 1
        addi s1, s1, 1
        addi a0, a0, 1
        addi s1, s1, 1
        nop
        addi s0, s0, 1
        addi s0, s0, 1
        nop
        li   t0, 0x10001000
        li   t1, 1
        sw   t1, 0(t0)
