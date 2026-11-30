.intel_syntax noprefix
.global _start, slot, counter
.text
_start:
    mov esi, esp
    mov ecx, DWORD PTR [esi]
    lea esi, [esi+ecx*4+8]
environment:
    lodsd
    test eax, eax
    jnz environment
auxiliary:
    lodsd
    mov ebx, eax
    lodsd
    cmp ebx, 32
    jne auxiliary
    mov DWORD PTR [syscall_entry], eax
again:
    mov eax, DWORD PTR [slot]
    test eax, eax
    jz wait
    call eax
    mov DWORD PTR [slot], 0
wait:
    mov DWORD PTR [timeout], 0
    mov DWORD PTR [timeout+4], 10000
    mov eax, 142
    xor ebx, ebx
    xor ecx, ecx
    xor edx, edx
    xor esi, esi
    lea edi, [timeout]
    call DWORD PTR [syscall_entry]
    jmp again
.data
slot: .long 0
counter: .long 0
syscall_entry: .long 0
timeout: .long 0, 0
