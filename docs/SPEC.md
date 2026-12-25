# rv32emu: especificação

Emulador de uma HART RISC-V **RV32IMA** com `FENCE.I`, somente modo máquina (M), sem interrupções.
Este documento é normativo: se o código divergir dele, um dos dois tem um defeito.

## 1. ISA coberta

Base RV32I v2.1, mais o mínimo de Zicsr e da arquitetura privilegiada para que
programas possam tratar traps (`CSRR*`, `MRET`, `WFI`).

| Formato | Campos (bit 31 → 0) | Imediato (sempre com extensão de sinal a partir do bit 31) |
|---|---|---|
| R | funct7 rs2 rs1 funct3 rd opcode | não tem |
| I | imm[11:0] rs1 funct3 rd opcode | 12 bits, −2048..2047 |
| S | imm[11:5] rs2 rs1 funct3 imm[4:0] opcode | 12 bits, −2048..2047 |
| B | imm[12\|10:5] rs2 rs1 funct3 imm[4:1\|11] opcode | 13 bits, par, −4096..4094 |
| U | imm[31:12] rd opcode | 32 bits, 12 bits baixos zerados |
| J | imm[20\|10:1\|11\|19:12] rd opcode | 21 bits, par, −1 MiB..1 MiB−2 |

| Família | Instruções |
|---|---|
| Aritmética/lógica R | `ADD SUB SLL SLT SLTU XOR SRL SRA OR AND` |
| Aritmética/lógica I | `ADDI SLTI SLTIU XORI ORI ANDI SLLI SRLI SRAI` |
| U | `LUI AUIPC` |
| Saltos | `JAL JALR` |
| Desvios com sinal / sem sinal | `BEQ BNE BLT BGE` / `BLTU BGEU` |
| Cargas / armazenamentos | `LB LH LW LBU LHU` / `SB SH SW` |
| Sistema | `FENCE FENCE.I ECALL EBREAK` |
| M | `MUL MULH MULHSU MULHU DIV DIVU REM REMU` |
| A | `LR.W SC.W AMOSWAP.W AMOADD.W AMOXOR.W AMOAND.W AMOOR.W AMOMIN.W AMOMAX.W AMOMINU.W AMOMAXU.W` |
| Suporte a traps | `CSRRW CSRRS CSRRC CSRRWI CSRRSI CSRRCI MRET WFI` |

Regras que costumam gerar erro:

- `SLTIU` estende o imediato **com sinal** e só depois compara sem sinal.
- Shifts por registrador usam apenas `rs2[4:0]`. Shifts imediatos exigem
  `imm[11:5]` igual a `0000000` (`SLLI`, `SRLI`) ou `0100000` (`SRAI`); qualquer outro
  valor é instrução ilegal.
- `JALR` calcula `(rs1 + imm) & ~1`, lendo `rs1` antes de escrever `rd`.
- `FENCE` é um no-op determinístico: há uma única HART e a memória é sequencial.
  Campos reservados de `FENCE` são ignorados, como a ISA exige.
- `WFI` é um no-op, pois não há interrupções.
- Divisão não gera trap: por zero, o quociente tem todos os bits em 1 e o resto é o dividendo;
  `-2³¹ / -1` dá `-2³¹` com resto 0.
- `SC.W` só grava se o endereço é o do último `LR.W`, sem outro `SC.W` nem trap no meio.
  Os bits `aq` e `rl` não têm efeito, e `FENCE.I` é um no-op: não há cache de instruções.
- O assembler de `.s` e a página no navegador continuam aceitando só RV32I.
- **`x0`** sempre lê 0; escritas são descartadas sem erro. Efeitos colaterais da
  instrução (por exemplo, a leitura de MMIO em `LW x0, ...`) ainda acontecem.

**Fora do escopo:** F, D, C, modos S/U, PMP, MMU e
interrupções. Qualquer codificação não listada acima gera trap de instrução
ilegal (`mcause = 2`, `mtval` = palavra da instrução).

## 2. Memória

- Endereçamento de 32 bits por byte, **little-endian** explícito, independente do host.
- A RAM tem 16 MiB, começa em `--base` (padrão `0x80000000`) e é zerada no reset. Se
  `base + 16 MiB` passar de 2³², a RAM é truncada no fim do espaço de endereços.
- **ROM:** segmentos ELF sem permissão de escrita (`PF_W`) viram faixas somente
  leitura; escrever nelas gera falha de acesso (`mcause = 7`). Binários crus são
  inteiramente graváveis, pois o formato não traz permissões.
