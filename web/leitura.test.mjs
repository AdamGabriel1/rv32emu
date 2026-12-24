import test from 'node:test';
import assert from 'node:assert/strict';
import { bits, campos, explicar, frequencia, valor } from './leitura.js';

const regs = o => Object.assign(Array(32).fill(0), o);
test('os campos cobrem os 32 bits sem buraco', () => {
  for (const op of [0x33, 0x13, 0x23, 0x63, 0x37, 0x6f, 0x67, 0x73, 0x5073, 0x7f]) {
    let b = 31; for (const [, alto, baixo] of campos(op)) { assert.equal(alto, b); b = baixo - 1; } assert.equal(b, -1);
  }
});
test('soma, subtração imediata e desvio', () => {
  assert.equal(explicar({ raw: 0x00b50533, valor: 19 }, regs({ 10: 10, 11: 9 })), 'Soma a0 e a1 e guarda em a0: 10 + 9 = 19.');
  assert.equal(explicar({ raw: 0xfff58593, valor: 9 }, regs({ 11: 10 })), 'Tira 1 de a1 e guarda em a1: 10 − 1 = 9.');
  assert.match(explicar({ raw: 0xfe059ce3 }, regs({ 11: 9 })), /a1 é diferente de zero.*sim, então salta/);
});
test('valores com sinal, bits e som', () => {
  assert.equal(valor(0xffffffff), '−1'); assert.equal(valor(0x80000000), '0x80000000');
  assert.equal(bits(0xffffffff, 31, 0) >>> 0, 0xffffffff); assert.equal(bits(0x00b50533, 11, 7), 10);
  assert.ok(Math.abs(frequencia(15) - 523.25) < .1); assert.ok(frequencia(1) < frequencia(2));
});
