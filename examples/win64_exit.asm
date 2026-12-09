; win64_exit.asm
BITS 64
default rel

section .text
global _start
extern ExitProcess

_start:
sub rsp, 40      ; shadow space + 对齐
mov ecx, 0       ; exit code = 0
call ExitProcess
; 不会到这里
