// Compila OFS, roda no emulador de verdade e compara com a execução direta. Precisa de scripts/montar-site.sh antes.
import test from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { analisar, ErroOfs, executar } from './ofs.js';
import { compilar } from './compilador.js';

const aqui = f => new URL(f, import.meta.url);
(0, eval)(readFileSync(aqui('./wasm_exec.js'), 'utf8'));
const go = new Go(); go.run((await WebAssembly.instantiate(readFileSync(aqui('./rv32.wasm')), go.importObject)).instance);
function rodar(fonte) { const { asm } = compilar(fonte), r = rv32.montar(asm); assert.equal(r.erro, undefined, `${r.linha}: ${r.erro}\n${asm.split('\n')[r.linha - 1]}`); rv32.ir(3e6); const e = rv32.estado(); assert.ok(e.parado, 'não terminou'); return e; }

const CASOS = [
  'echo(2 + 3 * 4 - 1); echo((2 + 3) * 4); echo(10 - 3 - 2); echo(-7 / 2); echo(-7 % 3); echo(7 / -2); echo(7 % -3); echo(-8 / -3);',
  'echo(0); echo(10); echo(100200); echo(-2147483647); echo(2147483647); echo(46341 * 46340); echo(2147483647 / 1); echo(-6 * 7); echo(1000000 % 7);',
  'echo(1 < 2); echo(2 <= 2); echo(3 >= 4); echo(1 != 1); echo(5 == 5); echo(!(5 == 5)); echo(true == false); echo(1 < 2 && 3 < 2 || 4 > 3);',
  'forge x = 5; x -= 2; x *= 4; x /= 3; echo(x); x %= 3; echo(x); x--; echo(x); echo(-(x + 1)); echo("x = " + x + "; dobro " + x * 2);',
  'forge i = 0; while (i < 5) { i++; if (i == 2) { continue; } if (i == 4) { break; } echo(i); } echo("fim");',
  'forge x = 1; if (x > 5) { echo("a"); } else if (x > 0) { forge x = 9; echo(x); } else { echo("c"); } echo(x);',
  'forge v = [3, 1, 2]; v[1] = 9; v[0] += 5; v[v[2]] *= 2; cycle (x in v) { if (x == 9) { continue; } echo(x); } echo(v[1] + v[2] * v[0]);',
  'vein f(a: stone, b: stone) -> stone { a = a + 1; return a * b; } echo(1 + 2 * f(3, f(1, 2)) - f(1, 1) * 3); forge s = "oi"; echo(s, "!", 3);',
  'vein par(n: stone) -> bool { return n % 2 == 0; } vein diz(n: stone, t: obsidian) -> void { if (n == 0) { return; } echo(t + n); diz(n - 1, t); } diz(3, "n"); if (par(4) && !par(3)) { echo("ação"); }',
  'vein d() -> bool { echo("d"); return true; } if (false && d()) { echo("n"); } forge q = true || d(); echo(q); forge w = true && d(); echo(w);',
  'vein soma() -> stone { forge v = [1, 2, 3]; forge s = 0; cycle (x in v) { s += x; } return s; } forge v = [10, 20]; echo(soma() + v[1] + soma());',
];
const arquivos = readdirSync(aqui('./programas/')).filter(f => f.endsWith('.ofs')).map(f => readFileSync(aqui('./programas/' + f), 'utf8'));
for (const s of [...CASOS, ...arquivos]) test(`mesma saída: ${s.slice(0, 60).replace(/\n/g, ' ')}`, () => {
  const r = executar(analisar(s)); if (r.erro) assert.match(r.erro.message, /Parei depois/); const e = rodar(s); assert.equal(e.fim, 0); if (!r.erro) assert.equal(e.saida, r.saida);
});
test('erros ao rodar param com aviso e código 1', () => {
  for (const [s, m] of [['echo(1 / 0);', /zero/], ['forge v = [1, 2]; echo(v[2]);', /fora da lista/], ['forge v = [1, 2]; forge i = -1; v[i] = 3;', /fora da lista/]]) { const e = rodar(s); assert.equal(e.fim, 1); assert.match(e.saida, m); }
});
test('o que não cabe no processador é explicado', () => {
  for (const [s, m] of [['echo(1.5);', /inteiros/], ['forge x: crystal = 1;', /inteiros/], ['echo(3000000000);', /32 bits/], ['forge s = "a" + 1;', /dentro do echo/], ['echo(1 + true);', /número/], ['if (1) { }', /condição/], [`${Array.from({ length: 13 }, (_, i) => `forge x${i} = 1;`).join('')}`, /demais/]]) assert.throws(() => compilar(s), e => e instanceof ErroOfs && m.test(e.message), s);
});
test('cada linha sabe de onde veio e quem mora em cada registrador', () => {
  const { asm, linhas } = compilar('forge soma = 0;\nsoma += 5;'), i = asm.split('\n').findIndex(l => /addi s0, s0, 5/.test(l)); assert.equal(linhas[i].linha, 2); assert.equal(linhas[i].nomes[8], 'soma');
});
