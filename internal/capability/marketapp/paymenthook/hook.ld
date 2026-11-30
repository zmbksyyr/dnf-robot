SECTIONS {
  . = 0;
  .blob : {
    LONG(buy_hook) LONG(confirm_hook) LONG(cancel_hook) LONG(delivery_hook)
    *(.text*) *(.rodata*) *(.got*)
  }
  /DISCARD/ : { *(.comment) *(.note*) *(.eh_frame*) }
}
