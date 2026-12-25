/* O que um programa do Lumina espera do sistema, para rodar no rv32emu sem libc.
 *
 * O compilador do Lumina gera código para LP64: tamanhos, strlen e %ld têm 64
 * bits mesmo aqui. Por isso as assinaturas abaixo diferem das da libc.
 * O RV32I puro não multiplica nem divide, e não tem ponto flutuante; as funções
 * __xxx são as que o clang chama no lugar. */
typedef unsigned char u8;
typedef unsigned u32;
typedef unsigned long long u64;
typedef long long i64;
typedef __builtin_va_list va_list;
typedef union { double d; u64 u; } bits;

#ifndef TESTE_NO_PC
static volatile u8 *const uart = (volatile u8 *)0x10000000;
static volatile u32 *const tohost = (volatile u32 *)0x10001000;
extern u8 _fim_dados[], _pilha[];
int main(int, char **);

__attribute__((naked, section(".text.init"))) void _start(void) {
    __asm__("la sp, _pilha\n"
            "li a0, 0\n"
            "li a1, 0\n"
            "call main\n"
            "j sair\n");
}

__attribute__((used, noreturn)) void sair(int codigo) {
    *tohost = (u32)codigo << 1 | 1;
    for (;;)
        ;
}

int putchar(int c) { *uart = (u8)c; return c; }
#endif

static void falhar(const char *motivo);

/* ---- memória ---- */

void *memcpy(void *d, const void *s, __SIZE_TYPE__ n) {
    for (__SIZE_TYPE__ i = 0; i < n; i++) ((u8 *)d)[i] = ((const u8 *)s)[i];
    return d;
}
void *memmove(void *d, const void *s, __SIZE_TYPE__ n) {
    if ((u8 *)d <= (const u8 *)s) return memcpy(d, s, n);
    while (n--) ((u8 *)d)[n] = ((const u8 *)s)[n];
    return d;
}
void *memset(void *d, int c, __SIZE_TYPE__ n) {
    for (__SIZE_TYPE__ i = 0; i < n; i++) ((u8 *)d)[i] = (u8)c;
    return d;
}

#ifndef TESTE_NO_PC
/* shortcut: free não devolve memória; trocar por uma lista livre se um programa
 * precisar de mais de 15 MiB ao longo da execução. */
void *malloc(u64 n) {
    static u8 *livre;
    if (!livre) livre = _fim_dados;
    livre = (u8 *)(((u32)livre + 15) & ~15u);
    u32 resta = (u32)(_pilha - (1 << 20) - livre); /* 1 MiB fica para a pilha */
    if (n > resta) falhar("memória esgotada");
    u8 *p = livre;
    livre += (u32)n;
    return p;
}
void free(void *p) { (void)p; }

/* ---- textos ---- */

u64 strlen(const char *s) { u32 n = 0; while (s[n]) n++; return n; }
char *strcpy(char *d, const char *s) {
    u32 i = 0;
    do d[i] = s[i]; while (s[i++]);
    return d;
}
char *strcat(char *d, const char *s) { strcpy(d + strlen(d), s); return d; }
char *strncpy(char *d, const char *s, u64 n) {
    u32 i = 0;
    for (; i < n && s[i]; i++) d[i] = s[i];
    for (; i < n; i++) d[i] = 0;
    return d;
}
int strncmp(const char *a, const char *b, u64 n) {
    for (; n; n--, a++, b++)
        if (*a != *b || !*a) return (u8)*a - (u8)*b;
    return 0;
}
int strcmp(const char *a, const char *b) { return strncmp(a, b, ~0ull); }
char *strstr(const char *t, const char *s) {
    u64 n = strlen(s);
    for (;; t++) {
        if (!strncmp(t, s, n)) return (char *)t;
        if (!*t) return 0;
    }
}
i64 atoi(const char *s) {
    while (*s == ' ' || (*s >= '\t' && *s <= '\r')) s++;
    int neg = *s == '-';
    if (neg || *s == '+') s++;
    int v = 0;
    while (*s >= '0' && *s <= '9') v = (v << 3) + (v << 1) + (*s++ - '0');
    return neg ? -v : v;
}
int abs(int v) { return v < 0 ? -v : v; }
#endif

