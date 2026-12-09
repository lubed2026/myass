package asm

import (
	"gitee.com/lubed/myass/ef"
	"gitee.com/lubed/myass/evaluator"
	"gitee.com/lubed/myass/ast"
	"gitee.com/lubed/myass/encoder"
	"fmt"
)

type Elf32Ass struct {
	ASS
	preCtx32    *elf32Ctx                 // ELF32 预建上下文（含符号表）
	//
	secRelocs map[string][]RawReloc // 按段名分桶
}

func NewElf32Ass() *Elf32Ass {
	return &Elf32Ass{
		ASS:ASS{sections: map[string]*ef.Section{},
			symbols:     map[string]*ef.Symbol{},
			globalSet64: map[string]bool{},
		},
		secRelocs:   map[string][]RawReloc{},
	}
}

func (a *Elf32Ass) newCtx(allowUndef bool) *evaluator.EvalCtx {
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

func (a *Elf32Ass) pass2EL32(stmts []ast.Statement) {
	for _, n := range a.order {
		a.sections[n].Data = nil
	}
	a.switchSection(".text")
	for _, s := range stmts {
		a.pass2EL32Stmt(s)
	}
}

func (a *Elf32Ass) pass2EL32Stmt(s ast.Statement) {
	switch v := s.(type) {
	case *ast.SectionStmt:
		a.switchSection(v.Name)
	case *ast.LabelStmt:
		// 符号已在 pass1 注册
	case *ast.InstrStmt:
		var relocs []ef.Elf32Rel
		ctx := a.newCtx(false)
		ctx.CurrentSection = a.cur.Name
		ctx.RelocSec = a.cur.Name
		ctx.Relocs = &relocs
		ctx.SymIndex = a.preCtx32.symName
		enc := encoder.NewEncoder(v,encoder.RelocELF32,a.bits)
		code, _, err := enc.Encode(ctx)

		if err != nil {
			a.errs = append(a.errs, fmt.Errorf("行%d: %v", v.Line, err))
			code = []byte{0x90}
		}
		instrStart := len(a.cur.Data)
		a.cur.Data = append(a.cur.Data, code...)
		// ★ 只做偏移平移，不做任何 ELF 转换
		for _, r := range enc.Relocs {
			a.secRelocs[a.cur.Name] = append(a.secRelocs[a.cur.Name], RawReloc{
				Offset: instrStart + r.Offset,
				Sym:    r.Sym,
				Kind:   r.Kind,
				Addend: r.Addend,
				Width:  r.Width,
			})
		}
	case *ast.DataStmt:
		a.emitData(v, false)
	case *ast.ResStmt:
		ctx := a.newCtx(false)
		n, _ := evaluator.Eval(v.Count, ctx)
		a.cur.Data = append(a.cur.Data, make([]byte, n*int64(v.Size))...)
	case *ast.TimesStmt:
		ctx := a.newCtx(false)
		n, _ :=  evaluator.Eval(v.Count, ctx)
		for k := int64(0); k < n; k++ {
			a.pass2EL32Stmt(v.Body)
		}
	case *ast.AlignStmt:
		ctx := a.newCtx(false)
		b, err :=  evaluator.Eval(v.Bound, ctx)
		if err != nil || b <= 0 {
			return
		}
		cur := a.cur.Base + int64(len(a.cur.Data))
		pad := (b - cur%b) % b
		a.cur.Data = append(a.cur.Data, make([]byte, pad)...)
	}
}
