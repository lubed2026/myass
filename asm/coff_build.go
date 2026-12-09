package asm

import (
	"encoding/binary"
	"fmt"
	"gitee.com/lubed/myass/encoder"
)

type coffSym struct {
	name    string
	value   uint32
	section int16 // 1-based；0=UNDEF；-1=ABS
	storage uint8
}

type coffRel struct {
	va      uint32 // 节内偏移
	symIdx  uint32
	relType uint16
}

// coffStringTable 先收集长名字，再统一生成。
type coffStrTab struct {
	data    []byte
	offsets map[string]uint32
}

func newCoffStrTab() *coffStrTab {
	// 前 4 字节留给总长度，稍后回填
	return &coffStrTab{
		data:    []byte{0, 0, 0, 0},
		offsets: map[string]uint32{},
	}
}

// add 把 s 放进字符串表，返回偏移；短名由调用方内联，这里只收长名。
func (st *coffStrTab) add(s string) uint32 {
	if off, ok := st.offsets[s]; ok {
		return off
	}
	off := uint32(len(st.data))
	st.data = append(st.data, []byte(s)...)
	st.data = append(st.data, 0)
	st.offsets[s] = off
	return off
}

// finalize 回填总长（含 4 字节长度字段自身）。
func (st *coffStrTab) finalize() {
	binary.LittleEndian.PutUint32(st.data[0:], uint32(len(st.data)))
}

