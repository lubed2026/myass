package ef


// ============================================================
// ELF64 ET_REL 常量
// ============================================================

const (
	ET_REL64      = 1
	EM_X86_64     = 62

	SHT_NULL64    = 0
	SHT_PROGBITS64 = 1
	SHT_SYMTAB64  = 2
	SHT_STRTAB64  = 3
	SHT_RELA64    = 4
	SHT_NOBITS64  = 8

	SHF_WRITE64   = 0x1
	SHF_ALLOC64   = 0x2
	SHF_EXECINSTR64 = 0x4

	STB_LOCAL64   = 0
	STB_GLOBAL64  = 1
	STT_NOTYPE64  = 0
	STT_SECTION64 = 3

	R_X86_64_NONE64  = 0
	R_X86_64_6464    = 1
	R_X86_64_PC32_64 = 2
	R_X86_64_32_64   = 10
	R_X86_64_32S64   = 11

	SHN_UNDEF64 = 0
	SHN_ABS64   = 0xFFF1
)

// Elf64Sym 对应 Elf64_Sym（24 字节）
type Elf64Sym struct {
	Name  uint32
	Info  uint8
	Other uint8
	Shndx uint16
	Value uint64
	Size  uint64
}

// Elf64Rela 对应 Elf64_Rela（24 字节）
type Elf64Rela struct {
	Offset uint64
	Info   uint64 // sym_idx << 32 | type
	Addend int64
}
