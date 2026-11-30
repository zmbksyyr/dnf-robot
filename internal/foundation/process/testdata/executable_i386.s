.intel_syntax noprefix
.global _start, slot, counter
.text
_start:
    mov eax, DWORD PTR [slot]
    test eax, eax
    jz wait
    call eax
    mov DWORD PTR [slot], 0
wait:
    mov eax, 158
    int 0x80
    jmp _start
.data
slot: .long 0
counter: .long 0
