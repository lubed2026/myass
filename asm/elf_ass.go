package asm

import (
	"gitee.com/lubed/myass/ef"
	"gitee.com/lubed/myass/encoder"
)

const (
	elfBase    = 0x400000
	pageSize   = 0x1000
	ehdrSize   = 64
	phdrSize   = 56
	shdrSize64 = 64 // Elf64_Shdr 大小
	headerSize = ehdrSize + phdrSize // 120
)

type RawReloc struct {
	Offset int    // 段内偏移
	Sym    string
	Kind   encoder.RelocKind
	Addend int64  // 用户语义
	Width  int
}

type ElfAss struct {
	ASS
	secRelocs map[string][]RawReloc // 按段名分桶
}

// layoutSectionsELF 为 ELF 可执行文件分配绝对虚拟地址。
// .text / .data 从文件偏移 headerSize 开始，.bss 紧随其后但不占文件空间。
func (a *ElfAss) layoutSectionsELF() {
	//fmt.Printf("[LAYOUT] order=%v\n", a.order)
	off := int64(headerSize)
	for _, name := range a.order {
		if name == ".bss" { continue }
		sec := a.sections[name]
		sec.Base = elfBase + off
		off += int64(len(sec.Data))
	}
	if bss, ok := a.sections[".bss"]; ok {
		bss.Base = elfBase + off
	}
}

func NewElfAss() *ElfAss {
	return &ElfAss{
		ASS:ASS{sections: map[string]*ef.Section{},
			symbols:     map[string]*ef.Symbol{},
			globalSet64: map[string]bool{},
		},
		secRelocs:   map[string][]RawReloc{},
	}
}