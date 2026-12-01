SECTIONS {
  . = 0;
  .blob : {
    LONG(buy_hook) LONG(confirm_hook) LONG(cancel_hook) LONG(delivery_hook)
    LONG(pending_hook) LONG(result_hook)
    LONG(request_hook) LONG(point_result_hook) LONG(rejection_query_hook)
    LONG(result_queue_hook)
    LONG(sale_defer_hook) LONG(sale_queue_hook) LONG(sale_begin_hook)
    LONG(sale_connection_hook) LONG(sale_exec_hook) LONG(sale_commit_hook)
    LONG(point_send_hook) LONG(sale_state)
    *(.text*) *(.rodata*) *(.got*)
  }
  .state ALIGN(4) (NOLOAD) : { *(.state) }
  /DISCARD/ : { *(.comment) *(.note*) *(.eh_frame*) }
}
