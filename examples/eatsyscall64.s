SECTION .data
    EatMsg: db "Eat at Joe's!",10
    EatLen: equ $-EatMsg

SECTION .bss

SECTION .text
    global _start

_start:
    pause
    nop

Write:
    push rbp
    mov rbp,rsp
    mov rax,1
    mov rdi,1
    mov rsi,EatMsg
    mov rdx,EatLen
    syscall
    mov rax,60
    mov rdi,0
    syscall