/* ---- inteiros ---- */

u32 __mulsi3(u32 a, u32 b) {
    u32 r = 0;
    for (; a; a >>= 1, b <<= 1) if (a & 1) r += b;
    return r;
}
u64 __muldi3(u64 a, u64 b) {
    u64 r = 0;
    for (; a; a >>= 1, b <<= 1) if (a & 1) r += b;
    return r;
}
/* Divisão por zero segue a instrução DIVU do RISC-V: quociente todo em 1. */
static u64 dividir(u64 a, u64 b, u64 *resto) {
    u64 q = 0, r = 0;
    for (int i = 63; i >= 0; i--) {
        u64 alto = r >> 63;
        r = r << 1 | (a >> i & 1);
        if (alto || r >= b) { r -= b; q |= 1ull << i; }
    }
    *resto = r;
    return q;
}
u64 __udivdi3(u64 a, u64 b) { u64 r; return dividir(a, b, &r); }
u64 __umoddi3(u64 a, u64 b) { u64 r; dividir(a, b, &r); return r; }
i64 __divdi3(i64 a, i64 b) {
    u64 q = __udivdi3(a < 0 ? -(u64)a : (u64)a, b < 0 ? -(u64)b : (u64)b);
    return (a ^ b) < 0 ? -q : q;
}
i64 __moddi3(i64 a, i64 b) {
    u64 r = __umoddi3(a < 0 ? -(u64)a : (u64)a, b < 0 ? -(u64)b : (u64)b);
    return a < 0 ? -r : r;
}
u32 __udivsi3(u32 a, u32 b) { return (u32)__udivdi3(a, b); }
u32 __umodsi3(u32 a, u32 b) { return (u32)__umoddi3(a, b); }
int __divsi3(int a, int b) { return (int)__divdi3(a, b); }
int __modsi3(int a, int b) { return (int)__moddi3(a, b); }

/* ---- double por software, com arredondamento ao par mais próximo ---- */

#define EXP_INF 0x7ff
#define MANT(u) ((u) & 0xfffffffffffffull)
#define SINAL (1ull << 63)
#define NAN_U 0x7ff8000000000000ull

static int nan_(u64 u) { return (u & ~SINAL) > 0x7ff0000000000000ull; }