- Permissão de execução não é imposta: qualquer endereço de RAM pode ser buscado.
- **Acesso desalinhado gera trap**, nunca é emulado: `LH/LHU/SH` exigem endereço par
  e `LW/SW`, múltiplo de 4. O desalinhamento tem prioridade sobre a falha de acesso.
  Nenhum efeito parcial ocorre: `rd` e a memória ficam intactos.
- Instruções têm 4 bytes. Um salto ou desvio **tomado** para alvo não múltiplo de 4
  gera `mcause = 0` na própria instrução de salto, sem escrever `rd`.
- Endereço não mapeado gera falha de acesso. Buscar instrução em MMIO também.

Estado de reset: `x1..x31 = 0`, CSRs = 0 (exceto campos fixos) e `pc` = entrada da
imagem. O programa é responsável por inicializar `sp`.

## 3. MMIO

| Base | Tamanho | Dispositivo |
|---|---|---|
| `0x10000000` | 8 | UART (subconjunto do 16550) |
| `0x10001000` | 8 | `tohost` (término) |
| `0x10002000` | 16 | Contadores (somente leitura) |

**UART.** O offset seleciona o registrador; só o byte baixo é usado, em qualquer largura.

| Offset | Leitura | Escrita |
|---|---|---|
| 0 | RX: próximo byte, ou 0 se vazio | TX: transmite o byte (ignorado com `LCR.DLAB = 1`) |
| 3 | LCR | LCR |
| 5 | LSR: bit 0 = há byte em RX; bits 5 e 6 = TX livre (sempre 1) | ignorada |
| demais | 0 | ignorada |

A entrada RX vem de `--uart-in`, lida por inteiro antes da execução; sem a opção, RX
está sempre vazio. Assim o MMIO é síncrono e a execução, reprodutível.

**`tohost`.** Uma escrita no offset 0 com bit 0 = 1 encerra a emulação com código
`valor >> 1` (1 = sucesso, `(n << 1) | 1` = falha `n`). Escrever 0 não tem efeito.
Outro valor par seria um comando HTIF, não suportado: falha de acesso. O offset 4
(metade alta) aceita escritas e as ignora. Leituras retornam 0.

**Contadores.** Palavras `cycle` (0), `cycleh` (4), `instret` (8), `instreth` (12).
Somente acessos de 32 bits; escrita ou outra largura gera falha de acesso.

`cycle` avança 1 por passo, inclusive nos que geram trap. `instret` avança só quando a
instrução se completa; as que geram trap (inclusive `ECALL` e `EBREAK`) não contam.
Uma leitura vê os valores anteriores à própria instrução.

## 4. Traps e CSRs

| CSR | Endereço | Comportamento |
|---|---|---|
| `mstatus` | `0x300` | `MIE` (3) e `MPIE` (7) graváveis; `MPP` (12:11) fixo em `11`; resto 0 |
| `misa` | `0x301` | fixo em `0x40001101` (RV32IMA); escrita ignorada |
| `mie`, `mip` | `0x304`, `0x344` | fixos em 0, pois não há interrupções; escrita ignorada |
| `mtvec` | `0x305` | bits 1:0 fixos em 0 (modo direto) |
| `mscratch` | `0x340` | leitura e escrita |
| `mepc` | `0x341` | bits 1:0 fixos em 0 |
| `mcause` | `0x342` | leitura e escrita |
| `mtval` | `0x343` | leitura e escrita |
| `cycle`, `instret` | `0xC00`, `0xC02` | somente leitura; metades altas em `0xC80`, `0xC82` |
| `mhartid` | `0xF14` | 0, somente leitura |

CSR inexistente ou escrita em CSR somente leitura gera instrução ilegal. `CSRRS/CSRRC`
com `rs1 = x0` (ou imediato 0) não escrevem, portanto podem ler CSRs somente leitura.

| `mcause` | Causa | `mtval` |
|---|---|---|
| 0 | endereço de instrução desalinhado | alvo do salto |
| 1 | falha de acesso na busca | `pc` |
| 2 | instrução ilegal | palavra da instrução |
| 3 | `EBREAK` | 0 |
| 4 / 6 | carga / armazenamento desalinhado | endereço |
| 5 / 7 | falha de acesso em carga / armazenamento | endereço |
| 11 | `ECALL` em modo M | 0 |

Ao entrar no trap: `mepc` = `pc` da instrução que falhou, `mcause` e `mtval` conforme a
tabela, `MPIE ← MIE`, `MIE ← 0`, `pc ← mtvec`. `MRET`: `pc ← mepc`, `MIE ← MPIE`,
`MPIE ← 1`. Para pular um `ECALL`, o tratador deve somar 4 a `mepc`.

### Condições de parada

