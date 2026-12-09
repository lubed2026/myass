package asm

import "gitee.com/lubed/myass/ef"

type elf64Ctx struct {
	secNames   []string
	secData    map[string][]byte
	secFlags   map[string]uint32
	secAlign   map[string]uint32
	secType    map[string]uint32
	secIndex   map[string]int
	secSize    map[string]uint64 // 内存大小（.bss 用）

	syms    []ef.Elf64Sym
	symName map[string]uint32
	strtab  []byte
	symtab  []byte

	relocs     map[string][]ef.Elf64Rela // 目标节名 → Rela 列表
	relSecName map[string]string
	firstGlobal int
}

func NewElf64Ctx() *elf64Ctx {
	c := &elf64Ctx{
		secData:  map[string][]byte{},
		secFlags: map[string]uint32{},
		secAlign: map[string]uint32{},
		secType:  map[string]uint32{},
		secIndex: map[string]int{},
		secSize:  map[string]uint64{},
		symName:  map[string]uint32{},
		relocs:   map[string][]ef.Elf64Rela{},
		relSecName: map[string]string{},
	}
	c.secNames = append(c.secNames, "") // NULL 节头
	c.syms = append(c.syms, ef.Elf64Sym{}) // NULL 符号
	c.strtab = append(c.strtab, 0)
	return c
}

func (c *elf64Ctx) AddSymbol(name, section string, value uint64, bind, typ uint8) uint32 {
	// ★ SECTION 符号的 name 为空，用 section 名作 key 避免冲突
	key := name
	if typ == ef.STT_SECTION64 {
		key = "\x00section:" + section
	}
	if idx, ok := c.symName[key]; ok {
		return idx
	}
	nameOff := uint32(len(c.strtab))
	c.strtab = append(c.strtab, []byte(name)...)
	c.strtab = append(c.strtab, 0)

	var shndx uint16
	switch section {
	case "":
		shndx = ef.SHN_UNDEF64
	case ".abs":
		shndx = ef.SHN_ABS64
	default:
		shndx = uint16(c.secIndex[section])
	}

	idx := uint32(len(c.syms))
	c.syms = append(c.syms, ef.Elf64Sym{
		Name: nameOff, Info: (bind << 4) | (typ & 0xf),
		Other: 0, Shndx: shndx, Value: value, Size: 0,
	})
	c.symName[key] = idx
	if name != "" {
		c.symName[name] = idx // 具名符号也按名字索引
	}
	return idx
}

func (c *elf64Ctx) AddReloc64(section string, offset uint64, symIdx uint32, typ uint32, addend int64) {
	c.relocs[section] = append(c.relocs[section], ef.Elf64Rela{
		Offset: offset,
		Info:   (uint64(symIdx) << 32) | uint64(typ),
		Addend: addend,
	})
}

