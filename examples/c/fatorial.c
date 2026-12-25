/* Soma os fatoriais de 1 a 5 (1+2+6+24+120 = 153). Feito para depurar com o GDB. */
static volatile unsigned *const tohost = (volatile unsigned *)0x10001000;

int total;

/* O RV32I não multiplica: soma repetida. */
static int vezes(int a, int b) {
    int r = 0;
    while (b-- > 0)
        r += a;
    return r;
}

int fatorial(int n) {
    if (n <= 1)
        return 1;
    return vezes(n, fatorial(n - 1));
}

int main(void) {
    for (int i = 1; i <= 5; i++)
        total += fatorial(i);
    return total == 153 ? 0 : 1;
}

__attribute__((naked, section(".text.init"))) void _start(void) {
    __asm__("la sp, _pilha\n"
            "call main\n"
            "j fim\n");
}

__attribute__((used, noreturn)) void fim(int codigo) {
    *tohost = (unsigned)codigo << 1 | 1;
    for (;;)
        ;
}
