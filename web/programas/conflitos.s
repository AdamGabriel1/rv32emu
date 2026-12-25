# Soma uma lista de quatro números e passa por todos os conflitos.
_start:
	la	s0, lista
	li	s1, 4		# quantos faltam
	li	a0, 0		# a soma
volta:
	lw	t0, 0(s0)	# t0 só chega no fim de MEM
	add	a0, a0, t0	# precisa de t0 já: espera um ciclo
	addi	s0, s0, 4
	addi	s1, s1, -1
	bnez	s1, volta	# usa s1 na hora; se salta, joga fora duas buscas
	la	t1, soma
	sw	a0, 0(t1)
	li	t2, 0x10001000
	li	t3, 1
	sw	t3, 0(t2)	# encerra

lista:	.word 3, 5, 7, 11
soma:	.word 0