/* Valor = m * 2^(e-1075), com o bit 52 de m ligado se u não é zero. */
static u64 abrir(u64 u, int *e) {
    u64 m = MANT(u);
    *e = u >> 52 & EXP_INF;
    if (*e) return m | 1ull << 52;
    *e = 1;
    if (m) while (!(m >> 52)) { m <<= 1; --*e; }
    return m;
}
static u64 desce(u64 m, int n) { /* desloca guardando no bit 0 se algo se perdeu */
    if (n <= 0) return m;
    if (n > 63) return m != 0;
    return m >> n | ((m << (64 - n)) != 0);
}
/* Fecha s * m * 2^(e-1075-10): m traz 10 bits extras para arredondar. */
static double fechar(u64 s, int e, u64 m) {
    bits r;
    if (!m) { r.u = s; return r.d; }
    while (m >> 63) { m = desce(m, 1); e++; }
    while (!(m >> 62)) { m <<= 1; e--; }
    if (e < 1) { m = desce(m, 1 - e); e = 0; }
    u32 extra = m & 0x3ff;
    m >>= 10;
    if (extra > 0x200 || (extra == 0x200 && (m & 1))) m++;
    if (e == 0) { r.u = s | m; return r.d; } /* subnormal; se subiu a 2^52, já está certo */
    if (m >> 53) { m >>= 1; e++; }
    r.u = e >= EXP_INF ? s | (u64)EXP_INF << 52 : s | (u64)e << 52 | MANT(m);
    return r.d;
}
double __adddf3(double x, double y) {
    bits a = {x}, b = {y}, r;
    if (nan_(a.u) || nan_(b.u)) { r.u = NAN_U; return r.d; }
    if ((a.u & ~SINAL) < (b.u & ~SINAL)) { bits t = a; a = b; b = t; }
    if ((a.u >> 52 & EXP_INF) == EXP_INF) {
        if ((a.u ^ b.u) == SINAL) a.u = NAN_U;
        return a.d;
    }
    if (!(b.u & ~SINAL)) {
        if (!(a.u & ~SINAL)) a.u &= b.u; /* -0 só se os dois forem */
        return a.d;
    }
    int ea, eb;
    u64 ma = abrir(a.u, &ea) << 10, mb = abrir(b.u, &eb) << 10;
    mb = desce(mb, ea - eb);
    u64 s = a.u & SINAL;
    if ((a.u ^ b.u) >> 63) {
        ma -= mb;
        if (!ma) s = 0;
    } else
        ma += mb;
    return fechar(s, ea, ma);
}
double __negdf2(double x) { bits a = {x}; a.u ^= SINAL; return a.d; }
double __subdf3(double x, double y) { return __adddf3(x, __negdf2(y)); }
double __muldf3(double x, double y) {
    bits a = {x}, b = {y}, r;
    u64 s = (a.u ^ b.u) & SINAL, aa = a.u & ~SINAL, bb = b.u & ~SINAL, inf = (u64)EXP_INF << 52;
    if (nan_(a.u) || nan_(b.u) || (aa == inf && !bb) || (bb == inf && !aa)) { r.u = NAN_U; return r.d; }
    if (aa == inf || bb == inf) { r.u = s | inf; return r.d; }
    if (!aa || !bb) { r.u = s; return r.d; }
    int ea, eb;
    u64 ma = abrir(a.u, &ea), mb = abrir(b.u, &eb), alto = 0, baixo = 0;
    for (int i = 52; i >= 0; i--) { /* produto de 106 bits em alto:baixo */
        alto = alto << 1 | baixo >> 63;
        baixo <<= 1;
        if (mb >> i & 1) { u64 t = baixo + ma; alto += t < baixo; baixo = t; }
    }
    /* o valor é alto:baixo * 2^(ea+eb-2150); fica com 62 bits, ou seja, desce 43 */
    u64 m = alto << 21 | baixo >> 43 | ((baixo << 21) != 0);
    return fechar(s, ea + eb - 1075 + 43 + 10, m);
}
double __divdf3(double x, double y) {
    bits a = {x}, b = {y}, r;
    u64 s = (a.u ^ b.u) & SINAL, aa = a.u & ~SINAL, bb = b.u & ~SINAL, inf = (u64)EXP_INF << 52;
    if (nan_(a.u) || nan_(b.u) || (aa == inf && bb == inf) || (!aa && !bb)) { r.u = NAN_U; return r.d; }
    if (aa == inf || !bb) { r.u = s | inf; return r.d; }
    if (!aa || bb == inf) { r.u = s; return r.d; }
    int ea, eb;
    u64 ma = abrir(a.u, &ea), mb = abrir(b.u, &eb), q = 0;
    for (int i = 0; i < 63; i++) { /* q = ma * 2^62 / mb */
        q <<= 1;
        if (ma >= mb) { ma -= mb; q |= 1; }
        ma <<= 1;
    }
    return fechar(s, ea - eb + 1075 - 62 + 10, q | (ma != 0));
}
/* -1, 0 ou 1; 2 quando há NaN */
static int comparar(double x, double y) {
    bits a = {x}, b = {y};
    if (nan_(a.u) || nan_(b.u)) return 2;
    if (!((a.u | b.u) & ~SINAL) || a.u == b.u) return 0;
    if ((a.u ^ b.u) >> 63) return a.u >> 63 ? -1 : 1;
    return (a.u < b.u) == !(a.u >> 63) ? -1 : 1;
}
int __ltdf2(double a, double b) { return comparar(a, b); }
int __ledf2(double a, double b) { return comparar(a, b); }
int __eqdf2(double a, double b) { return comparar(a, b); }
int __nedf2(double a, double b) { return comparar(a, b); }
int __gtdf2(double a, double b) { int c = comparar(a, b); return c == 2 ? -1 : c; }
int __gedf2(double a, double b) { return __gtdf2(a, b); }
int __unorddf2(double a, double b) { return comparar(a, b) == 2; }

