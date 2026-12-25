import { compilar } from './compilador.js';
import { ErroOfs } from './ofs.js';
import { bits, campos, explicar, frequencia, hex, NOMES, valor } from './leitura.js';

const $ = id => document.getElementById(id);
const parado = matchMedia('(prefers-reduced-motion: reduce)').matches;
const OFS = [['tabuada', 'Tabuada do 7'], ['sino', 'Frère Jacques, para ouvir'], ['bolhas', 'Pôr uma lista em ordem'], ['fibonacci', 'Fibonacci com recursão']];
const PROGRAMAS = [['alegria', 'Ode à Alegria, para ouvir'], ['contagem', 'Somar de 1 a 10'], ['ordenar', 'Pôr oito números em ordem'], ['fatorial', 'Fatorial com recursão'], ['ola', 'Escrever uma mensagem']];
const LIMITE = 200000;

let origem = null; // em OFS: de cada linha do assembly, a linha da OFS, a rotina e os nomes
let fita = [], indice = new Map(), passos = 0, ultimo = null, regs = Array(32).fill(0), estado = null, tocando = false, relogio = 0;

/* A fita: um canvas, com a instrução que acabou de rodar sob o leitor. */
const tela = $('fita'), c = tela.getContext('2d');
const COR = { op: '#7a1f5c', rd: '#b01820', rs1: '#0a4fa0', rs2: '#12612f', 'número': '#6b4300', 'função': '#31121a', csr: '#6b4300', dados: '#31121a' };
let W = 0, H = 0, pos = 0, alvo = 0, quadro = 0;
function desenhar() {
  c.clearRect(0, 0, W, H);
  const estreito = W < 560, margem = estreito ? 12 : 26, papel = W - margem * 2, passoX = (papel - 26) / 32, x0 = margem + 13, linha = estreito ? 40 : 46, leitor = H * .5, r = Math.min(passoX * .36, 6.5);
  c.fillStyle = '#ffb9a3'; c.fillRect(margem, 0, papel, H);
  c.fillStyle = '#ffd2c2'; for (let i = 0; i < 32; i += 8) if (i % 16) c.fillRect(x0 + i * passoX, 0, passoX * 8, H);
  const de = Math.max(0, Math.floor(pos - leitor / linha) - 1), ate = Math.min(fita.length, Math.ceil(pos + leitor / linha) + 2);
  c.textBaseline = 'alphabetic';
  for (let k = de; k < ate; k++) {
    const f = fita[k], y = leitor + (k - pos) * linha + Math.min(1, Math.max(0, k - pos)) * 28, aqui = k === alvo;
    c.globalAlpha = aqui ? 1 : f.codigo ? .8 : .5;
    for (const [nome, a, b] of f.campos) for (let bit = a; bit >= b; bit--) {
      const x = x0 + (31 - bit + .5) * passoX;
      if (f.raw >>> bit & 1) { c.fillStyle = '#073741'; c.beginPath(); c.arc(x, y, r, 0, 7); c.fill(); c.strokeStyle = COR[nome]; c.lineWidth = 1.5; c.stroke(); }
      else { c.fillStyle = COR[nome]; c.beginPath(); c.arc(x, y, 1.3, 0, 7); c.fill(); }
    }
    c.fillStyle = '#31121a'; c.font = `${aqui ? 700 : 500} ${estreito ? 10 : 12}px Martian`;
    c.fillText(f.texto.replace(/\s+/, ' '), x0 + 2, y - r - 6);
    if (!estreito) { c.textAlign = 'right'; c.fillText(hex(f.pc), x0 + 32 * passoX - 2, y - r - 6); c.textAlign = 'left'; }
  }
  c.globalAlpha = 1;
  // o leitor de latão, com o nome dos campos da instrução
  const alto = linha + 26; c.strokeStyle = '#f0bf4c'; c.lineWidth = 5; c.beginPath(); c.roundRect(margem - 7, leitor - linha / 2 - 7, papel + 14, alto, 8); c.stroke();
  const f = fita[alvo];
  if (f && Math.abs(pos - alvo) < .3) {
    const y = leitor + r + 8; c.fillStyle = '#ffb9a3'; c.fillRect(margem, y - 3, papel, alto - linha / 2 - r - 10);
    c.font = `700 ${estreito ? 9 : 11}px Albert`; c.textAlign = 'center';
    for (const [nome, a, b] of f.campos) {
      const xa = x0 + (31 - a) * passoX + 2, xb = x0 + (32 - b) * passoX - 2; c.fillStyle = COR[nome]; c.fillRect(xa, y, xb - xa, 3);
      const v = bits(f.raw, a, b), t = nome[0] === 'r' ? `${nome} ${NOMES[v]}` : nome; c.fillText(c.measureText(t).width < xb - xa + 4 ? t : nome[0] === 'r' ? NOMES[v] : nome.slice(0, 3), (xa + xb) / 2, y + 15);
    }
    c.textAlign = 'left';
  }
}
function rolar() {
  cancelAnimationFrame(quadro);
  if (parado || Math.abs(alvo - pos) > 60) pos = alvo;
  const anda = () => { pos += (alvo - pos) * .32; if (Math.abs(alvo - pos) < .01) pos = alvo; desenhar(); if (pos !== alvo) quadro = requestAnimationFrame(anda); };
  anda();
}
new ResizeObserver(() => { const k = Math.min(devicePixelRatio, 2); W = tela.clientWidth; H = tela.clientHeight; tela.width = W * k; tela.height = H * k; c.setTransform(k, 0, 0, k, 0, 0); desenhar(); }).observe(tela);

