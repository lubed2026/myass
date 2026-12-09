package asm

import (
	"fmt"
	"gitee.com/lubed/myass/ef"
	"encoding/binary"
	"sort"
)
type secLayout64 struct {
	name    string
	data    []byte
	typ     uint32
	flags   uint32
	align   uint64
	entsize uint64
	link    uint32
	info    uint32
	size    uint64 // 内存大小（.bss 用）
}
// ============================================================
// 构建 ELF64 ET_REL
// ============================================================

func (a *Elf64Ass) buildELF64() ([]byte, error) {
	c := a.preCtx64
	if c == nil {
		return nil, fmt.Errorf("内部错误：preCtx64 未初始化")
	}

	// 填充节数据与属性
	for _, name := range a.order {
		sec := a.sections[name]
		c.secData[name] = sec.Data
		c.secSize[name] = uint64(len(sec.Data))
		switch name {
		case ".text":
			c.secType[name] = ef.SHT_PROGBITS64
			c.secFlags[name] = ef.SHF_ALLOC64 | ef.SHF_EXECINSTR64
			c.secAlign[name] = 16
		case ".data":
			c.secType[name] = ef.SHT_PROGBITS64
			c.secFlags[name] = ef.SHF_ALLOC64 | ef.SHF_WRITE64
			c.secAlign[name] = 8
		case ".bss":
			c.secType[name] = ef.SHT_NOBITS64
			c.secFlags[name] = ef.SHF_ALLOC64 | ef.SHF_WRITE64
			c.secAlign[name] = 8
		default:
			c.secType[name] = ef.SHT_PROGBITS64
			c.secFlags[name] = ef.SHF_ALLOC64
			c.secAlign[name] = 1
		}
	}

	// 同步重定位
	c.relocs = a.relocs64
	for secName := range c.relocs {
		c.relSecName[secName] = ".rela" + secName
	}

	// 4. 序列化符号表
	for _, s := range c.syms {
		tmp := make([]byte, 24)
		binary.LittleEndian.PutUint32(tmp[0:], s.Name)
		tmp[4] = s.Info
		tmp[5] = s.Other
		binary.LittleEndian.PutUint16(tmp[6:], s.Shndx)
		binary.LittleEndian.PutUint64(tmp[8:], s.Value)
		binary.LittleEndian.PutUint64(tmp[16:], s.Size)
		c.symtab = append(c.symtab, tmp...)
	}

	// 5. 序列化 Rela 节
	relaData := map[string][]byte{}
	relaNames := make([]string, 0, len(c.relSecName))
	for target := range c.relSecName {
		relaNames = append(relaNames, target)
	}
	sort.Strings(relaNames)
	for _, target := range relaNames {
		relName := c.relSecName[target]
		var buf []byte
		for _, r := range c.relocs[target] {
			tmp := make([]byte, 24)
			binary.LittleEndian.PutUint64(tmp[0:], r.Offset)
			binary.LittleEndian.PutUint64(tmp[8:], r.Info)
			binary.LittleEndian.PutUint64(tmp[16:], uint64(r.Addend))
			buf = append(buf, tmp...)
		}
		relaData[relName] = buf
	}

	// 6. 构造节名字符串表 .shstrtab
	allSecNames := []string{}
	allSecNames = append(allSecNames, c.secNames[1:]...)
	allSecNames = append(allSecNames, relaNames...)
	allSecNames = append(allSecNames, ".symtab", ".strtab", ".shstrtab")

	shstrtab := []byte{0}
	shstrOff := map[string]uint32{"": 0}
	for _, n := range allSecNames {
		shstrOff[n] = uint32(len(shstrtab))
		shstrtab = append(shstrtab, []byte(n)...)
		shstrtab = append(shstrtab, 0)
	}

	// 8. 布局：计算每个节在文件中的偏移

	var layouts []secLayout64

	for _, name := range c.secNames[1:] {
		layouts = append(layouts, secLayout64{
			name: name, data: c.secData[name], typ: c.secType[name],
			flags: c.secFlags[name], align: uint64(c.secAlign[name]),
			size: c.secSize[name],
		})
	}
	for _, target := range relaNames {
		relName := c.relSecName[target]
		layouts = append(layouts, secLayout64{
			name: relName, data: relaData[relName], typ: ef.SHT_RELA64,
			flags: 0, align: 8, entsize: 24,
			info: uint32(c.secIndex[target]),
			size: uint64(len(relaData[relName])),
		})
	}
	// .symtab / .strtab / .shstrtab
	symtabIdx := uint32(len(layouts) + 1)
	layouts = append(layouts, secLayout64{
		name: ".symtab", data: c.symtab, typ: ef.SHT_SYMTAB64,
		align: 8, entsize: 24, link: uint32(len(layouts) + 2), info: uint32(c.firstGlobal),
		size: uint64(len(c.symtab)),
	})
	layouts = append(layouts, secLayout64{
		name: ".strtab", data: c.strtab, typ: ef.SHT_STRTAB64, align: 1, size: uint64(len(c.strtab)),
	})
	layouts = append(layouts, secLayout64{
		name: ".shstrtab", data: shstrtab, typ: ef.SHT_STRTAB64, align: 1,size: uint64(len(shstrtab)),
	})

	// 修正 Rela 的 sh_link → .symtab
	for i := range layouts {
		if layouts[i].typ == ef.SHT_RELA64 {
			layouts[i].link = symtabIdx
		}
	}

	return a.build(layouts,shstrOff)
}

