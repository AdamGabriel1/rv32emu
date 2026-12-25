/*
 * Um pedaço da linguagem OFS, sem dependências: palavras, árvore e execução passo a passo.
 * Cópia de ofs-por-dentro/js/ofs.js; mude lá e copie para cá.
 * As regras foram medidas no interpretador oficial, e os testes comparam as saídas com ele.
 */
export class ErroOfs extends Error {
  constructor(msg, ini = 0, fim = ini + 1, linha = 1) { super(msg); Object.assign(this, { ini, fim, linha }); }
}

const RESERVADAS = new Set('core vein forge cycle while if else return echo in true false break continue as stone crystal obsidian bool void'.split(' '));
const FORA = new Set('fog monolith fracture abyss shard null attach extern rift match case default basalt bast const strata tremor seismic catch throw quake tectonic bedrock anchor seal quartz namespace grotto impl inlay assay intent layout shatter erode mine'.split(' '));
const TIPOS = new Set(['stone', 'crystal', 'obsidian', 'bool', 'void']);

/** Texto para palavras: [{tipo, texto, ini, fim, linha}]. Tipos: numero, texto, nome, reservada, sinal. */
export function palavras(src) {
  const out = []; let i = 0, linha = 1;
  const re = /\s+|\/\/[^\n]*|\/\*[\s\S]*?\*\/|(\d+\.\d+(?:[eE][+-]?\d+)?|\d+[eE][+-]?\d+|\d+)|("(?:[^"\\\n]|\\.)*")|([A-Za-z_]\w*)|(\+\+|--|[-+*/%<>=!]=|&&|\|\||->|[-+*/%<>=!(){}\[\];:,.])/y;
  while (i < src.length) {
    re.lastIndex = i; const m = re.exec(src);
    if (!m) throw new ErroOfs(src[i] === '"' ? 'Falta fechar as aspas deste texto.' : `Não reconheço o sinal ${src[i]} aqui.`, i, src[i] === '"' ? src.length : i + 1, linha);
    const tipo = m[1] ? 'numero' : m[2] ? 'texto' : m[3] ? (RESERVADAS.has(m[3]) ? 'reservada' : 'nome') : m[4] ? 'sinal' : null;
    if (tipo) out.push({ tipo, texto: m[0], ini: i, fim: i + m[0].length, linha });
    if (FORA.has(m[3])) throw new ErroOfs(`${m[3]} existe na OFS, mas não neste pedaço da linguagem.`, i, i + m[0].length, linha);
    linha += m[0].split('\n').length - 1; i += m[0].length;
  }
  return out;
}

// quanto maior, mais forte o operador segura os vizinhos
const FORCA = { '||': 1, '&&': 2, '==': 3, '!=': 3, '<': 4, '>': 4, '<=': 4, '>=': 4, '+': 5, '-': 5, '*': 6, '/': 6, '%': 6 };

