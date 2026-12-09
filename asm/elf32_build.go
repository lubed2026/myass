package asm

import (
	"fmt"
	"gitee.com/lubed/myass/ef"
	"sort"
	"encoding/binary"
	"gitee.com/lubed/myass/encoder"
)

type Elf32_Ehdr = struct {
	Fe_ident     [16]uint8
	Fe_type      uint16
	Fe_machine   uint16
	Fe_version   uint32
	Fe_entry     uint32
	Fe_phoff     uint32
	Fe_shoff     uint32
	Fe_flags     uint32
	Fe_ehsize    uint16
	Fe_phentsize uint16
	Fe_phnum     uint16
	Fe_shentsize uint16
	Fe_shnum     uint16
	Fe_shstrndx  uint16
}
type secLayout32 struct {
	name    string
	data    []byte
	typ     uint32
	flags   uint32
	align   uint32
	entsize uint32
	link    uint32
	info    uint32
}
// ---- 构建 ELF32 文件 ----
func mapRelocKind32(k encoder.RelocKind) uint32 {
	switch k {
	case encoder.RelocAbs8:  return 22 // R_386_8
	case encoder.RelocAbs16: return 20 // R_386_16
	case encoder.RelocAbs32: return 1  // R_386_32
	case encoder.RelocPC8:   return 23 // R_386_PC8
	case encoder.RelocPC32:  return 2  // R_386_PC32
	}
	return 0
}

func writeFieldLE(b []byte, v int64, width int) {
	switch width {
	case 1:
		b[0] = byte(v)
	case 2:
		b[0] = byte(v)
		b[1] = byte(v >> 8)
	case 4:
		b[0] = byte(v)
		b[1] = byte(v >> 8)
		b[2] = byte(v >> 16)
		b[3] = byte(v >> 24)
	}
}
func (a *Elf32Ass) buildELF32() ([]byte, error) {
	c := a.preCtx32
	if c == nil {
		return nil, fmt.Errorf("内部错误：preCtx32 未初始化")
	}
	// ★ 消费 secRelocs:现场转成 Elf32Rel
	for secName, raws := range a.secRelocs {
		sec := a.sections[secName]
		for _, r := range raws {
			symIdx, ok := c.symName[r.Sym]
			if !ok {
				a.errs = append(a.errs, fmt.Errorf("重定位引用未注册符号 %s", r.Sym))
				continue
			}

			// 用户 addend → 链接器 addend
			addend := r.Addend
			if r.Kind == encoder.RelocPC32 || r.Kind == encoder.RelocPC8 {
				addend -= 4 // x86 rel 基准是下一条指令
			}

			// ELF32 Rel 无显式 addend,必须预填到指令字段
			writeFieldLE(sec.Data[r.Offset:], addend, r.Width)

			c.AddReloc32(secName,
				uint32(r.Offset),
				symIdx,
				mapRelocKind32(r.Kind),
			)
		}
	}
	// 填充节数据与属性（符号已在 AssembleELF32 中注册）
	for _, name := range a.order {
		sec := a.sections[name]
		c.secData[name] = sec.Data
		switch name {
		case ".text":
			c.secFlags[name] = ef.SHF_ALLOC | ef.SHF_EXECINSTR
			c.secAlign[name] = 16
		case ".data":
			c.secFlags[name] = ef.SHF_ALLOC | ef.SHF_WRITE
			c.secAlign[name] = 4
		case ".bss":
			c.secFlags[name] = ef.SHF_ALLOC | ef.SHF_WRITE
			c.secAlign[name] = 4
		default:
			c.secFlags[name] = ef.SHF_ALLOC
			c.secAlign[name] = 1
		}
	}

	// 4. 布局：计算各节在文件中的偏移
	// 顺序：.text / .data / .bss（NOBITS 不占文件）/ .rel.* / .symtab / .strtab / .shstrtab

	var layouts []secLayout32

	// 用户节
	for _, name := range c.secNames[1:] {
		typ := uint32(ef.SHT_PROGBITS)
		if name == ".bss" {
			typ = ef.SHT_NOBITS
		}
		layouts = append(layouts, secLayout32{
			name: name, data: c.secData[name], typ: typ,
			flags: c.secFlags[name], align: c.secAlign[name],
		})
	}

	// 重定位节
	relNames := make([]string, 0, len(c.relSecName))
	for target := range c.relSecName {
		relNames = append(relNames, target)
	}
	sort.Strings(relNames)
	//fmt.Printf("relocs:%+v\n",c.relocs)
	for _, target := range relNames {
		relName := c.relSecName[target]
		var buf []byte
		for _, r := range c.relocs[target] {
			tmp := make([]byte, 8)
			binary.LittleEndian.PutUint32(tmp[0:], r.Offset)
			binary.LittleEndian.PutUint32(tmp[4:], r.Info)
			buf = append(buf, tmp...)
		}
		layouts = append(layouts, secLayout32{
			name: relName, data: buf, typ: ef.SHT_REL, flags: 0,
			align: 4, entsize: 8, info: uint32(c.secIndex[target]),
		})
	}

	// 符号表
	var symtab []byte
	for _, s := range c.syms {
		tmp := make([]byte, 16)
		binary.LittleEndian.PutUint32(tmp[0:], s.Name)
		binary.LittleEndian.PutUint32(tmp[4:], s.Value)
		binary.LittleEndian.PutUint32(tmp[8:], s.Size)
		tmp[12] = s.Info
		tmp[13] = s.Other
		binary.LittleEndian.PutUint16(tmp[14:], s.Shndx)
		symtab = append(symtab, tmp...)
	}
	//fmt.Printf("Symtab:%+v\n",symtab)

	// 5. 构造节名字符串表 .shstrtab
	shstrtab := []byte{0}
	shstrOff := map[string]uint32{"": 0}
	for _, l := range layouts {
		shstrOff[l.name] = uint32(len(shstrtab))
		shstrtab = append(shstrtab, []byte(l.name)...)
		shstrtab = append(shstrtab, 0)
	}
	for _, extra := range []string{".symtab", ".strtab", ".shstrtab"} {
		shstrOff[extra] = uint32(len(shstrtab))
		shstrtab = append(shstrtab, []byte(extra)...)
		shstrtab = append(shstrtab, 0)
	}

	// 7. 组装最终节列表（含 .symtab / .strtab / .shstrtab）
	allLayouts := make([]secLayout32, 0, len(layouts)+3)
	allLayouts = append(allLayouts, layouts...)

	// 节名索引偏移需要重新映射（因为 allLayouts 索引变了）
	nameIdx := func(s string) uint32 { return shstrOff[s] }

	allLayouts = append(allLayouts, secLayout32{
		name: ".symtab", data: symtab, typ: ef.SHT_SYMTAB, flags: 0,
		align: 4, entsize: 16, link: uint32(len(layouts) + 2), info: uint32(c.firstGlobal),
	})
	allLayouts = append(allLayouts, secLayout32{
		name: ".strtab", data: c.strtab, typ: ef.SHT_STRTAB, flags: 0, align: 1,
	})
	allLayouts = append(allLayouts, secLayout32{
		name: ".shstrtab", data: shstrtab, typ: ef.SHT_STRTAB, flags: 0, align: 1,
	})

	// 修正重定位节的 sh_link（指向 .symtab，即 layouts 之后第一个节）
	symtabIdx := uint32(len(layouts) + 1)
	for i := range allLayouts {
		if allLayouts[i].typ == ef.SHT_REL {
			allLayouts[i].link = symtabIdx
		}
		//fmt.Printf("Layout %s:%+v\n",allLayouts[i].name,allLayouts[i])
	}

	return a.build(allLayouts,nameIdx)
}

