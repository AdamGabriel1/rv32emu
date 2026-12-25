// Compila um pedaço da OFS para assembly RV32I, para tocar na caixinha.
// Cada variável mora em um registrador s0 a s11; as contas usam t0 a t6.
import { analisar, ErroOfs } from './ofs.js';

const CASAS = 12, CONTAS = 7;
const sReg = i => 's' + i, xDe = i => i < 2 ? 8 + i : 16 + i;

// Rotinas que o processador não tem. Só mexem nos registradores a0 a a5.
const ROTINAS = {
  __vezes: ['multiplicar', [], `
__vezes:                        # a0 = a0 x a1, somando e dobrando
        mv   a2, a0
        li   a0, 0
__v1:   beqz a1, __v3
        andi a3, a1, 1
        beqz a3, __v2
        add  a0, a0, a2
__v2:   slli a2, a2, 1
        srli a1, a1, 1
        j    __v1
__v3:   ret`],
  __divide: ['dividir', ['__zero'], `
__divide:                       # a0 = quociente, a1 = resto
        beqz a1, __zero
        li   a5, 0
        bgez a0, __d1
        neg  a0, a0
        li   a5, 3
__d1:   bgez a1, __d2
        neg  a1, a1
        xori a5, a5, 1
__d2:   mv   a2, a1
        li   a3, 1
        li   a4, 0
__d3:   bgeu a2, a0, __d4       # dobra o divisor até alcançar
        bltz a2, __d4
        slli a2, a2, 1
        slli a3, a3, 1
        j    __d3
__d4:   bltu a0, a2, __d5       # tira os pedaços que cabem
        sub  a0, a0, a2
        add  a4, a4, a3
__d5:   srli a2, a2, 1
        srli a3, a3, 1
        bnez a3, __d4
        andi a2, a5, 2
        beqz a2, __d6
        neg  a0, a0
__d6:   mv   a1, a0
        mv   a0, a4
        andi a5, a5, 1
        beqz a5, __d7
        neg  a0, a0
__d7:   ret`],
  __texto: ['escrever texto', [], `
__texto:                        # escreve o texto que começa em a0
        li   a2, 0x10000000
__t1:   lbu  a1, 0(a0)
        beqz a1, __t2
        sb   a1, 0(a2)
        addi a0, a0, 1
        j    __t1
__t2:   ret`],
  __numero: ['escrever número', [], `
__numero:                       # escreve a0 em decimal
        li   a2, 0x10000000
        bgez a0, __n1
        li   a1, '-'
        sb   a1, 0(a2)
        neg  a0, a0
__n1:   la   a3, __dezenas
        li   a5, 0              # já saiu algum algarismo?
__n2:   lw   a4, 0(a3)
        li   a1, '0'
__n3:   bltu a0, a4, __n4
        sub  a0, a0, a4
        addi a1, a1, 1
        li   a5, 1
        j    __n3
__n4:   addi a3, a3, 4
        bnez a5, __n5
        lw   a4, 0(a3)
        bnez a4, __n2           # pula os zeros da esquerda
__n5:   sb   a1, 0(a2)
        li   a5, 1
        lw   a4, 0(a3)
        bnez a4, __n2
        ret`],
  __zero: ['avisar o erro', ['__texto'], `
__zero: la   a0, __msgzero
        j    __para`],
  __fora: ['avisar o erro', ['__texto', '__zero'], `
__fora: la   a0, __msgfora
        j    __para`],
};
const PARA = `
__para: call __texto            # avisa e encerra com código 1
        li   a0, 3
        li   a1, 0x10001000
        sw   a0, 0(a1)`;

