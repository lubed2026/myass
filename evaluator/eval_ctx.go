package evaluator

import "gitee.com/lubed/myass/ef"

type EvalCtx struct {
	PC         int64
	SecBase    int64
	Sections   map[string]*ef.Section
	Symbols    map[string]*ef.Symbol
	AllowUndef bool
	CurrentSection string // ★ 新增：当前正在编码的段名
	// ELF32 重定位收集
	RelocSec   string
	RelocOff   *int64       // 当前指令内的字节偏移
	Relocs     *[]ef.Elf32Rel
	SymIndex   map[string]uint32
	// ELF64 重定位收集（与 ELF32 互斥使用）
	RelocSec64  string
	Relocs64    *[]ef.Elf64Rela
	SymIndex64  map[string]uint32
	RelocType64 uint32 // R_X86_64_32 / 32S / PC32 / 64
}