/* O pente. */
$('pente').innerHTML = NOMES.map((n, i) => `<li style="--i:${i};--col:${i >> 4}" class="${i ? '' : 'zero'}"><span>${n}</span><span></span></li>`).join('');
const dentes = [...$('pente').children];
// a linha da OFS em curso; dentro de uma rotina, ra diz quem chamou
function contexto() { const o = pc => origem?.[fita[indice.get(pc)]?.linha - 1], aqui = origem?.[fita[alvo]?.linha - 1]; return aqui?.linha ? aqui : o(regs[1] - 4) ?? aqui; }
function pintarPente(ev) {
  const campo = nome => { if (!ev) return -1; const f = campos(ev.raw).find(q => q[0] === nome); return f ? bits(ev.raw, f[1], f[2]) : -1; };
  const l1 = campo('rs1'), l2 = campo('rs2');
  dentes.forEach((d, i) => {
    const nome = contexto()?.nomes[i]; if (d.dataset.nome !== (nome ?? '')) { d.dataset.nome = nome ?? ''; d.firstChild.textContent = NOMES[i]; if (nome) d.firstChild.append(Object.assign(document.createElement('b'), { textContent: nome })); }
    d.lastChild.textContent = $('base').checked ? hex(regs[i]) : valor(regs[i]);
    d.classList.toggle('leu1', i === l1); d.classList.toggle('leu2', i === l2);
    d.classList.toggle('mudou', ev?.reg === i);
    if (ev?.reg === i) { d.classList.remove('tocou'); void d.offsetWidth; d.classList.add('tocou'); }
  });
}
let audio;
function nota(reg) {
  if (!$('som').checked || reg < 1) return;
  // em OFS só as variáveis cantam, na ordem em que nasceram: s0 é dó, s1 é ré, s2 é mi
  if (origem) { if (reg !== 8 && reg !== 9 && (reg < 18 || reg > 27)) return; if (reg >= 18) reg -= 8; }
  audio ??= new AudioContext(); if (audio.state === 'suspended') audio.resume();
  const t = audio.currentTime, f = frequencia(reg);
  // timbre de lâmina: fundamental e dois parciais agudos que somem antes
  for (const [m, g, d] of [[1, .2, 1.3], [2.76, .06, .5], [5.4, .025, .2]]) {
    const o = audio.createOscillator(), v = audio.createGain(); o.frequency.value = f * m;
    v.gain.setValueAtTime(g, t); v.gain.exponentialRampToValueAtTime(.0001, t + d); o.connect(v).connect(audio.destination); o.start(t); o.stop(t + d);
  }
}

/* A memória acompanha o último acesso; sem acesso, mostra a parte dos dados ou o começo. */
let janela = 0x80000000;
function pintarMemoria(ev, antes) {
  let lido = -1, gravado = -1, n = 0;
  if (ev && !ev.trap) {
    if (ev.bytes) { gravado = ev.endereco; n = ev.bytes; }
    if ((ev.raw & 0x7f) === 3) { lido = (antes[ev.raw >>> 15 & 31] + (ev.raw >> 20)) >>> 0; n = [1, 2, 4, 0, 1, 2][ev.raw >>> 12 & 7]; }
  }
  const end = gravado >= 0 ? gravado : lido;
  if (end >= 0x80000000 && end < 0x81000000 && (end < janela || end >= janela + 64)) janela = Math.min(0x80ffffc0, Math.max(0x80000000, (end & ~7) >>> 0) - (end >= 0x80000020 ? 32 : 0));
  const b = rv32.memoria(janela, 64), sp = regs[2];
  let html = '';
  for (let l = 0; l < 8; l++) {
    const a = janela + l * 8; html += `<tr><th scope="row">${hex(a)}</th>`;
    for (let i = 0; i < 8; i++) { const e = a + i, dentro = q => q >= 0 && e >= q && e < q + n; html += `<td class="${dentro(gravado) ? 'gravado' : dentro(lido) ? 'lido' : sp && e >= sp && e < 0x81000000 ? 'sp' : ''}">${b[l * 8 + i] < 0 ? '' : hex(b[l * 8 + i], 2)}</td>`; }
    html += '</tr>';
  }
  $('memoria').innerHTML = html;
  $('onde').textContent = gravado >= 0 ? (gravado >= 0x80000000 ? 'Acabou de gravar aqui.' : 'Gravou em um aparelho, fora da memória.') : lido >= 0 ? 'Acabou de ler aqui.' : 'Oito bytes por linha.';
}

