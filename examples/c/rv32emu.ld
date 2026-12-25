/* Leiaute mínimo para programas em C no rv32emu: 16 MiB de RAM em 0x80000000. */
OUTPUT_ARCH(riscv)
ENTRY(_start)
PHDRS { text PT_LOAD FLAGS(5); data PT_LOAD FLAGS(6); }
SECTIONS
{
  . = 0x80000000;
  .text : { *(.text.init) *(.text*) *(.rodata*) *(.srodata*) } :text
  . = ALIGN(0x1000);
  .data : { *(.data*) *(.sdata*) } :data
  .bss : { *(.sbss*) *(.bss*) *(COMMON) } :data
  _fim_dados = .;
  _pilha = 0x81000000;
}