double __floatundidf(u64 v) { /* v * 2^0; abre espaço se passar de 63 bits */
    return v >> 63 ? fechar(0, 1086, desce(v, 1)) : fechar(0, 1085, v);
}
double __floatdidf(i64 v) { return v < 0 ? __negdf2(__floatundidf(-(u64)v)) : __floatundidf(v); }
double __floatsidf(int v) { return __floatdidf(v); }
double __floatunsidf(u32 v) { return __floatundidf(v); }
i64 __fixdfdi(double x) {
    bits a = {x};
    int e = (int)(a.u >> 52 & EXP_INF) - 1075;
    if (e < -52) return 0;
    if (e > 10) return (i64)SINAL; /* fora da faixa, como no x86-64 */
    u64 m = MANT(a.u) | 1ull << 52;
    m = e < 0 ? m >> -e : m << e;
    return a.u >> 63 ? -m : m;
}
int __fixdfsi(double x) { return (int)__fixdfdi(x); }

/* ---- printf ---- */

typedef struct { char *p; u64 cabe, n; } destino; /* p nulo: UART */

static void por(destino *d, char c) {
    if (!d->p) putchar(c);
    else if (d->n + 1 < d->cabe) d->p[d->n] = c;
    d->n++;
}
static int digitos(char *fim, u64 v, u32 base, char dez) { /* escreve de trás para a frente */
    int n = 0;
    do {
        u64 r;
        v = dividir(v, base, &r);
        *--fim = r < 10 ? '0' + r : dez + r - 10;
        n++;
    } while (v);
    return n;
}
static u64 vezes10(u64 v) { return (v << 3) + (v << 1); }

/* Decimal com p casas em b; devolve o tamanho. Exato até 2^63; acima disso, os
 * dígitos depois do 17º podem diferir. */
static int decimal(char *b, double x, int p) {
    static char t[24];
    bits a = {x};
    int n = 0, zeros = 0;
    if (nan_(a.u)) { b[0] = 'n'; b[1] = 'a'; b[2] = 'n'; return 3; }
    if (a.u >> 63) { b[n++] = '-'; a.u &= ~SINAL; }
    if (a.u >> 52 == EXP_INF) { b[n] = 'i'; b[n + 1] = 'n'; b[n + 2] = 'f'; return n + 3; }
    while ((int)(a.u >> 52) - 1075 > 10) { a.d = __divdf3(a.d, 10.0); zeros++; }
    int e;
    u64 m = abrir(a.u, &e), inteiro = 0, fr = 0; /* fr: fração em 60 bits */
    e -= 1075;
    if (e >= 0) inteiro = m << e;
    else {
        if (e > -53) inteiro = m >> -e;
        u64 f = e > -53 ? m & ((1ull << -e) - 1) : m;
        fr = -e <= 60 ? f << (60 + e) : desce(f, -e - 60);
    }
    char cs[20];
    for (int i = 0; i < p; i++) { fr = vezes10(fr); cs[i] = '0' + (fr >> 60); fr &= (1ull << 60) - 1; }
    u64 meio = 1ull << 59;
    if (fr > meio || (fr == meio && ((p ? cs[p - 1] - '0' : inteiro) & 1))) {
        int i = p - 1;
        while (i >= 0 && cs[i] == '9') cs[i--] = '0';
        if (i >= 0) cs[i]++; else inteiro++;
    }
    int k = digitos(t + 24, inteiro, 10, 'a');
    for (int i = 24 - k; i < 24; i++) b[n++] = t[i];
    while (zeros--) b[n++] = '0';
    if (p) b[n++] = '.';
    for (int i = 0; i < p; i++) b[n++] = cs[i];
    return n;
}

