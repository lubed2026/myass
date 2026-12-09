package asm

import (
	"fmt"
	"encoding/binary"
)
type secLayout struct {
	name  string
	data  []byte
	addr  uint64
	off   uint64
	size  uint64
	isBss bool
	align uint64
}


// buildELF 将当前 ElfAss 状态编码为 ELF64 可执行文件。
//
// 文件布局：
//
//	[0x00]      ELF64 Header (64)
//	[0x40]      Program Header (56)
//	[0x78]      .text 数据
//	            .data 数据
//	            ...
//	            .shstrtab 数据     （PT_LOAD 之外，不映射）
//	            Section Header 表  （PT_LOAD 之外，不映射）
func (a *ElfAss) buildELF() ([]byte, error) {
	// 1. 定位 _start
	entrySym, ok := a.symbols["_start"]
	if !ok || !entrySym.Defined {
		return nil, fmt.Errorf("ELF 输出需要定义 _start 符号")
	}
	entrySec, ok := a.sections[entrySym.Section]
	if !ok {
		return nil, fmt.Errorf("_start 所在段 %q 不存在", entrySym.Section)
	}
	entry := uint64(entrySec.Base + entrySym.Offset)

	// 2. 收集段元信息（offset 由 layoutSectionsELF 已算出的 Base 反推）
	var secs []secLayout

	fileEnd := int64(headerSize)
	for _, name := range a.order {
		sec := a.sections[name]
		relOff := sec.Base - elfBase
		if name == ".bss" {
			secs = append(secs, secLayout{
				name: name, addr: uint64(sec.Base),
				off:  uint64(relOff), size: uint64(len(sec.Data)),
				isBss: true, align: 8,
			})
			continue
		}
		secs = append(secs, secLayout{
			name: name, data: sec.Data,
			addr: uint64(sec.Base), off: uint64(relOff),
			size: uint64(len(sec.Data)), align: 4,
		})
		if end := relOff + int64(len(sec.Data)); end > fileEnd {
			fileEnd = end
		}
	}

	return a.build(fileEnd,entry,secs)
}