/** Palavras para árvore. Aceita um programa inteiro ou só comandos soltos. */
export function analisar(src) {
  const ps = palavras(src); let p = 0, id = 0;
  const fimDoTexto = { tipo: 'fim', texto: '', ini: src.trimEnd().length, fim: src.trimEnd().length + 1, linha: ps.at(-1)?.linha ?? 1 };
  const ve = (k = 0) => ps[p + k] ?? fimDoTexto, eh = t => ve().texto === t && ve().tipo !== 'texto';
  const erro = (msg, q = ve()) => { throw new ErroOfs(msg, q.ini, q.fim, q.linha); };
  const come = (t, oque) => eh(t) ? ps[p++] : erro(oque ?? `Esperava ${t} ${ve().tipo === 'fim' ? 'antes do fim' : `antes de ${ve().texto}`}.`);
  const nome = oque => ve().tipo === 'nome' ? ps[p++] : erro(`Esperava ${oque}${ve().tipo === 'reservada' ? `; ${ve().texto} é palavra da linguagem` : ''}.`);
  const no = (k, a, b, extra) => ({ id: id++, k, ini: a.ini, fim: b.fim, linha: a.linha, ...extra });
  const ultima = () => ps[p - 1];

  function tipo() {
    const t = ps[p++] ?? fimDoTexto;
    if (!TIPOS.has(t.texto)) erro(`${t.texto || 'Aqui'} não é um tipo que eu conheça. Use stone, crystal, obsidian ou bool.`, t);
    if (eh('[')) erro('Listas como tipo ficam fora deste pedaço da linguagem.');
    return t.texto;
  }
  function primario() {
    const t = ve();
    if (t.tipo === 'numero') { p++; return /[.eE]/.test(t.texto) ? no('real', t, t, { valor: parseFloat(t.texto) }) : no('num', t, t, { valor: BigInt(t.texto) }); }
    if (t.tipo === 'texto') { p++; return no('texto', t, t, { valor: t.texto.slice(1, -1).replace(/\\(.)/g, (_, c) => ({ n: '\n', t: '\t', r: '\r', 0: '\0' })[c] ?? c) }); }
    if (eh('true') || eh('false')) { p++; return no('bool', t, t, { valor: t.texto === 'true' }); }
    if (eh('(')) { p++; const e = expr(); come(')', 'Falta fechar o parêntese.'); return { ...e, ini: t.ini, fim: ultima().fim }; }
    if (eh('[')) { p++; const itens = []; while (!eh(']')) { itens.push(expr()); if (!eh(']')) come(',', 'Separe os itens da lista com vírgula.'); } p++; return no('lista', t, ultima(), { itens }); }
    if (t.tipo === 'nome') {
      p++;
      if (!eh('(')) return no('nome', t, t, { nome: t.texto });
      p++; const args = []; while (!eh(')')) { args.push(expr()); if (!eh(')')) come(',', 'Separe os valores com vírgula, ou feche o parêntese.'); } p++;
      return no('chama', t, ultima(), { nome: t.texto, args });
    }
    return erro(t.tipo === 'fim' ? 'A linha acabou antes da hora: falta um valor.' : `Esperava um valor antes de ${t.texto}.`);
  }
  function posfixo() {
    let e = primario();
    for (;;) {
      if (eh('[')) { p++; const i = expr(); come(']', 'Falta fechar o colchete.'); e = no('indice', e, ultima(), { alvo: e, i }); }
      else if (eh('.')) erro('Campos com ponto ficam fora deste pedaço da linguagem.');
      else return e;
    }
  }
  function unario() {
    const t = ve();
    if (eh('-') || eh('!')) { p++; const a = unario(); return no('un', t, a, { op: t.texto, a }); }
    let e = posfixo();
    while (eh('as')) { p++; const para = tipo(); e = no('como', e, ultima(), { a: e, para }); }
    return e;
  }
  function expr(min = 1) {
    let a = unario();
    while (ve().tipo === 'sinal' && FORCA[ve().texto] >= min) { const op = ps[p++], b = expr(FORCA[op.texto] + 1); a = no('bin', a, b, { op: op.texto, sinal: op.ini, a, b }); }
    return a;
  }
  function simples() {
    const t = ve();
    if (eh('forge')) {
      p++; const n = nome('o nome da variável depois de forge'); let tp = null;
      if (eh(':')) { p++; tp = tipo(); }
      come('=', `Dê um valor para ${n.texto} com =.`); const valor = expr();
      return no('forge', t, valor, { nome: n.texto, tipo: tp, valor });
    }
    const e = expr();
    if (/^([-+*/%]?=|\+\+|--)$/.test(ve().texto) && ve().tipo === 'sinal') {
      if (e.k !== 'nome' && !(e.k === 'indice' && e.alvo.k === 'nome')) erro('Só dá para guardar valor em uma variável ou em um item de lista.');
      const op = ps[p++];
      if (op.texto.length === 2 && op.texto[0] === op.texto[1] && op.texto !== '==') return no('atrib', e, op, { alvo: e, op: op.texto[0], valor: no('num', op, op, { valor: 1n }) });
      const valor = expr(); return no('atrib', e, valor, { alvo: e, op: op.texto.length === 2 ? op.texto[0] : '', valor });
    }
    return no('expr', e, e, { valor: e });
  }
  function bloco() { come('{', 'Abra o bloco com {.'); const c = []; while (!eh('}')) { if (ve().tipo === 'fim') erro('Falta fechar o bloco com }.'); c.push(comando()); while (eh(';')) p++; } p++; return c; }
  function comando() {
    const t = ve();
    if (eh('if')) {
      p++; come('(', 'A condição do if vai entre parênteses.'); const cond = expr(); come(')'); const fecho = ultima(), entao = bloco(); let senao = null;
      if (eh('else')) { p++; senao = eh('if') ? [comando()] : bloco(); }
      return no('se', t, fecho, { cond, entao, senao });
    }
    if (eh('while')) { p++; come('(', 'A condição do while vai entre parênteses.'); const cond = expr(); come(')'); const fecho = ultima(); return no('laco', t, fecho, { cond, corpo: bloco() }); }
    if (eh('cycle')) {
      p++; come('(', 'O cycle pede parênteses.');
      if (ve().tipo === 'nome' && ve(1).texto === 'in') { const n = ps[p]; p += 2; const lista = expr(); come(')'); const fecho = ultima(); return no('para', t, fecho, { nome: n.texto, lista, corpo: bloco() }); }
      const comeco = eh(';') ? null : simples(); come(';', 'Separe as três partes do cycle com ponto e vírgula.');
      const cond = expr(); come(';', 'Separe as três partes do cycle com ponto e vírgula.'); const passo = eh(')') ? null : simples(); come(')'); const fecho = ultima();
      return no('laco', t, fecho, { comeco, cond, passo, corpo: bloco() });
    }
    if (eh('{')) { const corpo = bloco(); return no('bloco', t, t, { corpo }); }
    if (eh('else')) erro('Este else está sem o if dele.');
    let c;
    if (eh('return')) { p++; const valor = eh(';') || eh('}') ? null : expr(); c = no('devolve', t, valor ?? t, { valor }); }
    else if (eh('break') || eh('continue')) { p++; c = no(t.texto, t, t, {}); }
    else if (eh('echo')) { p++; come('(', 'O echo pede parênteses.'); const args = []; while (!eh(')')) { args.push(expr()); if (!eh(')')) come(',', 'Falta fechar o parêntese do echo.'); } p++; c = no('eco', t, ultima(), { args }); }
    else c = simples();
    if (eh(';')) p++;
    else if (!eh('}') && ve().tipo !== 'fim' && ve().linha === ultima().linha) erro(`Falta ; antes de ${ve().texto}.`);
    return c;
  }

  const funcoes = new Map(), soltos = []; let principal = null;
  while (p < ps.length) {
    if (eh('vein')) {
      const t = ps[p++], n = nome('o nome da função depois de vein'), params = []; come('(');
      while (!eh(')')) { const a = nome('o nome do parâmetro'); let tp = null; if (eh(':')) { p++; tp = tipo(); } params.push({ nome: a.texto, tipo: tp }); if (!eh(')')) come(','); } p++;
      let volta = null; if (eh('->')) { p++; volta = tipo(); }
      const fecho = ultima(); if (funcoes.has(n.texto)) erro(`A função ${n.texto} já existe.`, n);
      funcoes.set(n.texto, no('vein', t, fecho, { nome: n.texto, params, volta, corpo: bloco() }));
    } else if (eh('core')) { const t = ps[p++]; if (nome('main depois de core').texto !== 'main') erro('O começo do programa se chama main.'); come('('); come(')'); if (principal) erro('Só pode haver um core main.', t); principal = bloco(); }
    else if (eh(';')) p++;
    else soltos.push(comando());
  }
  if (principal && soltos.length) erro('Com core main, os comandos ficam dentro dele.', soltos[0]);
  const programa = { palavras: ps, funcoes, corpo: principal ?? soltos };
  conferir(programa); return programa;
}

