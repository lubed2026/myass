package ef

const (
	ET_REL          = 1
	EM_386          = 3
	SHT_NULL        = 0
	SHT_PROGBITS    = 1
	SHT_SYMTAB      = 2
	SHT_STRTAB      = 3
	SHT_REL         = 9
	SHT_NOBITS      = 8
	SHF_WRITE       = 0x1
	SHF_ALLOC       = 0x2
	SHF_EXECINSTR   = 0x4
	SHN_UNDEF       = 0
	SHN_ABS         = 0xFFF1
	STB_LOCAL       = 0
	STB_GLOBAL      = 1
	STT_NOTYPE      = 0
	STT_SECTION     = 3
	R_386_32        = 1
	R_386_PC32      = 2
)

// Elf32Sym 对应 Elf32_Sym
type Elf32Sym struct {
	Name  uint32
	Value uint32
	Size  uint32
	Info  uint8
	Other uint8
	Shndx uint16
}

// Elf32Rel 对应 Elf32_Rel（无显式 addend，addend 存在于指令中）
type Elf32Rel struct {
	Offset uint32
	Info   uint32 // sym_index << 8 | type
}
