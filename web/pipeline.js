// Pipeline clássico de cinco etapas sobre as instruções que o emulador executou. Sem DOM, para poder testar.
// O emulador diz o que rodou; aqui só se calcula em que ciclo cada etapa aconteceria.
export const ETAPAS = ['IF', 'ID', 'EX', 'MEM', 'WB'];

/** Registradores que a instrução lê, sem x0. */
export function lidos(raw) {
  const op = raw & 0x7f, f3 = raw >>> 12 & 7, a = raw >>> 15 & 31, b = raw >>> 20 & 31;
  const r = [0x33, 0x23, 0x63, 0x2f].includes(op) ? [a, b] : [0x13, 0x03, 0x67].includes(op) || (op === 0x73 && f3 > 0 && f3 < 4) ? [a] : [];
  return [...new Set(r)].filter(Boolean);
}
const daMemoria = raw => [0x03, 0x2f].includes(raw & 0x7f);

/**
 * passos: [{pc, raw, reg}] na ordem em que rodaram; reg é o registrador escrito, ou -1.
 * Regras: desvios resolvidos em EX, busca sempre em frente, memória em um ciclo, e o banco de
 * registradores escreve na primeira metade do ciclo e lê na segunda.
 * Cada linha traz o ciclo em que a instrução entra em if, id e ex (MEM e WB vêm logo depois de EX).
 */
export function simular(passos, adiantar = true) {
  const linhas = [], escritor = Array(32).fill(-1);
  let esperas = 0, saltos = 0;
  passos.forEach((p, i) => {
    const ant = linhas[i - 1];
    const busca = !ant ? 1 : ant.saltou ? ant.ex + 1 : ant.id;
    const id = Math.max(busca + 1, ant ? ant.ex : 0);
    let ex = id + 1;
    const fontes = lidos(p.raw).filter(r => escritor[r] >= 0).map(r => ({ reg: r, de: escritor[r] }));
    let culpado = null;
    for (const f of fontes) {
      const w = linhas[f.de], pronto = w.ex + (!adiantar ? 3 : daMemoria(passos[f.de].raw) ? 2 : 1);
      if (pronto > ex) { ex = pronto; culpado = f; }
    }
    const espera = ex - id - 1;
    // a três ciclos ou mais, o valor já está no banco de registradores
    const adiantados = adiantar ? fontes.filter(f => ex - linhas[f.de].ex < 3).map(f => ({ ...f, etapa: ex - linhas[f.de].ex === 1 ? 'EX' : 'MEM' })) : [];
    const saltou = i + 1 < passos.length && passos[i + 1].pc !== (p.pc + 4) >>> 0;
    linhas.push({ if: busca, id, ex, espera, culpado, adiantados, saltou });
    esperas += espera; saltos += saltou;
    if (p.reg > 0) escritor[p.reg] = i;
  });
  return { linhas, esperas, descartes: 2 * saltos, ciclos: linhas.length ? linhas.at(-1).ex + 2 : 0 };
}

/** Em que etapa a linha está no ciclo c. `espera`: parada; `fora`: busca jogada fora antes dela. */
export function etapaEm(linhas, i, c) {
  const l = linhas[i], ant = linhas[i - 1];
  if (ant?.saltou && c >= ant.id && c <= ant.ex) return { etapa: 'fora' };
  if (c < l.if || c > l.ex + 2) return null;
  if (c < l.id) return { etapa: 'IF', espera: c > l.if };
  if (c < l.ex) return { etapa: 'ID', espera: c > l.id };
  return { etapa: ETAPAS[2 + c - l.ex] };
}