/** Nomes e funções precisam existir antes de rodar, como no interpretador oficial. */
function conferir({ funcoes, corpo }) {
  const erro = (msg, n) => { throw new ErroOfs(msg, n.ini, n.fim, n.linha); };
  const ex = (n, esc) => {
    if (!n) return;
    if (n.k === 'nome' && !esc.has(n.nome)) erro(`${n.nome} não existe aqui. Crie com forge ${n.nome} = … antes de usar.`, n);
    if (n.k === 'chama') { const f = funcoes.get(n.nome); if (!f) erro(`A função ${n.nome} não existe.`, n); if (f.params.length !== n.args.length) erro(`${n.nome} espera ${f.params.length} ${f.params.length === 1 ? 'valor' : 'valores'} e recebeu ${n.args.length}.`, n); }
    for (const f of filhos(n)) ex(f, esc);
  };
  const bl = (cs, fora, laco, vein) => { const esc = new Set(fora); for (const c of cs) cmd(c, esc, laco, vein); };
  const cmd = (c, esc, laco, vein) => {
    if (c.k === 'forge') { ex(c.valor, esc); esc.add(c.nome); }
    else if (c.k === 'atrib') { ex(c.alvo, esc); ex(c.valor, esc); }
    else if (c.k === 'se') { ex(c.cond, esc); bl(c.entao, esc, laco, vein); if (c.senao) bl(c.senao, esc, laco, vein); }
    else if (c.k === 'laco') { const e = new Set(esc); if (c.comeco) cmd(c.comeco, e, laco, vein); ex(c.cond, e); if (c.passo) cmd(c.passo, e, laco, vein); bl(c.corpo, e, true, vein); }
    else if (c.k === 'para') { ex(c.lista, esc); bl(c.corpo, new Set([...esc, c.nome]), true, vein); }
    else if (c.k === 'bloco') bl(c.corpo, esc, laco, vein);
    else if (c.k === 'eco') c.args.forEach(a => ex(a, esc));
    else if (c.k === 'break' || c.k === 'continue') { if (!laco) erro(`${c.k} só funciona dentro de cycle ou while.`, c); }
    else { if (c.k === 'devolve' && !vein) erro('return só funciona dentro de uma vein, neste pedaço da linguagem.', c); ex(c.valor, esc); }
  };
  for (const f of funcoes.values()) bl(f.corpo, new Set(f.params.map(a => a.nome)), false, true);
  bl(corpo, new Set(), false, false);
}

