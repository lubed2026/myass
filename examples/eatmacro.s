section .data
	SCRWIDTH: equ 80
	PosTerm: db 27, "[01;01H"
	POSLEN: equ $-PosTerm
	ClearTerm: db 27,"[2J"
	CLEARLEN equ $-ClearTerm
	AdMsg: db "Eat At Joe's!"
	ADLEN: equ $-AdMsg
	Prompt: db "Press Enter:"
	PROMPTLEN: equ $-Prompt
	Digits: db "0001020304050607080910111213141516171819"
	        db "2021222324252627282930313233343536373839"
	        db "4041424344454647484950515253545556575859"
	        db "606162636465666768697071727374757677787980"

section .bss

section .text
	%macro ExitProg 0
	    mov rsp,rbp
	    pop rbp
	    mov rax,60
	    mov rdi,0
	    syscall
	%endmacro

	%macro WaitEnter 0
    	mov rax,0
    	mov rdi,0
    	syscall
	%endmacro
	
	%macro WriteStr 2
    	push r11
    	push rax
    	push rcx
    	mov rax,1
    	mov rdi,1
    	mov rsi,%1
    	mov rdx,%2
    	syscall
    	pop rcx
    	pop rax
    	pop r11
	%endmacro
	
	%macro ClrScr 0
    	push rax
    	push rbx
    	push rcx
    	push rdx
    	push rsi
    	push rdi
    	WriteStr ClearTerm,CLEARLEN
    	pop rdi
    	pop rsi
    	pop rdx
    	pop rcx
    	pop rbx
    	pop rax
	%endmacro
	
	%macro GotoXY 2
    	push rdx
    	push rcx
    	push rbx
    	push rax
    	push rsi
    	push rdi
    	xor rdx,rdx
    	xor rcx,rcx
    	mov dl,%2
    	mov cx, word [Digits+rdx*2]
    	mov word [PosTerm+2],cx
    	mov dl,%1
    	mov cx,word [Digits+rdx*2]
    	mov word [PosTerm+5],cx
    	WriteStr PosTerm,POSLEN
    	pop rdi
    	pop rsi
    	pop rbx
    	pop rcx
    	pop rdx
	%endmacro
	
	%macro WriteCtr 3
    	push rbx
    	push rdx
    	mov rdx,%3
    	xor rbx,rbx
    	mov bl,SCRWIDTH
    	sub bl,dl
    	shr bl,1
    	GotoXY bl,%1
    	WriteStr %2,%3
    	pop rdx
    	pop rbx
	%endmacro
	
	global _start

	_start:
		push rbp
		mov rbp,rsp
		and rsp,-16
	
		ClrScr
		WriteCtr 12,AdMsg,ADLEN
		GotoXY 1,23
		WriteStr Prompt,PROMPTLEN
		WaitEnter 
		ExitProg