static int formatar(destino *d, const char *f, va_list ap) {
    static char b[400];
    for (; *f; f++) {
        if (*f != '%') { por(d, *f); continue; }
        int esq = 0, zero = 0, larg = 0, prec = -1, longo = 0;
        for (f++; *f == '-' || *f == '0'; f++) *f == '-' ? (esq = 1) : (zero = 1);
        if (*f == '*') { larg = __builtin_va_arg(ap, int); f++; }
        for (; *f >= '0' && *f <= '9'; f++) larg = (int)vezes10(larg) + *f - '0';
        if (*f == '.') {
            prec = 0;
            if (*++f == '*') { prec = __builtin_va_arg(ap, int); f++; }
            for (; *f >= '0' && *f <= '9'; f++) prec = (int)vezes10(prec) + *f - '0';
        }
        for (; *f == 'l' || *f == 'z' || *f == 'j'; f++) longo = 1;
        const char *s = b;
        int n = 0;
        switch (*f) {
        case 'd': case 'i': {
            i64 v = longo ? __builtin_va_arg(ap, i64) : __builtin_va_arg(ap, int);
            n = digitos(b + 40, v < 0 ? -(u64)v : (u64)v, 10, 'a');
            if (v < 0) b[40 - ++n] = '-';
            s = b + 40 - n;
            break;
        }
        case 'u': case 'x': case 'X': case 'p': {
            u64 v = longo ? __builtin_va_arg(ap, u64) : __builtin_va_arg(ap, u32);
            n = digitos(b + 40, v, *f == 'u' ? 10 : 16, *f == 'X' ? 'A' : 'a');
            s = b + 40 - n;
            break;
        }
        case 'c': b[0] = (char)__builtin_va_arg(ap, int); n = 1; break;
        case 's':
            s = __builtin_va_arg(ap, const char *);
            if (!s) s = "(null)";
            while ((prec < 0 || n < prec) && s[n]) n++;
            break;
        case 'f': n = decimal(b, __builtin_va_arg(ap, double), prec < 0 ? 6 : prec > 18 ? 18 : prec); break;
        case '%': b[0] = '%'; n = 1; break;
        default: falhar("formato de printf sem suporte");
        }
        int falta = larg - n;
        if (!esq && zero && *f != 's' && *s == '-' && falta > 0) { por(d, *s++); n--; }
        for (; !esq && falta > 0; falta--) por(d, zero ? '0' : ' ');
        for (int i = 0; i < n; i++) por(d, s[i]);
        for (; falta > 0; falta--) por(d, ' ');
    }
    if (d->p && d->cabe) d->p[d->n < d->cabe ? d->n : d->cabe - 1] = 0;
    return (int)d->n;
}

#ifndef TESTE_NO_PC
int printf(const char *f, ...) {
    destino d = {0, 0, 0};
    va_list ap;
    __builtin_va_start(ap, f);
    int n = formatar(&d, f, ap);
    __builtin_va_end(ap);
    return n;
}
int snprintf(char *b, u64 cabe, const char *f, ...) {
    destino d = {b, cabe, 0};
    va_list ap;
    __builtin_va_start(ap, f);
    int n = formatar(&d, f, ap);
    __builtin_va_end(ap);
    return n;
}
static void falhar(const char *motivo) {
    for (const char *s = "erro: "; *s; s++) putchar(*s);
    while (*motivo) putchar(*motivo++);
    putchar('\n');
    sair(1);
}
#endif