/** Os filhos de um valor, na ordem em que são calculados. */
export const filhos = n => ({ un: () => [n.a], bin: () => [n.a, n.b], chama: () => n.args, lista: () => n.itens, indice: () => [n.alvo, n.i], como: () => [n.a] })[n.k]?.() ?? [];

/* Valores: BigInt é stone, {real} é crystal, string é obsidian, boolean e Array. */
const real = v => ({ real: v });
const ehReal = v => typeof v === 'object' && v !== null && 'real' in v;
const numero = v => ehReal(v) ? v.real : Number(v);
export function escrever(v) {
  if (v === undefined) return 'nada';
  if (Array.isArray(v)) return '[array]';
  if (!ehReal(v)) return String(v);
  if (!Number.isFinite(v.real)) return v.real > 0 ? 'inf' : v.real < 0 ? '-inf' : 'nan';
  // quinze algarismos, como o %.15g do interpretador oficial
  let s = v.real.toPrecision(15); if (!s.includes('e')) { if (s.includes('.')) s = s.replace(/\.?0+$/, ''); if (!s.includes('.')) s += '.0'; } else s = s.replace(/\.?0+e/, 'e').replace(/e([+-])(\d)$/, 'e$10$2');
  return s;
}
/** Como o valor aparece para quem estuda: texto com aspas, lista aberta. */
export const mostrar = v => typeof v === 'string' ? JSON.stringify(v) : Array.isArray(v) ? `[${v.map(mostrar).join(', ')}]` : escrever(v);

const PASSOS = 4000;
class Volta { constructor(v) { this.v = v; } }

