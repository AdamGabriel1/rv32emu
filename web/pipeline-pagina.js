import { NOMES } from './leitura.js';
import { ETAPAS, etapaEm, simular } from './pipeline.js';

const $ = id => document.getElementById(id);
const PROGRAMAS = [['conflitos', 'Todos os conflitos'], ['contagem', 'Somar de 1 a 10'], ['ordenar', 'Pôr oito números em ordem'], ['fatorial', 'Fatorial com recursão'], ['ola', 'Escrever uma mensagem']];
const LIMITE = 20000, COLUNAS = 16;
let passos = [], sim = null, ciclo = 1;

const texto = i => passos[i].texto.replace(/\s+/, ' ');
const lista = l => new Intl.ListFormat('pt-BR').format(l);
/** Só as instruções perto do ciclo c: as linhas entram em ordem, então basta procurar a primeira viva. */
function vivas(de, ate) {
  const l = sim.linhas; let a = 0, b = l.length;
  while (a < b) { const m = a + b >> 1; if (l[m].ex + 2 < de) a = m + 1; else b = m; }
  let fim = a; while (fim < l.length && (l[fim].if <= ate || l[fim - 1]?.saltou && l[fim - 1].id <= ate)) fim++;
  return [a, fim];
}
/** O que há de especial no ciclo, em frases. */
function eventos(c) {
  const [a, fim] = vivas(c, c), r = [];
  for (let i = a; i < fim; i++) {
    const l = sim.linhas[i];
    if (l.espera && c > l.id && c < l.ex) r.push(`${texto(i)} precisa de ${NOMES[l.culpado.reg]}, que ${texto(l.culpado.de)} ainda não tinha entregado. Fica parada em ID, e quem vem atrás também.`);
    if (c === l.ex && l.adiantados.length) r.push(`${texto(i)} recebe ${lista(l.adiantados.map(f => `${NOMES[f.reg]} direto da saída de ${f.etapa}`))}, sem esperar o registrador ser gravado.`);
    if (c === l.ex && l.saltou) r.push(`${texto(i)} salta. As duas instruções buscadas depois dela vão fora.`);
  }
  return r;
}
function mostrar() {
  const { linhas, ciclos } = sim;
  ciclo = Math.min(Math.max(ciclo, 1), ciclos);
  const de = Math.max(1, Math.min(ciclo - 8, ciclos - COLUNAS + 1)), colunas = Array.from({ length: Math.min(COLUNAS, ciclos) }, (_, k) => de + k), [a, fim] = vivas(de, colunas.at(-1));
  const nota = eventos(ciclo);
  $('frase').textContent = `Ciclo ${ciclo} de ${ciclos}. ${nota.length ? nota.join(' ') : 'Nenhum conflito: cada instrução avança uma etapa.'}`;
  const agora = Object.fromEntries(ETAPAS.map(e => [e, null]));
  for (let i = a; i < fim; i++) {
    const e = etapaEm(linhas, i, ciclo); if (!e) continue;
    if (e.etapa !== 'fora') agora[e.etapa] = { texto: texto(i), nota: e.espera ? 'parada' : '' };
    else { agora.IF = { texto: '', nota: 'busca que será jogada fora' }; if (ciclo === linhas[i - 1].ex && ciclo > linhas[i - 1].id) agora.ID = { ...agora.IF }; }
  }
  $('etapas').replaceChildren(...ETAPAS.map(e => {
    const li = document.createElement('li'), q = agora[e]; li.className = e;
    li.append(Object.assign(document.createElement('b'), { textContent: e }), Object.assign(document.createElement('code'), { textContent: q ? q.texto : 'vazia' }));
    if (q?.nota) li.append(Object.assign(document.createElement('small'), { textContent: q.nota }));
    return li;
  }));
  const el = (tag, props, ...filhos) => { const x = Object.assign(document.createElement(tag), props); x.append(...filhos); return x; };
  const aqui = c => c === ciclo ? ' aqui' : '';
  const topo = el('thead', {}, el('tr', {}, el('th', { scope: 'col', textContent: 'Ciclo' }), ...colunas.map(c => el('th', { scope: 'col', className: aqui(c), textContent: c }))));
  const corpo = el('tbody', {});
  for (let i = a; i < fim; i++) corpo.append(el('tr', {}, el('th', { scope: 'row', textContent: texto(i) }), ...colunas.map(c => {
    const e = etapaEm(linhas, i, c);
    const td = el('td', { className: (e ? e.etapa + (e.espera ? ' espera' : '') : 'vazia') + aqui(c), textContent: !e ? '' : e.etapa === 'fora' ? '×' : e.etapa });
    if (e?.espera) td.setAttribute('aria-label', `${e.etapa}, parada`); if (e?.etapa === 'fora') td.setAttribute('aria-label', 'busca jogada fora');
    return td;
  })));
  $('diagrama').replaceChildren(topo, corpo);
  // no celular o diagrama rola: deixa o ciclo atual à vista, depois da coluna fixa
  const q = $('diagrama').parentElement, col = topo.querySelector('.aqui'), fixa = topo.querySelector('th').offsetWidth;
  q.scrollLeft = col.offsetLeft - fixa - (q.clientWidth - fixa - col.offsetWidth) / 2;
  $('ciclo').max = ciclos; $('ciclo').value = ciclo;
  $('voltar').disabled = ciclo === 1; $('passo').disabled = ciclo === ciclos; $('conflito').disabled = !proximo();
}
function proximo() { for (let c = ciclo + 1; c <= sim.ciclos; c++) if (eventos(c).length) return c; return 0; }
function calcular() {
  const modos = [simular(passos, true), simular(passos, false)], uso = $('adiantar').checked ? 0 : 1; sim = modos[uso];
  const n = v => v.toLocaleString('pt-BR', { maximumFractionDigits: 2 });
  const linha = (nome, f) => `<tr><th scope="row">${nome}</th>${modos.map((m, i) => `<td class="${i === uso ? 'em-uso' : ''}">${n(f(m))}</td>`).join('')}</tr>`;
  $('conta').innerHTML = `<tr><th></th><th scope="col">Com adiantamento</th><th scope="col">Sem</th></tr>` + linha('Instruções', () => passos.length) + linha('Ciclos parados', m => m.esperas) + linha('Buscas jogadas fora', m => m.descartes) + linha('Total de ciclos', m => m.ciclos) + linha('Ciclos por instrução', m => m.ciclos / passos.length);
  $('ciclo').disabled = false; mostrar();
}
function rodar() {
  const r = rv32.montar($('fonte').value);
  if (r.erro) { $('erro').textContent = `${r.linha ? `Linha ${r.linha}: ` : ''}${r.erro}`; return; }
  $('erro').textContent = '';
  const textos = new Map(r.fita.map(f => [f.pc, f.texto])); passos = [];
  for (let ev; passos.length < LIMITE && (ev = rv32.passo());) passos.push({ pc: ev.pc, raw: ev.raw | 0, reg: ev.reg, texto: textos.get(ev.pc) ?? 'desconhecida' });
  const e = rv32.estado();
  $('limite').textContent = !e.parado ? `Só as primeiras ${LIMITE.toLocaleString('pt-BR')} instruções entram na conta.` : e.fim === undefined ? `O programa parou antes do fim: ${e.motivo}.` : '';
  ciclo = 1; calcular();
}
async function abrir(nome) {
  const r = await fetch(`programas/${nome}.s`); if (!r.ok) throw new Error(`programa ${nome}: HTTP ${r.status}`);
  $('fonte').value = await r.text(); $('fonte').scrollTop = 0; rodar();
}
$('passo').onclick = () => { ciclo++; mostrar(); };
$('voltar').onclick = () => { ciclo--; mostrar(); };
$('conflito').onclick = () => { ciclo = proximo() || ciclo; mostrar(); };
$('ciclo').oninput = e => { ciclo = +e.target.value; mostrar(); };
$('adiantar').onchange = calcular;
$('montar').onclick = rodar;
$('qual').innerHTML = PROGRAMAS.map(([id, n]) => `<option value="${id}">${n}</option>`).join('');
$('qual').onchange = e => abrir(e.target.value).catch(() => { $('erro').textContent = 'Não consegui carregar o programa. Confira a internet e escolha de novo.'; });

try {
  const go = new Go(), r = await fetch('rv32.wasm');
  if (!r.ok) throw new Error('HTTP ' + r.status);
  const { instance } = await WebAssembly.instantiate(await r.arrayBuffer(), go.importObject);
  go.run(instance);
  await abrir('conflitos');
} catch (e) {
  console.error(e); $('frase').textContent = 'Não consegui carregar o emulador. Recarregue a página; ela precisa de um navegador com WebAssembly.';
}