function marcarLinha(n, erro) {
  const r = $('realce'), alt = parseFloat(getComputedStyle($('fonte')).lineHeight);
  r.classList.toggle('erro', !!erro); r.style.visibility = n ? 'visible' : 'hidden'; if (!n) return;
  const topo = (n - 1) * alt, t = $('fonte');
  if (topo < t.scrollTop || topo > t.scrollTop + t.clientHeight - alt * 3) t.scrollTop = Math.max(0, topo - t.clientHeight / 2);
  r.dataset.topo = topo; r.style.transform = `translateY(${14 + topo - t.scrollTop}px)`;
}
$('fonte').addEventListener('scroll', () => { const r = $('realce'); r.style.transform = `translateY(${14 + (+r.dataset.topo || 0) - $('fonte').scrollTop}px)`; });

/* Mostra o estado depois de um passo (ev), ou só o estado. */
function mostrar(ev, antes) {
  estado = rv32.estado(); regs = estado.regs; ultimo = ev;
  // o leitor fica na instrução que acabou de rodar, a mesma que a frase explica
  alvo = ev ? indice.get(ev.pc) ?? alvo : -1;
  rolar(); pintarPente(ev); pintarMemoria(ev, antes); $('saida').textContent = estado.saida;
  const de = origem?.[fita[alvo]?.linha - 1];
  if (!mexeu) marcarLinha(origem ? contexto()?.linha : fita[alvo]?.linha);
  if (origem) marcarAsm(fita[alvo]?.linha);
  // na frase, s0 vira s0 (soma)
  const contada = ev && explicar(ev, antes).replace(/\bs\d+\b/g, r => { const nome = de?.nomes[NOMES.indexOf(r)]; return nome ? `${nome} (${r})` : r; });
  let frase = ev ? (de?.rotina ? `Rotina de ${de.rotina}. ` : '') + contada : passos ? `Já foram ${passos} passos.` : 'A fita está no começo. Dê um passo ou deixe tocar.';
  if (estado.parado) frase += estado.fim !== undefined ? ` Acabou, com código ${estado.fim}, em ${passos} ${passos === 1 ? 'passo' : 'passos'}.` : ` O processador parou: ${estado.motivo}.`;
  $('frase').textContent = frase;
  if (estado.parado) tocar(false);
  $('voltar').disabled = $('inicio').disabled = !passos; $('passoLinha').disabled = $('passo').disabled = $('fim').disabled = $('tocar').disabled = estado.parado;
}
function umPasso() { const antes = regs, ev = rv32.passo(); if (!ev) return; passos++; mostrar(ev, antes); nota(ev.reg); }
function irAte(n) {
  // chega ao passo anterior e dá o último de verdade, para poder explicá-lo
  passos = n > 0 ? rv32.ir(n - 1) : rv32.ir(0); regs = rv32.estado().regs;
  if (n > 0) { const antes = regs, ev = rv32.passo(); if (ev) { passos++; return mostrar(ev, antes); } }
  mostrar(null);
}
function tocar(sim) {
  tocando = sim; clearTimeout(relogio); $('tocar').textContent = sim ? 'Parar' : 'Tocar';
  // tocando rápido, o leitor de tela não consegue acompanhar cada frase
  $('frase').setAttribute('aria-live', sim ? 'off' : 'polite');
  if (sim) relogio = setTimeout(function bate() { umPasso(); if (tocando) relogio = setTimeout(bate, 1000 / $('ritmo').value); }, 60);
}
$('tocar').onclick = () => tocar(!tocando);
$('passo').onclick = () => { tocar(false); umPasso(); };
// anda até outra linha da OFS começar, sem parar nas rotinas
$('passoLinha').onclick = () => {
  tocar(false); const linhaDe = pc => { const o = origem[fita[indice.get(pc)]?.linha - 1]; return o?.rotina ? 0 : o?.linha ?? 0; }, antes = linhaDe(estado.pc);
  let n = 0; while (n < LIMITE) { const ev = rv32.passo(); if (!ev) break; n++; const e = rv32.estado(); if (e.parado) break; const l = linhaDe(e.pc); if (l && l !== antes) break; }
  irAte(passos + n);
};
$('voltar').onclick = () => { tocar(false); irAte(passos - 1); };
$('inicio').onclick = () => { tocar(false); janela = 0x80000000; irAte(0); };
$('fim').onclick = () => {
  tocar(false); const total = rv32.ir(LIMITE), acabou = rv32.estado().parado;
  irAte(total); if (!acabou) $('frase').textContent = `Depois de ${LIMITE.toLocaleString('pt-BR')} passos o programa ainda não acabou. Talvez seja um laço sem fim.`;
};
$('base').onchange = () => pintarPente(ultimo);

