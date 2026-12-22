# Exercício 2: complete fatorial(n) recursiva. Termina com fatorial(5) = 120.
        li   sp, 0x81000000     # fim da RAM de 16 MiB; a pilha cresce para baixo
        li   a0, 5
        call fatorial
        slli a0, a0, 1
        ori  a0, a0, 1
        li   t0, 0x10001000
        sw   a0, 0(t0)

# vezes(a0, a1) -> a0, por somas repetidas: RV32I não tem multiplicação.
vezes:  li   t0, 0
v1:     beqz a1, v2
        add  t0, t0, a0
        addi a1, a1, -1
        j    v1
v2:     mv   a0, t0
        ret

fatorial:
        li   t0, 2
        blt  a0, t0, um
        # TODO: guarde ra e a0 na pilha, chame fatorial(n-1),
        #       recupere n em a1 e ra, libere a pilha e use vezes
        ret
um:     li   a0, 1
        ret
