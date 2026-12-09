package asm

import (
	"gitee.com/lubed/myass/ef"
	"gitee.com/lubed/myass/evaluator"
	"gitee.com/lubed/myass/ast"
	"encoding/binary"
)

type ASS struct {
	sections    map[string]*ef.Section
	order       []string
	symbols     map[string]*ef.Symbol
	cur         *ef.Section
	errs        []error
	globalSet64 map[string]bool // global 指令声明的符号
	evalCtx     evaluator.EvalCtx
	bits        int // 16 / 32 / 64，当前 BITS 状态
}

func (a *ASS) newCtx(allowUndef bool) *evaluator.EvalCtx {
	c := &a.evalCtx
	c.PC = a.cur.Base + int64(len(a.cur.Data))
	c.SecBase = a.cur.Base
	c.Sections = a.sections
	c.Symbols = a.symbols
	c.AllowUndef = allowUndef
	c.RelocSec = ""
	c.Relocs = nil
	c.SymIndex = nil
	c.RelocSec64 = ""
	c.Relocs64 = nil
	c.SymIndex64 = nil
	c.RelocType64 = 0
	return c
}

func (a *ASS) emitData(v *ast.DataStmt, allowUndef bool) {
	for _, item := range v.Items {
		if item.Str != "" {
			a.cur.Data = append(a.cur.Data, []byte(item.Str)...)
			continue
		}
		val, _ := evaluator.Eval(item.Expr, a.newCtx(allowUndef))
		switch v.Size {
		case 1:
			a.cur.Data = append(a.cur.Data, byte(val))
		case 2:
			a.cur.Data = append(a.cur.Data, le16(uint16(val))...)
		case 4:
			a.cur.Data = append(a.cur.Data, le32(uint32(val))...)
		case 8:
			a.cur.Data = append(a.cur.Data, le64(uint64(val))...)
		}
	}
}

func (a *ASS) isGlobal(n string)bool{
	if r,ok:=a.globalSet64[n];ok{
		return r
	}
	return false
}

// layoutSections 段基址从 0 累加，不参与绝对编码。
func (a *ASS) layoutSections() {
	//var off int64
	//for _, name := range a.order {
	//	a.sections[name].Base = off
	//	off += int64(len(a.sections[name].Data))
	//}
	var off int64
	// 先布局非 .bss 段
	for _, n := range a.order {
		if n == ".bss" {
			continue
		}
		a.sections[n].Base = off
		off += int64(len(a.sections[n].Data))
	}
	// .bss 放在最后（不占文件空间，但地址连续）
	for _, n := range a.order {
		if n == ".bss" {
			a.sections[n].Base = off
		}
	}
}

func (a *ASS) switchSection(name string) {
	if s, ok := a.sections[name]; ok {
		a.cur = s
		return
	}
	s := &ef.Section{Name: name}
	a.sections[name] = s
	a.order = append(a.order, name)
	a.cur = s
}

func le16(v uint16) []byte { b := make([]byte, 2); binary.LittleEndian.PutUint16(b, v); return b }
func le32(v uint32) []byte { b := make([]byte, 4); binary.LittleEndian.PutUint32(b, v); return b }
func le64(v uint64) []byte { b := make([]byte, 8); binary.LittleEndian.PutUint64(b, v); return b }