func (ca *CoffAss) buildCOFF(machine uint16, is64 bool) ([]byte, error) {
	// ---------- 1. 收集节 ----------
	type coffSec struct {
		name  string
		data  []byte
		chars uint32
		isBss bool
		bssSz uint32
	}

	var secs []coffSec
	for _, name := range ca.order {
		sec := ca.sections[name]
		cs := coffSec{name: name, data: sec.Data}
		switch name {
		case ".text":
			cs.chars = IMAGE_SCN_CNT_CODE | IMAGE_SCN_MEM_EXECUTE | IMAGE_SCN_MEM_READ
		case ".data":
			cs.chars = IMAGE_SCN_CNT_INITIALIZED_DATA | IMAGE_SCN_MEM_READ | IMAGE_SCN_MEM_WRITE
		case ".bss":
			cs.chars = IMAGE_SCN_CNT_UNINITIALIZED_DATA | IMAGE_SCN_MEM_READ | IMAGE_SCN_MEM_WRITE
			cs.isBss = true
			cs.bssSz = uint32(len(sec.Data)) // 仅用于 VirtualSize
		default:
			cs.chars = IMAGE_SCN_CNT_INITIALIZED_DATA | IMAGE_SCN_MEM_READ
		}
		secs = append(secs, cs)
	}

	// ---------- 2. 先收集符号（与原逻辑一致） ----------
	var syms []coffSym
	symIndex := map[string]uint32{}

	// 节名静态符号
	for i, cs := range secs {
		syms = append(syms, coffSym{
			name: cs.name, value: 0,
			section: int16(i + 1),
			storage: IMAGE_SYM_CLASS_STATIC,
		})
	}

	for name, s := range ca.symbols {
		if name == "" {
			continue
		}
		if !s.Defined {
			symIndex[name] = uint32(len(syms))
			syms = append(syms, coffSym{name: name, section: 0, storage: IMAGE_SYM_CLASS_EXTERNAL})
			continue
		}
		secIdx := int16(0)
		for i, cs := range secs {
			if cs.name == s.Section {
				secIdx = int16(i + 1)
				break
			}
		}
		if s.Section == ".abs" {
			secIdx = IMAGE_SYM_ABSOLUTE
		}
		storage := uint8(IMAGE_SYM_CLASS_STATIC)
		if ca.isGlobal(name) {
			storage = IMAGE_SYM_CLASS_EXTERNAL
		}
		symIndex[name] = uint32(len(syms))
		syms = append(syms, coffSym{
			name: name, value: uint32(s.Offset),
			section: secIdx, storage: storage,
		})
	}

	// ---------- 3. 收集重定位，先把长节名/长符号名入字符串表 ----------
	type relEntry struct {
		va      uint32
		symIdx  uint32
		relType uint16
	}
	relsBySec := map[string][]relEntry{}

	for secName, raws := range ca.secRelocs {
		for _, r := range raws {
			si, ok := symIndex[r.Sym]
			if !ok {
				ca.errs = append(ca.errs, fmt.Errorf("重定位引用未注册符号 %s", r.Sym))
				continue
			}
			var relType uint16
			if is64 {
				switch r.Kind {
				case encoder.RelocPC32:
					relType = IMAGE_REL_AMD64_REL32 // 4：call / lea [rel]
				case encoder.RelocAbs64:
					relType = IMAGE_REL_AMD64_ADDR64 // 1：64 位绝对指针
				case encoder.RelocAbs32, encoder.RelocAbs32S:
					relType = IMAGE_REL_AMD64_ADDR32 // 2：真·绝对 32 位 VA
				default:
					ca.errs = append(ca.errs, fmt.Errorf("COFF64 不支持重定位类型 %d", r.Kind))
					continue
				}
			} else {
				switch r.Kind {
				case encoder.RelocAbs32, encoder.RelocAbs32S:
					relType = IMAGE_REL_I386_DIR32
				case encoder.RelocPC32:
					relType = IMAGE_REL_I386_REL32
				default:
					ca.errs = append(ca.errs, fmt.Errorf("COFF32 不支持重定位类型 %d", r.Kind))
					continue
				}
			}
			relsBySec[secName] = append(relsBySec[secName], relEntry{
				va: uint32(r.Offset), symIdx: si, relType: relType,
			})
		}
	}

	// ---------- 4. 建立字符串表（节名长名 + 符号长名） ----------
	strtab := newCoffStrTab()
	// 长节名
	for _, cs := range secs {
		if len(cs.name) > 8 {
			strtab.add(cs.name)
		}
	}
	// 长符号名
	for _, s := range syms {
		if len(s.name) > 8 {
			strtab.add(s.name)
		}
	}
	strtab.finalize()

	// ---------- 5. 布局：文件头(20) → 节表(40×N) → 节数据 → 重定位 → 符号表 → 字符串表 ----------
	ehdrSize := uint32(20)
	shdrSize := uint32(40)
	dataStart := ehdrSize + shdrSize*uint32(len(secs))

	type placedSec struct {
		cs     coffSec
		off    uint32 // PointerToRawData
		rawSz  uint32 // SizeOfRawData
		virtSz uint32 // VirtualSize
	}

	// 先只计算每个节的文件偏移和大小，不写
	var placed []placedSec
	off := dataStart
	for _, cs := range secs {
		off = (off + 3) &^ 3 // 4 字节对齐
		ps := placedSec{cs: cs, off: off}
		if cs.isBss {
			ps.virtSz = cs.bssSz
			ps.rawSz = 0
		} else {
			ps.virtSz = uint32(len(cs.data))
			ps.rawSz = uint32(len(cs.data))
			off += ps.rawSz
		}
		placed = append(placed, ps)
	}

	// buf 先扩到节数据末尾（含对齐空隙），文件头+节表区已在 [0,dataStart)
	buf := make([]byte, off)

	// 5a. 写节数据（此时 buf 长度已覆盖所有 p.off+rawSz）
	for _, p := range placed {
		if p.cs.isBss {
			continue
		}
		copy(buf[p.off:], p.cs.data)
	}

	// 5b. 写各节重定位表（按节表顺序），记录偏移
	relOffsets := map[string]uint32{}
	relCount := map[string]uint16{}
	for _, p := range placed {
		rels := relsBySec[p.cs.name]
		if len(rels) == 0 {
			continue
		}
		for len(buf)%4 != 0 {
			buf = append(buf, 0)
		}
		relOffsets[p.cs.name] = uint32(len(buf))
		relCount[p.cs.name] = uint16(len(rels))
		for _, r := range rels {
			tmp := make([]byte, 10)
			binary.LittleEndian.PutUint32(tmp[0:], r.va)
			binary.LittleEndian.PutUint32(tmp[4:], r.symIdx)
			binary.LittleEndian.PutUint16(tmp[8:], r.relType)
			buf = append(buf, tmp...)
		}
	}

	// 5c. 符号表（紧跟重定位，后面紧跟字符串表）
	symtabStart := uint32(len(buf))
	for _, s := range syms {
		tmp := make([]byte, 18)
		if len(s.name) <= 8 {
			copy(tmp[0:], s.name)
		} else {
			strOff := strtab.add(s.name) // 兜底：若漏收也能补上
			binary.LittleEndian.PutUint32(tmp[0:], 0)
			binary.LittleEndian.PutUint32(tmp[4:], strOff)
		}
		binary.LittleEndian.PutUint32(tmp[8:], s.value)
		binary.LittleEndian.PutUint16(tmp[12:], uint16(s.section))
		binary.LittleEndian.PutUint16(tmp[14:], 0) // Type
		tmp[16] = s.storage
		tmp[17] = 0 // NumberOfAuxSymbols
		buf = append(buf, tmp...)
	}

	// 5d. 字符串表紧跟符号表
	buf = append(buf, strtab.data...)

	// ---------- 6. 回填文件头 ----------
	binary.LittleEndian.PutUint16(buf[0:], machine)
	binary.LittleEndian.PutUint16(buf[2:], uint16(len(secs)))
	binary.LittleEndian.PutUint32(buf[4:], 0)  // TimeDateStamp
	binary.LittleEndian.PutUint32(buf[8:], symtabStart)
	binary.LittleEndian.PutUint32(buf[12:], uint32(len(syms)))
	binary.LittleEndian.PutUint16(buf[16:], 0) // SizeOfOptionalHeader（OBJ 为 0）
	binary.LittleEndian.PutUint16(buf[18:], 0) // Characteristics

	// ---------- 7. 回填节表 ----------
	for i, p := range placed {
		base := ehdrSize + uint32(i)*shdrSize

		// 节名：短名内联，长名走字符串表
		if len(p.cs.name) <= 8 {
			copy(buf[base+0:], p.cs.name)
		} else {
			soff := strtab.offsets[p.cs.name]
			binary.LittleEndian.PutUint32(buf[base+0:], 0)
			binary.LittleEndian.PutUint32(buf[4:], soff)
		}

		binary.LittleEndian.PutUint32(buf[base+8:], p.virtSz)  // VirtualSize
		binary.LittleEndian.PutUint32(buf[base+12:], 0)        // VirtualAddress（OBJ=0）
		binary.LittleEndian.PutUint32(buf[base+16:], p.rawSz)  // SizeOfRawData
		binary.LittleEndian.PutUint32(buf[base+20:], p.off)    // PointerToRawData
		if relOff, ok := relOffsets[p.cs.name]; ok {
			binary.LittleEndian.PutUint32(buf[base+24:], relOff)
			binary.LittleEndian.PutUint16(buf[base+32:], relCount[p.cs.name])
		} else {
			binary.LittleEndian.PutUint32(buf[base+24:], 0)
			binary.LittleEndian.PutUint16(buf[base+32:], 0)
		}
		binary.LittleEndian.PutUint32(buf[base+28:], 0) // PointerToLinenumbers
		binary.LittleEndian.PutUint16(buf[base+34:], 0) // NumberOfLinenumbers
		binary.LittleEndian.PutUint32(buf[base+36:], p.cs.chars)
	}

	return buf, nil
}