| Texto | Condição |
|---|---|
| `exit code=N` | escrita em `tohost` |
| `unhandled-trap ...` | trap com `mtvec = 0`, valor reservado para "sem tratador". Os CSRs são atualizados e `pc` fica na instrução que falhou |
| `trap-loop ...` | a própria instrução em `mtvec` gera trap, o que se repetiria para sempre |
| `infinite-loop` | salto, desvio tomado ou `MRET` para si mesmo; sem interrupções, nunca sai |
| `max-steps` | limite de `--max-steps` atingido (somente `run`) |

Só laços de uma instrução são detectados; para os demais, use `--max-steps`.

## 5. Imagens, erros e saídas

O arquivo é ELF se começar com `7F 45 4C 46` ou tiver extensão `.elf`; caso contrário é
binário cru, carregado em `--base`, que também é o ponto de entrada.

ELF aceito: classe 32, little-endian, versão 1, `ET_EXEC`, `EM_RISCV`, sem a flag RVC.
Segmentos `PT_LOAD` vão para `p_paddr`; a parte além de `p_filesz` é zerada. Todos
precisam caber na RAM, então um ELF ligado em outro endereço requer `--base`.

**Erros de carga** têm formato único, uma linha, em stderr:

    rv32emu: loader: <tipo>: <detalhe>

| Tipo | Significado |
|---|---|
| `io` | arquivo ilegível |
| `empty` | arquivo vazio ou ELF sem `PT_LOAD` com conteúdo |
| `bad-magic` | `.elf` sem a assinatura ELF |
| `truncated` | cabeçalho ou segmento além do fim do arquivo |
| `unsupported` | classe, endianness, versão, tipo, máquina ou extensão C |
| `bad-segment` | `memsz < filesz`, endereço além de 2³² ou sobreposição |
| `bad-entry` | entrada desalinhada ou fora de segmento executável |
| `out-of-range` | segmento não cabe na RAM |

**Disassembly:** `<endereço>: <palavra>  <mnemônico> <operandos>`. Nomes ABI, sem
pseudoinstruções, alvos de `JAL` e desvios como endereço absoluto. O que não é
decodificável aparece como `.word`; bytes finais que não formam palavra, como `.byte`.

**Trace** (stderr), uma linha por passo, começando em 1:

    #<passo> <disassembly> ; <efeito>

`<efeito>` é `reg=0x...`, `[0xENDEREÇO]=0x...` (largura do acesso), ou
`trap mcause=... mepc=... mtval=...`; ausente quando não há efeito a mostrar.
Se a busca falha, a palavra aparece como `--------`.

**Registradores:** `pc`, depois `x0..x31` em ordem, quatro por linha.

Nenhuma saída contém horário, endereço do host ou depende da ordem de mapas.

### Código de saída do processo

| Código | Significado |
|---|---|
| código do programa | `tohost`; valores acima de 255 viram 255 |
| 1 | falha de carga ou de E/S |
| 2 | uso incorreto da CLI |
| 124 | `--max-steps` atingido |
| 125 | `unhandled-trap`, `trap-loop` ou `infinite-loop` |

O programa também pode sair com 1, 2, 124 ou 125; a linha `halt:` em stderr desambigua.

## 6. Servidor GDB

`rv32emu gdb <imagem>` atende uma conexão do protocolo remoto do GDB em `127.0.0.1` e
termina quando o programa sai ou o GDB desconecta. A HART começa parada na entrada.

| Pacote | Suporte |
|---|---|
| `g G p P` | `x0..x31`, `pc` e os CSRs da seção 4 (número 65 + endereço) |
| `m M X` | só RAM; a escrita alcança também as faixas ROM. MMIO responde `E0e` |
| `c s vCont` | execução e passo; sinais enviados pelo GDB são ignorados |
| `Z0 Z1` | breakpoints, sem alterar a memória |
| `Z2 Z3 Z4` | watchpoints de escrita, leitura e acesso, sem limite de quantidade |
| `0x03` | Ctrl+C, verificado a cada 4096 passos; responde `S02` |

A parada por watchpoint ocorre depois da instrução que fez o acesso. `tohost` responde
`W` com o código de saída. As demais condições de parada mostram o motivo no console e
viram um sinal:

| Sinal | Causa |
|---|---|
| `SIGTRAP` | `EBREAK` ou `infinite-loop` |
| `SIGILL` | instrução ilegal |
| `SIGBUS` | acesso ou salto desalinhado |
| `SIGSEGV` | falha de acesso |
| `SIGSYS` | `ECALL` |

Um trap com tratador em `mtvec` não para a execução. Gravar o `pc` retoma uma HART
parada, exceto depois de `tohost`.
