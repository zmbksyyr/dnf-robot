SECTIONS {
  . = 0;
  .blob : {
    LONG(buy_hook) LONG(confirm_hook) LONG(cancel_hook) LONG(delivery_hook)
    LONG(pending_hook) LONG(result_hook)
    *(.text*) *(.rodata*) *(.got*)
  }
  /DISCARD/ : { *(.comment) *(.note*) *(.eh_frame*) }
}
