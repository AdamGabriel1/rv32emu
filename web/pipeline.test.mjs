import test from 'node:test';
import assert from 'node:assert/strict';
import { etapaEm, lidos, simular } from './pipeline.js';

const R = (rd, a, b) => ({ raw: b << 20 | a << 15 | rd << 7 | 0x33, reg: rd });
const LW = (rd, a) => ({ raw: a << 15 | 2 << 12 | rd << 7 | 0x03, reg: rd });
const BNE = (a, b) => ({ raw: b << 20 | a << 15 | 1 << 12 | 0x63, reg: -1 });
const fila = (...l) => l.map((p, i) => ({ pc: 0x80000000 + 4 * i, ...p }));
const conta = (l, ad) => { const s = simular(l, ad); return [s.ciclos, s.esperas, s.descartes]; };

test('sem dependência, n instruções levam n + 4 ciclos', () => {
  for (const ad of [true, false]) assert.deepEqual(conta(fila(R(5, 0, 0), R(6, 0, 0), R(7, 0, 0)), ad), [7, 0, 0]);
});
test('resultado de conta: sem espera com adiantamento, duas sem ele', () => {
  const p = fila(R(5, 0, 0), R(6, 5, 0));
  assert.deepEqual(conta(p, true), [6, 0, 0]); assert.deepEqual(conta(p, false), [8, 2, 0]);
  assert.deepEqual(simular(p).linhas[1].adiantados, [{ reg: 5, de: 0, etapa: 'EX' }]);
  assert.deepEqual(conta(fila(R(5, 0, 0), R(7, 0, 0), R(6, 5, 0)), false), [8, 1, 0]);
  assert.deepEqual(conta(fila(R(5, 0, 0), R(7, 0, 0), R(8, 0, 0), R(6, 5, 0)), false), [8, 0, 0]);
});
test('usar o que acabou de vir da memória custa uma espera', () => {
  const p = fila(LW(5, 0), R(6, 5, 5));
  assert.deepEqual(conta(p), [7, 1, 0]);
  assert.equal(simular(p).linhas[1].adiantados[0].etapa, 'MEM');
  assert.deepEqual(conta(fila(LW(5, 0), R(7, 0, 0), R(6, 5, 5))), [7, 0, 0]);
});
test('desvio tomado joga fora duas buscas; não tomado, nenhuma', () => {
  const p = fila(BNE(0, 0), R(5, 0, 0));
  assert.deepEqual(conta(p), [6, 0, 0]);
  p[1].pc = 0x80000040;
  assert.deepEqual(conta(p), [8, 0, 2]);
  const { linhas } = simular(p);
  assert.deepEqual([1, 2, 3, 4, 8, 9].map(c => etapaEm(linhas, 1, c)?.etapa), [undefined, 'fora', 'fora', 'IF', 'WB', undefined]);
});
test('x0 nunca cria dependência', () => {
  assert.deepEqual(lidos(R(5, 0, 0).raw), []);
  assert.deepEqual(conta(fila({ ...R(0, 0, 0), reg: 0 }, R(5, 0, 0))), [6, 0, 0]);
});
test('em sequências ao acaso, cada etapa tem no máximo uma instrução e a conta de ciclos fecha', () => {
  let s = 7; const ale = n => (s = s * 48271 % 2147483647) % n;
  for (let k = 0; k < 200; k++) {
    let pc = 0x80000000;
    const p = Array.from({ length: 25 }, () => { const i = [R, LW, BNE][ale(3)](ale(4), ale(4), ale(4)); const r = { ...i, pc }; pc += ale(4) ? 4 : 64; return r; });
    for (const ad of [true, false]) {
      const r = simular(p, ad);
      assert.equal(r.ciclos, p.length + 4 + r.esperas + r.descartes);
      for (let c = 1; c <= r.ciclos; c++) {
        const ocupadas = p.map((_, i) => etapaEm(r.linhas, i, c)?.etapa).filter(e => e && e !== 'fora');
        assert.equal(new Set(ocupadas).size, ocupadas.length, `ciclo ${c}`);
      }
    }
    assert.ok(simular(p, true).ciclos <= simular(p, false).ciclos);
  }
});
