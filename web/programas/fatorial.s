# fatorial(5), com pilha e recursão. Termina com 120.
        li   sp, 0x81000000     # a pilha começa no fim da memória e desce
        li   a0, 5
        call fatorial
        slli a0, a0, 1
        ori  a0, a0, 1
        li   t0, 0x10001000
        sw   a0, 0(t0)

fatorial:
        li   t0, 2
        blt  a0, t0, um
        addi sp, sp, -8         # abre espaço e guarda quem chamou
        sw   ra, 0(sp)
        sw   a0, 4(sp)
        addi a0, a0, -1
        call fatorial
        lw   a1, 4(sp)
        lw   ra, 0(sp)
        addi sp, sp, 8
        j    vezes
um:     li   a0, 1
        ret

# a0 = a0 x a1, por somas: este processador não sabe multiplicar.
vezes:  li   t0, 0
v1:     beqz a1, v2
        add  t0, t0, a0
        addi a1, a1, -1
        j    v1
v2:     mv   a0, t0
        ret
