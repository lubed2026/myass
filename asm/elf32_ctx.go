package asm

import "gitee.com/lubed/myass/ef"

// elf32Ctx 收集 ELF32 输出所需的全部中间数据
type elf32Ctx struct {
	secNames   []string            // 参与输出的节名（不含 .shstrtab / .symtab / .strtab）
	secData    map[string][]byte
	secFlags   map[string]uint32
	secAlign   map[string]uint32
	secIndex   map[string]int      // 节名 → 节头表索引（从 0 开始，0 是 NULL）
	syms       []ef.Elf32Sym          // 符号表（索引 0 是 NULL 符号）
	symName    map[string]uint32   // 符号名 → 符号表索引
	strtab     []byte              // .strtab 内容
	relocs     map[string][]ef.Elf32Rel // 节名 → 该节的重定位列表
	relSecName map[string]string   // 目标节名 → 重定位节名（.rel.xxx）
	firstGlobal int
}

func NewElf32Ctx() *elf32Ctx {
	c := &elf32Ctx{
		secData:  map[string][]byte{},
		secFlags: map[string]uint32{},
		secAlign: map[string]uint32{},
		secIndex: map[string]int{},
		symName:  map[string]uint32{},
		relocs:   map[string][]ef.Elf32Rel{},
		relSecName: map[string]string{},
	}
	// 索引 0：空节头
	c.secNames = append(c.secNames, "")
	// 索引 0：NULL 符号
	c.syms = append(c.syms, ef.Elf32Sym{})
	c.strtab = append(c.strtab, 0) // 字符串表以 \0 开头
	return c
}

// ---- 符号管理 ----

func (c *elf32Ctx) AddSymbol(name string, section string, offset uint32, bind, typ uint8) uint32 {
	if idx, ok := c.symName[name]; ok {
		return idx
	}

	nameOff := uint32(len(c.strtab))
	if name != section {
		c.strtab = append(c.strtab, []byte(name)...)
		c.strtab = append(c.strtab, 0)
	} else {
		nameOff=0
	}

	var shndx uint16
	if section == "" {
		shndx = ef.SHN_UNDEF
	} else if section == ".abs" {
		shndx = ef.SHN_ABS
	} else {
		shndx = uint16(c.secIndex[section])
	}

	idx := uint32(len(c.syms))
	c.syms = append(c.syms, ef.Elf32Sym{
		Name: nameOff, Value: offset, Size: 0,
		Info: (bind << 4) | (typ & 0xf), Shndx: shndx,
	})
	c.symName[name] = idx
	return idx
}

// AddReloc32 登记一条 ELF32 Rel，并同步 relSecName。
// symIdx 由调用方从 symName 查得；typ 是 R_386_* 常量。
func (c *elf32Ctx) AddReloc32(section string, offset uint32, symIdx uint32, typ uint32) {
	if c.relocs == nil {
		c.relocs = map[string][]ef.Elf32Rel{}
	}
	c.relocs[section] = append(c.relocs[section], ef.Elf32Rel{
		Offset: offset,
		Info:   (symIdx << 8) | (typ & 0xff),
	})
	// 确保对应的 .rel.<section> 节会被 build 时创建
	if _, exists := c.relSecName[section]; !exists {
		c.relSecName[section] = ".rel" + section
	}
}
