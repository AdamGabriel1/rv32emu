# Escreve uma mensagem na UART e termina com código 0.
        li   s0, 0x10000000     # UART: gravar um byte aqui o transmite
        la   a0, msg
proximo:
        lbu  t0, 0(a0)
        beqz t0, fim            # o texto termina em zero
        sb   t0, 0(s0)
        addi a0, a0, 1
        j    proximo
fim:
        li   t0, 0x10001000     # tohost: (código << 1) | 1 encerra
        li   t1, 1
        sw   t1, 0(t0)

msg:    .asciz "Ola, RISC-V!\n"
