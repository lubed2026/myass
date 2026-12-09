; hello_win64.asm
BITS 64
default rel

section .data
    msg     db "Eat at Joe's!", 10
    msg_len equ $ - msg

section .bss
    written resq 1

section .text
    global _start
    extern GetStdHandle
    extern WriteFile
    extern ExitProcess

_start:
    sub rsp, 40

    mov ecx, -11          ; STD_OUTPUT_HANDLE
    call GetStdHandle
    mov rcx, rax          ; hStdout

    lea rdx, [msg]
    mov r8d, msg_len
    lea r9, [written]
    mov qword [rsp+32], 0 ; lpOverlapped
    call WriteFile

    xor ecx, ecx
    call ExitProcess