func (a *Elf32Ass) build(allLayouts []secLayout32,nameIdx func(string) uint32)([]byte,error){
	// 1. 计算文件布局
	ehdrSize := 52
	shdrSize := 40
	offset := uint64(ehdrSize)
	type placed struct {
		layout  secLayout32
		off     uint64
	}
	var placedSecs []placed
	for _, l := range allLayouts {
		if l.typ == ef.SHT_NOBITS {
			placedSecs = append(placedSecs, placed{l, offset})
			continue
		}
		pad := (uint64(l.align) - (offset % uint64(l.align))) % uint64(l.align)
		offset += pad
		placedSecs = append(placedSecs, placed{l, offset})
		offset += uint64(len(l.data))
	}
	shoff := offset
	totalSize := shoff + uint64(shdrSize*(len(allLayouts)+1))
	// 2. 写文件
	buf := make([]byte, totalSize)

	// ELF header (52 bytes)
	copy(buf[0:], []byte{0x7f, 'E', 'L', 'F', 1, 1, 1, 0})
	binary.LittleEndian.PutUint16(buf[16:], ef.ET_REL)
	binary.LittleEndian.PutUint16(buf[18:], ef.EM_386)
	binary.LittleEndian.PutUint32(buf[20:], 1)
	binary.LittleEndian.PutUint32(buf[24:], 0)           // e_entry
	binary.LittleEndian.PutUint32(buf[28:], 0)           // e_phoff
	binary.LittleEndian.PutUint32(buf[32:], uint32(shoff)) // e_shoff
	binary.LittleEndian.PutUint32(buf[36:], 0)           // e_flags
	binary.LittleEndian.PutUint16(buf[40:], uint16(ehdrSize))
	binary.LittleEndian.PutUint16(buf[42:], 0) // uint16(shdrSize))
	binary.LittleEndian.PutUint16(buf[44:], 0) // e_phnum
	binary.LittleEndian.PutUint16(buf[46:], uint16(shdrSize))
	binary.LittleEndian.PutUint16(buf[48:], uint16(len(allLayouts)+1))
	binary.LittleEndian.PutUint16(buf[50:], uint16(len(allLayouts))) // e_shstrndx

	// 写各节内容
	for _, p := range placedSecs {
		if p.layout.typ == ef.SHT_NOBITS {
			continue
		}
		copy(buf[p.off:], p.layout.data)
	}

	// 写节头表（索引 0 是 NULL）
	shdr := buf[shoff:]
	for i, p := range placedSecs {
		base := (i + 1) * shdrSize
		binary.LittleEndian.PutUint32(shdr[base+0:], nameIdx(p.layout.name))
		binary.LittleEndian.PutUint32(shdr[base+4:], p.layout.typ)
		binary.LittleEndian.PutUint32(shdr[base+8:], p.layout.flags)
		binary.LittleEndian.PutUint32(shdr[base+12:], 0) // sh_addr = 0
		binary.LittleEndian.PutUint32(shdr[base+16:], uint32(p.off))
		binary.LittleEndian.PutUint32(shdr[base+20:], uint32(len(p.layout.data)))
		binary.LittleEndian.PutUint32(shdr[base+24:], p.layout.link)
		binary.LittleEndian.PutUint32(shdr[base+28:], p.layout.info)
		binary.LittleEndian.PutUint32(shdr[base+32:], p.layout.align)
		binary.LittleEndian.PutUint32(shdr[base+36:], p.layout.entsize)
	}

	return buf, nil
}