func (a *Elf64Ass) build(layouts []secLayout64,shstrOff map[string]uint32)([]byte,error){
	// 1. 计算文件偏移
	ehdrSize := uint64(64)
	shdrSize := uint64(64)
	offset := ehdrSize
	type placed struct {
		layout secLayout64
		off    uint64
	}
	var placedSecs []placed
	for _, l := range layouts {
		if l.typ == ef.SHT_NOBITS64 {
			placedSecs = append(placedSecs, placed{l, offset})
			continue
		}
		pad := (l.align - (offset % l.align)) % l.align
		offset += pad
		placedSecs = append(placedSecs, placed{l, offset})
		offset += uint64(len(l.data))
	}
	shoff := offset
	totalSize := shoff + shdrSize*uint64(len(layouts)+1)

	// 2. 写文件
	buf := make([]byte, totalSize)

	// ELF64 header
	copy(buf[0:], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1, 0})
	binary.LittleEndian.PutUint16(buf[16:], ef.ET_REL64)
	binary.LittleEndian.PutUint16(buf[18:], ef.EM_X86_64)
	binary.LittleEndian.PutUint32(buf[20:], 1)
	binary.LittleEndian.PutUint64(buf[24:], 0)          // e_entry
	binary.LittleEndian.PutUint64(buf[32:], 0)          // e_phoff
	binary.LittleEndian.PutUint64(buf[40:], shoff)      // e_shoff
	binary.LittleEndian.PutUint32(buf[48:], 0)          // e_flags
	binary.LittleEndian.PutUint16(buf[52:], uint16(shdrSize))
	binary.LittleEndian.PutUint16(buf[54:], 0)
	binary.LittleEndian.PutUint16(buf[56:], 0)          // e_phnum
	binary.LittleEndian.PutUint16(buf[58:], uint16(ehdrSize))
	binary.LittleEndian.PutUint16(buf[60:], uint16(len(layouts)+1))
	binary.LittleEndian.PutUint16(buf[62:], uint16(len(layouts))) // e_shstrndx


	// 节内容
	for _, p := range placedSecs {
		if p.layout.typ == ef.SHT_NOBITS64 {
			continue
		}
		copy(buf[p.off:], p.layout.data)
	}

	// 节头表
	shdr := buf[shoff:]
	for i, p := range placedSecs {
		base := (i + 1) * int(shdrSize)
		binary.LittleEndian.PutUint32(shdr[base+0:], shstrOff[p.layout.name])
		binary.LittleEndian.PutUint32(shdr[base+4:], p.layout.typ)
		binary.LittleEndian.PutUint64(shdr[base+8:], uint64(p.layout.flags))
		binary.LittleEndian.PutUint64(shdr[base+16:], 0) // sh_addr
		binary.LittleEndian.PutUint64(shdr[base+24:], p.off)
		binary.LittleEndian.PutUint64(shdr[base+32:], p.layout.size)
		binary.LittleEndian.PutUint32(shdr[base+40:], p.layout.link)
		binary.LittleEndian.PutUint32(shdr[base+44:], p.layout.info)
		binary.LittleEndian.PutUint64(shdr[base+48:], p.layout.align)
		binary.LittleEndian.PutUint64(shdr[base+56:], p.layout.entsize)
	}

	return buf, nil
}
