/* Leiaute da suíte rv32ui para o rv32emu: tohost cai no dispositivo MMIO. */
OUTPUT_ARCH(riscv)
ENTRY(_start)
PHDRS { text PT_LOAD FLAGS(5); data PT_LOAD FLAGS(6); }
SECTIONS
{
  . = 0x80000000;
  .text : { *(.text.init) *(.text*) } :text
  . = ALIGN(0x1000);
  .data : { *(.data*) *(.sdata*) *(.bss*) } :data
  _end = .;
  .tohost 0x10001000 (NOLOAD) : { *(.tohost) } :NONE
}