/**
 * Roda e anota cada passo. Cada quadro tem: comando (nó), valores (Map id → valor já calculado),
 * foco (id do nó que mudou), solto (ids que caíram sem ser calculados), variaveis, saida, pilha e frase.
 */
export function executar(programa) {
  const quadros = []; let saida = '', pilha = [], quadro, erro = null;
  const falha = (msg, n) => { throw new ErroOfs(msg, n.ini, n.fim, n.linha); };
  const anota = (frase, foco = null, tipo = 'calcula') => {
    if (quadros.length >= PASSOS) falha(`Parei depois de ${PASSOS} passos. Talvez seja um laço sem fim.`, quadro.comando);
    quadros.push({ tipo, frase, foco, comando: quadro.comando, valores: new Map(quadro.valores), solto: new Set(quadro.solto), variaveis: quadro.esc ? visiveis(quadro.esc) : [], saida, pilha: [...pilha] });
  };
  const visiveis = esc => { const m = new Map(); for (let e = esc; e; e = e.fora) for (const [k, v] of e.v) if (!m.has(k)) m.set(k, Array.isArray(v.v) ? [...v.v] : v.v); return [...m].reverse(); };
  const acha = (esc, n) => { for (let e = esc; e; e = e.fora) if (e.v.has(n)) return e.v.get(n); };
  const novo = fora => ({ v: new Map(), fora });
  const ajusta = (v, t) => t === 'crystal' && typeof v === 'bigint' ? real(Number(v)) : t === 'stone' && ehReal(v) ? BigInt(Math.trunc(v.real)) : v;
  const conhecido = v => typeof v === 'bigint' ? 'stone' : ehReal(v) ? 'crystal' : null;

  function conta(op, a, b, n) {
    if (op === '+' && (typeof a === 'string' || typeof b === 'string')) return escrever(a) + escrever(b);
    if (op === '==' || op === '!=') { const ig = ehReal(a) || ehReal(b) ? numero(a) === numero(b) : a === b; return op === '==' ? ig : !ig; }
    if (typeof a === 'string' && typeof b === 'string' && FORCA[op] === 4) falha('Comparar a ordem de textos fica fora deste pedaço da linguagem.', n);
    for (const v of [a, b]) if (typeof v !== 'bigint' && !ehReal(v)) falha(`${mostrar(v)} não é número, então não dá para usar ${op}.`, n);
    if ((op === '/' || op === '%') && numero(b) === 0) falha('Divisão por zero.', n);
    if (ehReal(a) || ehReal(b)) { const x = numero(a), y = numero(b); return { '+': () => real(x + y), '-': () => real(x - y), '*': () => real(x * y), '/': () => real(x / y), '%': () => real(x % y), '<': () => x < y, '>': () => x > y, '<=': () => x <= y, '>=': () => x >= y }[op](); }
    const r = { '+': () => a + b, '-': () => a - b, '*': () => a * b, '/': () => a / b, '%': () => a % b, '<': () => a < b, '>': () => a > b, '<=': () => a <= b, '>=': () => a >= b }[op]();
    return typeof r === 'bigint' ? BigInt.asIntN(64, r) : r;
  }
  function item(v, i, n) { if (!Array.isArray(v)) falha('Só listas têm itens entre colchetes.', n); if (typeof i !== 'bigint') falha('A posição na lista precisa ser um stone.', n); if (i < 0n || i >= v.length) falha(`A lista tem ${v.length} itens e você pediu a posição ${i}. A contagem começa em 0.`, n); return Number(i); }
  const solta = n => { quadro.solto.add(n.id); filhos(n).forEach(solta); };
  function calc(n, esc) {
    const pronto = (v, frase) => { quadro.valores.set(n.id, v); if (frase) anota(frase, n.id); return v; };
    switch (n.k) {
      case 'num': case 'texto': case 'bool': return pronto(n.valor);
      case 'real': return pronto(real(n.valor));
      case 'nome': { const v = acha(esc, n.nome).v; return pronto(v, `${n.nome} guarda ${mostrar(v)}.`); }
      case 'un': { const a = calc(n.a, esc); if (n.op === '!') { if (typeof a !== 'boolean') falha(`! inverte verdadeiro e falso, e ${mostrar(a)} não é nenhum dos dois.`, n); return pronto(!a, `O contrário de ${a} é ${!a}.`); } if (typeof a !== 'bigint' && !ehReal(a)) falha(`${mostrar(a)} não é número.`, n); const v = ehReal(a) ? real(-a.real) : -a; return pronto(v, `Troca o sinal: ${mostrar(v)}.`); }
      case 'bin': {
        const a = calc(n.a, esc);
        if (n.op === '&&' || n.op === '||') {
          if (typeof a !== 'boolean') falha(`${n.op} junta condições, e ${mostrar(a)} não é true nem false.`, n);
          if (a === (n.op === '||')) { solta(n.b); return pronto(a, `O lado esquerdo já é ${a}, então ${n.op} nem olha o direito.`); }
          const b = calc(n.b, esc); if (typeof b !== 'boolean') falha(`${n.op} junta condições, e ${mostrar(b)} não é true nem false.`, n); return pronto(b, `${a} ${n.op} ${b} dá ${b}.`);
        }
        const b = calc(n.b, esc), v = conta(n.op, a, b, n);
        return pronto(v, FORCA[n.op] === 3 || FORCA[n.op] === 4 ? `${mostrar(a)} ${n.op} ${mostrar(b)}? ${v ? 'Sim' : 'Não'}: ${v}.` : typeof v === 'string' ? `Cola os textos: ${mostrar(v)}.` : `${mostrar(a)} ${n.op} ${mostrar(b)} dá ${mostrar(v)}.${n.op === '/' && typeof v === 'bigint' && a % b ? ' O resto se perde, porque os dois são stone.' : ''}`);
      }
      case 'como': { const a = calc(n.a, esc); if (n.para === 'obsidian') return pronto(escrever(a), `Vira texto: ${JSON.stringify(escrever(a))}.`); if (conhecido(a) === null || !['stone', 'crystal'].includes(n.para)) falha(`Não sei converter ${mostrar(a)} para ${n.para}.`, n); const v = ajusta(a, n.para); return pronto(v, `Como ${n.para}: ${mostrar(v)}.`); }
      case 'lista': { const v = n.itens.map(i => calc(i, esc)); return pronto(v, `Junta tudo numa lista de ${v.length}.`); }
      case 'indice': { const a = calc(n.alvo, esc), i = calc(n.i, esc), v = a?.[item(a, i, n)]; return pronto(v, `Na posição ${i} está ${mostrar(v)}.`); }
      case 'chama': {
        const f = programa.funcoes.get(n.nome), args = n.args.map(a => calc(a, esc));
        if (pilha.length >= 200) falha('Chamadas demais uma dentro da outra. Falta uma condição de parada?', n);
        const deFora = quadro; pilha = [...pilha, `${n.nome}(${args.map(mostrar).join(', ')})`];
        const e = novo(null); f.params.forEach((q, i) => { const v = ajusta(args[i], q.tipo); e.v.set(q.nome, { v, t: q.tipo ?? conhecido(v) }); });
        quadro = { comando: f, valores: new Map(), solto: new Set(), esc: e }; anota(`Entra em ${n.nome}${args.length ? ` com ${f.params.map((q, i) => `${q.nome} = ${mostrar(args[i])}`).join(' e ')}` : ''}.`, null, 'entra');
        let v; try { bloco(f.corpo, e); } catch (x) { if (!(x instanceof Volta)) throw x; v = ajusta(x.v, f.volta); }
        pilha = pilha.slice(0, -1); quadro = deFora; return pronto(v, `${n.nome} ${v === undefined ? 'terminou' : `devolveu ${mostrar(v)}`}.`);
      }
    }
  }
  const comeca = (c, esc, frase) => { quadro = { comando: c, valores: new Map(), solto: new Set(), esc }; if (frase !== null) anota(frase ?? 'Pendura a próxima linha.', null, 'pendura'); };
  const condicao = (c, esc) => { const v = calc(c.cond, esc); if (typeof v !== 'boolean') falha(`A condição precisa dar true ou false, e deu ${mostrar(v)}.`, c.cond); return v; };
  function bloco(cs, fora) { const esc = novo(fora); for (const c of cs) { const s = cmd(c, esc); if (s) return s; } }
  function cmd(c, esc) {
    if (c.k === 'bloco') return bloco(c.corpo, esc);
    if (c.k === 'laco') {
      const e = novo(esc); if (c.comeco) cmd(c.comeco, e);
      for (;;) {
        comeca(c, e, 'O laço pergunta se continua.'); const v = condicao(c, e); anota(v ? 'Continua: entra no bloco.' : 'Parou: sai do laço.', c.id, 'decide'); if (!v) return;
        const s = bloco(c.corpo, e); if (s === 'break') return; if (c.passo) cmd(c.passo, e);
      }
    }
    if (c.k === 'para') {
      comeca(c, esc); const v = calc(c.lista, esc); if (!Array.isArray(v)) falha('cycle com in percorre uma lista.', c.lista);
      for (const x of v) { const e = novo(esc); e.v.set(c.nome, { v: x, t: conhecido(x) }); quadro = { comando: c, valores: new Map([[c.lista.id, v]]), solto: new Set(), esc: e }; anota(`Agora ${c.nome} é ${mostrar(x)}.`, c.id, 'decide'); if (bloco(c.corpo, e) === 'break') return; }
      return;
    }
    if (c.k === 'break' || c.k === 'continue') { comeca(c, esc, c.k === 'break' ? 'break: sai do laço agora.' : 'continue: pula para a próxima volta.'); return c.k; }
    comeca(c, esc);
    if (c.k === 'se') { const v = condicao(c, esc); anota(v ? 'Verdade: segue pelo primeiro bloco.' : c.senao ? 'Falso: segue pelo else.' : 'Falso: pula o bloco.', c.id, 'decide'); return v ? bloco(c.entao, esc) : c.senao ? bloco(c.senao, esc) : undefined; }
    if (c.k === 'eco') { const t = c.args.map(a => escrever(calc(a, esc))).join(''); saida += t + '\n'; anota(`Escreve ${t || 'uma linha vazia'} na saída.`, c.id, 'eco'); }
    else if (c.k === 'forge') { const v = ajusta(calc(c.valor, esc), c.tipo); esc.v.set(c.nome, { v, t: c.tipo ?? conhecido(v) }); anota(`Guarda ${mostrar(v)} em ${c.nome}.`, c.id, 'guarda'); }
    else if (c.k === 'devolve') { const v = c.valor ? calc(c.valor, esc) : undefined; anota(v === undefined ? 'Volta para quem chamou.' : `Leva ${mostrar(v)} de volta para quem chamou.`, c.id, 'volta'); throw new Volta(v); }
    else if (c.k === 'atrib') {
      const nomeAlvo = c.alvo.k === 'nome' ? c.alvo.nome : c.alvo.alvo.nome, caixa = acha(esc, nomeAlvo); let lista, i;
      if (c.alvo.k === 'indice') { lista = caixa.v; i = item(lista, calc(c.alvo.i, esc), c.alvo); }
      const antes = lista ? lista[i] : caixa.v; let v = calc(c.valor, esc); if (c.op) v = conta(c.op, antes, v, c);
      if (lista) lista[i] = v; else caixa.v = v = ajusta(v, caixa.t);
      const onde = lista ? `${nomeAlvo}[${i}]` : nomeAlvo; anota(c.op ? `${onde} era ${mostrar(antes)} e agora é ${mostrar(v)}.` : `${onde} agora guarda ${mostrar(v)}.`, c.id, 'guarda');
    } else calc(c.valor, esc);
  }
  try { bloco(programa.corpo, null); } catch (e) { if (!(e instanceof ErroOfs)) throw e; erro = e; }
  return { quadros, saida, erro };
}