func (a *ElfAss) build(fileEnd int64,entry uint64,secs []secLayout)([]byte, error){
	// 1. 内存末尾（含 .bss）
	memEnd := fileEnd
	for _, s := range secs {
		if end := int64(s.off) + int64(s.size); end > memEnd {
			memEnd = end
		}
	}
	// 2. 构造 .shstrtab
	shstrtab := []byte{0}
	shstrOff := map[string]uint32{"": 0}
	for _, s := range secs {
		shstrOff[s.name] = uint32(len(shstrtab))
		shstrtab = append(shstrtab, []byte(s.name)...)
		shstrtab = append(shstrtab, 0)
	}
	shstrOff[".shstrtab"] = uint32(len(shstrtab))
	shstrtab = append(shstrtab, []byte(".shstrtab")...)
	shstrtab = append(shstrtab, 0)
	// 3. 追加区布局：shstrtab → 8 字节对齐 → 节头表
	shstrtabOff := fileEnd
	shdrOff := fileEnd + int64(len(shstrtab))
	for shdrOff%8 != 0 {
		shdrOff++
	}
	shdrCount := 1 + len(secs) + 1 // NULL + 各段 + .shstrtab
	totalSize := shdrOff + int64(shdrSize64*shdrCount)
	buf := make([]byte, totalSize)
	// 4. ELF64 Header
	copy(buf[0:], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1, 0})
	binary.LittleEndian.PutUint16(buf[16:], 2)    // ET_EXEC
	binary.LittleEndian.PutUint16(buf[18:], 0x3e) // EM_X86_64
	binary.LittleEndian.PutUint32(buf[20:], 1)
	binary.LittleEndian.PutUint64(buf[24:], entry)
	binary.LittleEndian.PutUint64(buf[32:], ehdrSize)          // e_phoff
	binary.LittleEndian.PutUint64(buf[40:], uint64(shdrOff))   // e_shoff ★
	binary.LittleEndian.PutUint32(buf[48:], 0)
	binary.LittleEndian.PutUint16(buf[52:], ehdrSize)
	binary.LittleEndian.PutUint16(buf[54:], phdrSize)
	binary.LittleEndian.PutUint16(buf[56:], 1)                  // e_phnum
	binary.LittleEndian.PutUint16(buf[58:], shdrSize64)         // e_shentsize ★
	binary.LittleEndian.PutUint16(buf[60:], uint16(shdrCount))  // e_shnum ★
	binary.LittleEndian.PutUint16(buf[62:], uint16(len(secs)+1)) // e_shstrndx ★

	// 5. 唯一的 PT_LOAD：只覆盖段数据，不含 shstrtab / 节头表
	ph := buf[ehdrSize:]
	binary.LittleEndian.PutUint32(ph[0:], 1)                     // PT_LOAD
	binary.LittleEndian.PutUint32(ph[4:], 7)                     // PF_R|W|X
	binary.LittleEndian.PutUint64(ph[8:], 0)                     // p_offset
	binary.LittleEndian.PutUint64(ph[16:], elfBase)              // p_vaddr
	binary.LittleEndian.PutUint64(ph[24:], elfBase)              // p_paddr
	binary.LittleEndian.PutUint64(ph[32:], uint64(fileEnd))      // p_filesz
	binary.LittleEndian.PutUint64(ph[40:], uint64(memEnd))       // p_memsz
	binary.LittleEndian.PutUint64(ph[48:], pageSize)             // p_align

	// 6. 各段数据
	for _, s := range secs {
		if s.isBss {
			continue
		}
		copy(buf[s.off:], s.data)
	}

	// 7. .shstrtab
	copy(buf[shstrtabOff:], shstrtab)

	// 8. 节头表
	shdrs := buf[shdrOff:]
	writeShdr := func(idx int, shname, shtype uint32, flags, addr, off, size uint64,
		link, info uint32, align, entsize uint64) {
		base := idx * shdrSize64
		binary.LittleEndian.PutUint32(shdrs[base+0:], shname)
		binary.LittleEndian.PutUint32(shdrs[base+4:], shtype)
		binary.LittleEndian.PutUint64(shdrs[base+8:], flags)
		binary.LittleEndian.PutUint64(shdrs[base+16:], addr)
		binary.LittleEndian.PutUint64(shdrs[base+24:], off)
		binary.LittleEndian.PutUint64(shdrs[base+32:], size)
		binary.LittleEndian.PutUint32(shdrs[base+40:], link)
		binary.LittleEndian.PutUint32(shdrs[base+44:], info)
		binary.LittleEndian.PutUint64(shdrs[base+48:], align)
		binary.LittleEndian.PutUint64(shdrs[base+56:], entsize)
	}

	// NULL 节头
	writeShdr(0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)

	// 各段
	for i, s := range secs {
		var shtype uint32
		var flags uint64
		switch s.name {
		case ".text":
			shtype = 1         // SHT_PROGBITS
			flags = 0x2 | 0x4  // SHF_ALLOC | SHF_EXECINSTR
		case ".data":
			shtype = 1
			flags = 0x2 | 0x1  // SHF_ALLOC | SHF_WRITE
		case ".bss":
			shtype = 8         // SHT_NOBITS
			flags = 0x2 | 0x1
		default:
			shtype = 1
			flags = 0x2
		}
		writeShdr(i+1, shstrOff[s.name], shtype, flags, s.addr, s.off, s.size, 0, 0, s.align, 0)
	}

	// .shstrtab
	writeShdr(len(secs)+1, shstrOff[".shstrtab"], 3, 0, 0,
		uint64(shstrtabOff), uint64(len(shstrtab)), 0, 0, 1, 0)

	return buf, nil
}