/** Devolve {asm, linhas}: linhas[i] conta, da linha i+1 do assembly, a linha da OFS, a rotina e quem mora em cada registrador. */
export function compilar(fonte) {
  const programa = analisar(fonte), saida = [], textos = new Map(), usadas = new Set();
  let linha = 0, rotina = '', esc = null, livre = 0, maior = 0, listas = 0, f = null, rotulos = 0;
  const erro = (msg, n) => { throw new ErroOfs(msg, n.ini, n.fim, n.linha); };
  const moradores = () => { const m = {}; for (let e = esc; e; e = e.fora) for (const [nome, v] of e.v) m[xDe(v.casa)] ??= nome; return m; };
  const poe = (l, buf = f?.buf ?? saida) => buf.push({ l, linha, rotina, nomes: moradores() });
  const op = (o, ...a) => poe(`        ${o.padEnd(4)} ${a.join(', ')}`.trimEnd()), rot = r => poe(`${r}:`), novo = n => `${n}${++rotulos}`;
  const usa = r => { if (!usadas.has(r)) { usadas.add(r); ROTINAS[r][1].forEach(usa); } return r; };
  const texto = s => { if (!textos.has(s)) textos.set(s, `texto${textos.size + 1}`); usa('__texto'); return textos.get(s); };
  const t = (d, n) => d < CONTAS ? 't' + d : erro('Esta conta é funda demais para os 7 registradores de conta. Guarde uma parte em uma variável.', n);
  const acha = n => { for (let e = esc; e; e = e.fora) if (e.v.has(n)) return e.v.get(n); };
  const mora = (nome, n, extra) => { if (livre >= CASAS) erro(`São variáveis demais ao mesmo tempo: só há ${CASAS} registradores para elas.`, n); const v = { casa: livre++, ...extra }; maior = Math.max(maior, livre); esc.v.set(nome, v); return v; };
  const dentro = fn => { const antes = [esc, livre]; esc = { v: new Map(), fora: esc }; fn(); [esc, livre] = antes; };
  const TIPO = { stone: 'stone', bool: 'bool', obsidian: 'texto', void: 'nada' };
  const tipoDe = (x, n) => x === 'crystal' ? erro('crystal fica de fora: este processador só faz conta com inteiros.', n) : TIPO[x];

  /** Tipo de um valor, sem gerar nada. */
  function tipo(n) {
    switch (n.k) {
      case 'num': return 'stone'; case 'bool': return 'bool'; case 'texto': return 'texto'; case 'lista': return 'lista';
      case 'real': return erro('Número com vírgula fica de fora: este processador só faz conta com inteiros.', n);
      case 'nome': return acha(n.nome).tipo;
      case 'indice': return 'stone';
      case 'un': return n.op === '!' ? 'bool' : 'stone';
      case 'como': return tipoDe(n.para, n);
      case 'chama': { const v = programa.funcoes.get(n.nome); return v.volta ? tipoDe(v.volta, n) : 'nada'; }
      case 'bin': return /^(==|!=|<|>|<=|>=|&&|\|\|)$/.test(n.op) ? 'bool' : n.op === '+' && (tipo(n.a) === 'texto' || tipo(n.b) === 'texto') ? 'texto' : 'stone';
    }
  }
  const quer = (n, tp) => { const x = tipo(n); if (x !== tp) erro(`Aqui precisa de ${{ stone: 'um número', bool: 'uma condição, true ou false' }[tp]}.`, n); };
  const curto = n => n.k === 'num' && n.valor <= 2047n;
  /** Registrador onde o valor está: a casa da variável, ou t[d] depois de calcular. */
  const lugar = (n, d) => n.k === 'nome' ? sReg(acha(n.nome).casa) : n.k === 'num' && n.valor === 0n ? 'zero' : (calc(n, d), t(d, n));

  function calc(n, d, para = t(d, n)) {
    switch (n.k) {
      case 'num': if (n.valor > 2147483647n) erro('Este número não cabe em 32 bits, o tamanho dos registradores.', n); return op('li', para, n.valor);
      case 'bool': return op('li', para, n.valor ? 1 : 0);
      case 'texto': return op('la', para, texto(n.valor));
      case 'nome': return op('mv', para, sReg(acha(n.nome).casa));
      case 'lista': return erro('Uma lista só pode nascer em forge, como forge v = [1, 2, 3];', n);
      case 'como': if (tipo(n.a) !== tipo(n)) erro('Essa conversão não existe neste pedaço da linguagem.', n); return calc(n.a, d, para);
      case 'un': if (n.op === '!') { quer(n.a, 'bool'); return op('seqz', para, lugar(n.a, d)); } quer(n.a, 'stone'); if (n.a.k === 'num') { if (n.a.valor > 2147483648n) erro('Este número não cabe em 32 bits.', n); return op('li', para, -n.a.valor); } return op('neg', para, lugar(n.a, d));
      case 'indice': return endereco(n, d), op('lw', para, `0(${t(d, n)})`);
      case 'chama': return chama(n, d), tipo(n) === 'nada' ? undefined : op('mv', para, 'a0');
      case 'bin': {
        if (n.op === '&&' || n.op === '||') { quer(n.a, 'bool'); quer(n.b, 'bool'); const fim = novo('fim'); calc(n.a, d); op(n.op === '&&' ? 'beqz' : 'bnez', t(d, n), fim); calc(n.b, d); rot(fim); if (para !== t(d, n)) op('mv', para, t(d, n)); return; }
        const tp = tipo(n.a); if (tipo(n) === 'texto') erro('Juntar textos só funciona dentro do echo, neste pedaço da linguagem.', n);
        if ((n.op === '==' || n.op === '!=') && tp === 'bool') quer(n.b, 'bool'); else { quer(n.a, 'stone'); quer(n.b, 'stone'); }
        const a = lugar(n.a, d), db = a === t(d, n) ? d + 1 : d;
        if ((n.op === '+' || n.op === '-') && curto(n.b)) return op('addi', para, a, n.op === '+' ? n.b.valor : -n.b.valor);
        if (n.op === '<' && curto(n.b)) return op('slti', para, a, n.b.valor);
        const b = lugar(n.b, db);
        switch (n.op) {
          case '+': return op('add', para, a, b); case '-': return op('sub', para, a, b);
          case '<': return op('slt', para, a, b); case '>': return op('slt', para, b, a);
          case '<=': return op('slt', para, b, a), op('xori', para, para, 1); case '>=': return op('slt', para, a, b), op('xori', para, para, 1);
          case '==': return op('sub', para, a, b), op('seqz', para, para); case '!=': return op('sub', para, a, b), op('snez', para, para);
        }
        op('mv', 'a0', a); op('mv', 'a1', b); op('call', usa(n.op === '*' ? '__vezes' : '__divide')); return op('mv', para, n.op === '%' ? 'a1' : 'a0');
      }
    }
  }
  /** Endereço do item da lista em t[d], conferindo o limite. */
  function endereco(n, d) {
    const v = n.alvo.k === 'nome' && acha(n.alvo.nome); if (!v || v.tipo !== 'lista') erro('Só uma variável de lista tem itens entre colchetes.', n); quer(n.i, 'stone');
    const i = lugar(n.i, d), x = t(d, n); op('li', t(d + 1, n), v.itens); op('bgeu', i, t(d + 1, n), usa('__fora')); op('slli', x, i, 2); op('add', x, x, sReg(v.casa));
  }
  function chama(n, d) {
    const v = programa.funcoes.get(n.nome); if (n.args.length > 8) erro('São valores demais: cabem 8 em uma chamada.', n);
    n.args.forEach((a, i) => { const q = tipoDe(v.params[i].tipo ?? 'stone', v); if (tipo(a) !== q) erro(`${v.params[i].nome} esperava ${v.params[i].tipo ?? 'stone'}.`, a); calc(a, d + i); });
    // as contas que ainda não acabaram esperam na pilha
    if (d) { op('addi', 'sp', 'sp', -4 * d); for (let i = 0; i < d; i++) op('sw', 't' + i, `${4 * i}(sp)`); }
    n.args.forEach((_, i) => op('mv', 'a' + i, t(d + i, n))); op('call', 'f_' + n.nome);
    if (d) { for (let i = 0; i < d; i++) op('lw', 't' + i, `${4 * i}(sp)`); op('addi', 'sp', 'sp', 4 * d); }
  }
  /** Salta para o rótulo quando a condição for falsa. */
  function seNao(n, alvo) {
    quer(n, 'bool'); const inv = { '<': 'bge', '>=': 'blt', '>': 'ble', '<=': 'bgt', '==': 'bne', '!=': 'beq' }[n.op];
    if (n.k === 'bin' && n.op === '&&') { seNao(n.a, alvo); return seNao(n.b, alvo); }
    if (n.k === 'bin' && inv && tipo(n.a) === 'stone') { quer(n.b, 'stone'); const a = lugar(n.a, 0), b = lugar(n.b, a === 't0' ? 1 : 0); return op(inv, a, b, alvo); }
    op('beqz', lugar(n, 0), alvo);
  }
  const pedacos = n => n.k === 'bin' && n.op === '+' && tipo(n) === 'texto' ? [...pedacos(n.a), ...pedacos(n.b)] : [n];
  function ecoa(args) {
    // textos vizinhos se juntam antes, para tocar menos passos
    const ps = [...args.flatMap(pedacos), { k: 'texto', valor: '\n' }], js = []; for (const p of ps) { const u = js.at(-1); if (u?.k === 'texto' && p.k === 'texto') js[js.length - 1] = { ...u, valor: u.valor + p.valor }; else js.push(p); }
    for (const p of js) {
      const tp = tipo(p); if (tp === 'lista' || tp === 'nada') erro('O echo escreve números, textos e condições.', p);
      if (tp === 'bool') { const nao = novo('nao'), fim = novo('fim'); seNao(p, nao); op('la', 'a0', texto('true')); op('j', fim); rot(nao); op('la', 'a0', texto('false')); rot(fim); op('call', usa('__texto')); }
      else { calc(p, 0, 'a0'); op('call', usa(tp === 'texto' ? '__texto' : '__numero')); }
    }
  }
  const bloco = (cs, laco) => dentro(() => cs.forEach(c => cmd(c, laco)));
  function cmd(c, laco) {
    linha = c.linha;
    switch (c.k) {
      case 'bloco': return bloco(c.corpo, laco);
      case 'forge': {
        if (c.valor.k === 'lista') { const its = c.valor.itens; if (!its.length) erro('A lista precisa de pelo menos um item.', c); const onde = listas; listas += 4 * its.length; its.forEach(i => quer(i, 'stone')); its.forEach((i, k) => op('sw', lugar(i, 0), `${onde + 4 * k}(sp)`)); const v = mora(c.nome, c, { tipo: 'lista', itens: its.length }); return op('addi', sReg(v.casa), 'sp', onde); }
        const tp = tipo(c.valor); if (tp === 'lista') erro('Duas variáveis para a mesma lista ficam fora deste pedaço da linguagem.', c); if (tp === 'nada') erro('Esta função não devolve nada para guardar.', c); if (c.tipo && tipoDe(c.tipo, c) !== tp) erro(`O valor não é ${c.tipo}.`, c.valor);
        if (livre >= CASAS) mora(c.nome, c); calc(c.valor, 0, sReg(livre)); return void mora(c.nome, c, { tipo: tp });
      }
      case 'atrib': {
        const conta = c.op ? { k: 'bin', op: c.op, a: c.alvo, b: c.valor, ini: c.ini, fim: c.fim, linha: c.linha } : c.valor;
        if (c.alvo.k === 'nome') { const v = acha(c.alvo.nome); if (v.tipo === 'lista' || tipo(conta) !== v.tipo) erro(`${c.alvo.nome} guarda outro tipo de valor.`, c.valor); return calc(conta, 0, sReg(v.casa)); }
        quer(conta, 'stone'); calc(conta, 0); endereco(c.alvo, 1); return op('sw', 't0', '0(t1)');
      }
      case 'eco': return ecoa(c.args);
      case 'expr': return tipo(c.valor) === 'nada' ? chama(c.valor, 0) : calc(c.valor, 0);
      case 'devolve': { const q = f.volta ? tipoDe(f.volta, c) : 'nada'; if ((c.valor ? tipo(c.valor) : 'nada') !== q) erro(q === 'nada' ? 'Diga o tipo devolvido com -> na linha da vein.' : `Esta função devolve ${f.volta}.`, c); if (c.valor) calc(c.valor, 0, 'a0'); return op('j', f.fim); }
      case 'break': return op('j', laco.fim); case 'continue': return op('j', laco.passo);
      case 'se': { const nao = novo('senao'), fim = novo('fim'); seNao(c.cond, nao); bloco(c.entao, laco); if (c.senao) op('j', fim); rot(nao); if (c.senao) { bloco(c.senao, laco); rot(fim); } return; }
      case 'laco': return dentro(() => { const topo = novo('laco'), l = { passo: novo('passo'), fim: novo('fim') }; if (c.comeco) cmd(c.comeco); rot(topo); linha = c.linha; seNao(c.cond, l.fim); bloco(c.corpo, l); rot(l.passo); if (c.passo) cmd(c.passo); linha = c.linha; op('j', topo); rot(l.fim); });
      case 'para': return dentro(() => {
        const v = c.lista.k === 'nome' && acha(c.lista.nome); if (!v || v.tipo !== 'lista') erro('cycle com in percorre uma variável de lista.', c.lista);
        const x = mora(c.nome, c, { tipo: 'stone' }), onde = mora('onde', c, { tipo: 'interno' }), ate = mora('até', c, { tipo: 'interno' }), topo = novo('laco'), l = { passo: novo('passo'), fim: novo('fim') };
        op('mv', sReg(onde.casa), sReg(v.casa)); op('addi', sReg(ate.casa), sReg(v.casa), 4 * v.itens); rot(topo); op('beq', sReg(onde.casa), sReg(ate.casa), l.fim); op('lw', sReg(x.casa), `0(${sReg(onde.casa)})`);
        bloco(c.corpo, l); rot(l.passo); linha = c.linha; op('addi', sReg(onde.casa), sReg(onde.casa), 4); op('j', topo); rot(l.fim);
      });
    }
  }
  function funcao(nome, v, corpo, principal) {
    esc = { v: new Map(), fora: null }; livre = maior = listas = 0; f = { buf: [], volta: v?.volta, fim: novo('sai') }; const feita = f; linha = v?.linha ?? 0;
    v?.params.forEach((q, i) => { const m = mora(q.nome, v, { tipo: tipoDe(q.tipo ?? 'stone', v) }); op('mv', sReg(m.casa), 'a' + i); });
    corpo.forEach(c => cmd(c)); f = null; const guarda = principal ? 0 : maior, quadro = listas + 4 * (guarda + (principal ? 0 : 1)); esc = null; linha = v?.linha ?? 0;
    if (quadro > 2032) erro('As listas passam do espaço que reservei na pilha.', corpo[0]);
    rot(nome); if (quadro) op('addi', 'sp', 'sp', -quadro);
    if (!principal) { op('sw', 'ra', `${quadro - 4}(sp)`); for (let i = 0; i < guarda; i++) op('sw', sReg(i), `${listas + 4 * i}(sp)`); }
    saida.push(...feita.buf); linha = v?.linha ?? 0; rot(feita.fim);
    if (!principal) { for (let i = 0; i < guarda; i++) op('lw', sReg(i), `${listas + 4 * i}(sp)`); op('lw', 'ra', `${quadro - 4}(sp)`); op('addi', 'sp', 'sp', quadro); op('ret'); }
  }
  rotina = 'preparar a pilha'; op('li', 'sp', '0x81000000'); rotina = '';
  funcao('main', null, programa.corpo, true);
  rotina = 'encerrar'; op('li', 't0', '0x10001000'); op('li', 't1', 1); op('sw', 't1', '0(t0)'); rotina = '';
  for (const [n, v] of programa.funcoes) { poe(''); funcao('f_' + n, v, v.corpo, false); }
  linha = 0;
  for (const r of usadas) { rotina = ROTINAS[r][0]; ROTINAS[r][2].split('\n').forEach(l => poe(l)); }
  if (usadas.has('__zero')) { rotina = 'avisar o erro'; PARA.split('\n').forEach(l => poe(l)); poe('__msgzero: .asciz "Divisão por zero.\\n"'); if (usadas.has('__fora')) poe('__msgfora: .asciz "Posição fora da lista.\\n"'); }
  for (const [s, r] of textos) poe(`${r}: .asciz ${JSON.stringify(s)}`);
  if (usadas.has('__numero')) { poe('        .align 2'); poe('__dezenas: .word 1000000000, 100000000, 10000000, 1000000, 100000, 10000, 1000, 100, 10, 1, 0'); }
  return { asm: saida.map(x => x.l).join('\n') + '\n', linhas: saida };
}
