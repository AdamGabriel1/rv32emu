// Lê a instrução como uma pessoa leria. Sem DOM, para poder testar.
export const NOMES = 'zero ra sp gp tp t0 t1 t2 s0 s1 a0 a1 a2 a3 a4 a5 a6 a7 s2 s3 s4 s5 s6 s7 s8 s9 s10 s11 t3 t4 t5 t6'.split(' ');
export const hex = (v, n = 8) => (v >>> 0).toString(16).padStart(n, '0');

/** Os campos de uma palavra, do bit 31 ao 0: [nome, bit alto, bit baixo]. */
export function campos(raw) {
  const op = raw & 0x7f, R = ['rs2', 24, 20], A = ['rs1', 19, 15], D = ['rd', 11, 7], O = ['op', 6, 0], F = ['função', 14, 12];
  if (op === 0x33) return [['função', 31, 25], R, A, F, D, O];
  if (op === 0x23 || op === 0x63) return [['número', 31, 25], R, A, F, ['número', 11, 7], O];
  if (op === 0x37 || op === 0x17 || op === 0x6f) return [['número', 31, 12], D, O];
  if (op === 0x73 && (raw >>> 14 & 1)) return [['csr', 31, 20], ['número', 19, 15], F, D, O];
  if (op === 0x73) return [['csr', 31, 20], A, F, D, O];
  if ([0x13, 0x03, 0x67].includes(op)) return [['número', 31, 20], A, F, D, O];
  return [['dados', 31, 0]];
}
export const bits = (raw, a, b) => (raw >>> b) & (a - b === 31 ? -1 : (1 << (a - b + 1)) - 1);

const n = v => String(v | 0).replace('-', '−');
/** Valor para gente ler: decimal quando pequeno, hexadecimal quando parece endereço. */
export const valor = v => { const s = v | 0; return Math.abs(s) < 100000 ? n(s) : '0x' + hex(v); };

/** Frase do que o passo fez. `antes` são os 32 registradores antes dele. */
export function explicar(ev, antes) {
  const { raw } = ev, op = raw & 0x7f, f3 = raw >>> 12 & 7, rd = raw >>> 7 & 31, a = raw >>> 15 & 31, b = raw >>> 20 & 31;
  const A = antes[a], B = antes[b], imm = raw >> 20, D = NOMES[rd], NA = NOMES[a], NB = NOMES[b], r = valor(ev.valor ?? 0);
  if (ev.trap) return `A instrução falhou: ${ev.trap}.`;
  if (raw === 0x13) return 'Não faz nada. É uma pausa de um passo.';
  const guarda = rd ? `guarda em ${D}` : 'joga o resultado fora';
  if (op === 0x37) return `Põe ${valor(raw & 0xfffff000)} em ${D}. É a parte alta de um número grande.`;
  if (op === 0x17) return `Calcula um endereço perto daqui, ${r}, e ${guarda}.`;
  if (op === 0x6f || op === 0x67) {
    if (op === 0x67 && !rd && a === 1) return `Volta para quem chamou, no endereço guardado em ra.`;
    return rd ? `Salta para outro trecho e anota em ${D} por onde voltar.` : 'Salta para outro trecho.';
  }
  if (op === 0x63) {
    const s = [A | 0, B | 0], [q, ok] = { 0: ['é igual a', A === B], 1: ['é diferente de', A !== B], 4: ['é menor que', s[0] < s[1]], 5: ['é maior ou igual a', s[0] >= s[1]], 6: ['é menor que', A < B], 7: ['é maior ou igual a', A >= B] }[f3];
    return `Pergunta se ${NA} ${q} ${NB}. ${valor(A)} e ${valor(B)}: ${ok ? 'sim, então salta' : 'não, então segue em frente'}.`;
  }
  if (op === 0x03) return `Lê a memória no endereço ${valor((A + imm) >>> 0)} e ${guarda}: ${r}.`;
  if (op === 0x23) {
    const c = ev.gravado & 0xff;
    if (ev.endereco === 0x10000000) return `Envia ${c > 32 && c < 127 ? `a letra ${String.fromCharCode(c)}` : c === 10 ? 'uma quebra de linha' : c === 32 ? 'um espaço' : `o byte ${c}`} para a saída.`;
    if (ev.endereco === 0x10001000) return `Grava ${valor(ev.gravado)} no endereço que encerra o programa, com código ${ev.gravado >>> 1}.`;
    return `Grava ${valor(ev.gravado)}, de ${NB}, na memória, no endereço ${valor(ev.endereco)}.`;
  }
  if (op === 0x13 || op === 0x33) {
    const m = op === 0x13, x = valor(A), y = m ? n(f3 === 1 || f3 === 5 ? b : imm) : valor(B), quem = m ? y : NB;
    if (m && f3 === 0 && !a) return `Põe ${n(imm)} em ${D}.`;
    if (m && f3 === 0 && !imm) return `Copia ${NA} para ${D}: ${x}.`;
    if (m && f3 === 0) return `${imm < 0 ? 'Tira' : 'Soma'} ${n(Math.abs(imm))} ${imm < 0 ? 'de' : 'a'} ${NA} e ${guarda}: ${x} ${imm < 0 ? '−' : '+'} ${n(Math.abs(imm))} = ${r}.`;
    if (f3 === 0) return raw >>> 30 & 1 ? `Tira ${NB} de ${NA} e ${guarda}: ${x} − ${y.startsWith('−') ? `(${y})` : y} = ${r}.` : `Soma ${NA} e ${NB} e ${guarda}: ${x} + ${y.startsWith('−') ? `(${y})` : y} = ${r}.`;
    if (f3 === 1) return `Empurra os bits de ${NA} ${m ? b : B & 31} ${(m ? b : B & 31) === 1 ? 'casa' : 'casas'} para a esquerda e ${guarda}: ${x} vira ${r}.`;
    if (f3 === 5) return `Empurra os bits de ${NA} ${m ? b : B & 31} ${(m ? b : B & 31) === 1 ? 'casa' : 'casas'} para a direita e ${guarda}: ${x} vira ${r}.`;
    if (f3 === 2 || f3 === 3) return `Pergunta se ${NA} é menor que ${quem}. ${ev.valor ? 'Sim' : 'Não'}: ${guarda} ${r}.`;
    return `Combina os bits de ${NA} e ${quem} com ${{ 4: 'OU exclusivo', 6: 'OU', 7: 'E' }[f3]} e ${guarda}: ${r}.`;
  }
  if (op === 0x73) return 'Fala com os registradores de controle do processador.';
  return op === 0x0f ? 'Organiza a ordem dos acessos à memória. Aqui não muda nada.' : 'Isto não é uma instrução conhecida.';
}
/** Som do dente: escala de dó, um degrau por registrador (x8 é o dó central). */
export const frequencia = reg => { const g = reg - 8, o = Math.floor(g / 7); return 261.63 * 2 ** (o + [0, 2, 4, 5, 7, 9, 11][g - o * 7] / 12); };