let mexeu = false, emOfs = false;
function marcarAsm(n) {
  const r = $('realce-asm'), t = $('asm'), alt = parseFloat(getComputedStyle(t).lineHeight); r.style.visibility = n ? 'visible' : 'hidden'; if (!n) return;
  const topo = (n - 1) * alt; if (topo < t.scrollTop || topo > t.scrollTop + t.clientHeight - alt * 3) t.scrollTop = Math.max(0, topo - t.clientHeight / 2);
  r.dataset.topo = topo; r.style.transform = `translateY(${14 + topo - t.scrollTop}px)`;
}
$('asm').addEventListener('scroll', () => { const r = $('realce-asm'); r.style.transform = `translateY(${14 + (+r.dataset.topo || 0) - $('asm').scrollTop}px)`; });
function montar() {
  tocar(false); let fonte = $('fonte').value; origem = null;
  if (emOfs) {
    try { const k = compilar(fonte); fonte = k.asm; origem = k.linhas; $('asm').textContent = fonte; $('asm').scrollTop = 0; }
    catch (e) { if (!(e instanceof ErroOfs)) throw e; mexeu = true; $('erro').textContent = `Linha ${e.linha}: ${e.message}`; marcarLinha(e.linha, true); return false; }
  }
  const r = rv32.montar(fonte); mexeu = false;
  if (r.erro) { $('erro').textContent = `${r.linha ? `Linha ${r.linha}: ` : ''}${r.erro}`; mexeu = true; marcarLinha(r.linha, true); return false; }
  $('erro').textContent = ''; fita = r.fita.map(f => ({ ...f, raw: f.raw | 0, campos: f.codigo ? campos(f.raw) : [['dados', 31, 0]] }));
  indice = new Map(fita.map((f, i) => [f.pc, i])); passos = 0; pos = alvo = -1; janela = 0x80000000;
  mostrar(null); return true;
}
$('montar').onclick = montar;
$('fonte').addEventListener('input', () => { if (!mexeu) { mexeu = true; tocar(false); } marcarLinha(0); $('erro').textContent = ''; $('frase').textContent = 'O programa mudou. Perfure a fita de novo para tocar a nova versão.'; for (const b of ['tocar', 'passo', 'passoLinha', 'voltar', 'inicio', 'fim']) $(b).disabled = true; });

async function abrir(nome) {
  emOfs = OFS.some(([id]) => id === nome); document.body.classList.toggle('com-ofs', emOfs); $('gerado').hidden = $('passoLinha').hidden = !emOfs; $('titulo').textContent = emOfs ? 'Em OFS' : 'Assembly';
  const r = await fetch(`programas/${nome}.${emOfs ? 'ofs' : 's'}`); if (!r.ok) throw new Error(`programa ${nome}: HTTP ${r.status}`);
  $('fonte').value = await r.text(); $('fonte').scrollTop = 0; $('qual').value = nome; history.replaceState(null, '', '#' + nome); montar();
}
const opcoes = l => l.map(([id, n]) => `<option value="${id}">${n}</option>`).join('');
$('qual').innerHTML = `<optgroup label="Em OFS">${opcoes(OFS)}</optgroup><optgroup label="Em assembly">${opcoes(PROGRAMAS)}</optgroup>`;
const falhou = () => { $('frase').textContent = 'Não consegui carregar o programa. Confira a internet e escolha de novo.'; };
$('qual').onchange = e => abrir(e.target.value).catch(falhou);

try {
  const go = new Go(), r = await fetch('rv32.wasm');
  if (!r.ok) throw new Error('HTTP ' + r.status);
  const { instance } = await WebAssembly.instantiate(await r.arrayBuffer(), go.importObject);
  go.run(instance);
  await document.fonts.load('700 12px Martian');
  await abrir([...OFS, ...PROGRAMAS].some(([id]) => '#' + id === location.hash) ? location.hash.slice(1) : 'contagem');
} catch (e) {
  console.error(e); $('frase').textContent = 'Não consegui carregar o emulador. Recarregue a página; ela precisa de um navegador com WebAssembly.';
}
