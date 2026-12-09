package asm

import (
	"gitee.com/lubed/myass/ef"
	"gitee.com/lubed/myass/evaluator"
	"gitee.com/lubed/myass/ast"
	"gitee.com/lubed/myass/encoder"
	"fmt"
)

type CoffAss struct {
	ASS
	secRelocs map[string][]RawReloc // 按段名分桶
}

func NewCoffAss() *CoffAss {
	return &CoffAss{
		ASS:ASS{sections: map[string]*ef.Section{},
			symbols:     map[string]*ef.Symbol{},
			globalSet64: map[string]bool{},
		},
		secRelocs:   map[string][]RawReloc{},
	}
}

func (a *CoffAss) newCtx(allowUndef bool) *evaluator.EvalCtx {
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

// pass2Reloc 格式无关的第二遍：编码指令，把重定位收集到 ca.secRelocs。
func (ca *CoffAss) pass2Reloc(stmts []ast.Statement, mode encoder.RelocMode) {
	for _, n := range ca.order {
		ca.sections[n].Data = nil
	}
	ca.switchSection(".text")
	for _, s := range stmts {
		ca.pass2RelocStmt(s, mode)
	}
}

func (ca *CoffAss) pass2RelocStmt(s ast.Statement, mode encoder.RelocMode) {
	switch v := s.(type) {
	case *ast.SectionStmt:
		ca.switchSection(v.Name)

	case *ast.LabelStmt:
		// 符号已在 pass1 注册

	case *ast.InstrStmt:
		ctx := ca.newCtx(false)
		ctx.CurrentSection = ca.cur.Name // ★ 同段跳转判断依赖它
		enc := encoder.NewEncoder(v, mode, ca.bits)
		code, _, err := enc.Encode(ctx)
		if err != nil {
			ca.errs = append(ca.errs, fmt.Errorf("行%d: %v", v.Line, err))
			code = []byte{0x90}
		}
		instrStart := len(ca.cur.Data)
		ca.cur.Data = append(ca.cur.Data, code...)

		// ★ 只收集 RawReloc，不生成 Elf64Rela
		for _, r := range enc.Relocs {
			ca.secRelocs[ca.cur.Name] = append(ca.secRelocs[ca.cur.Name], RawReloc{
				Offset: instrStart + r.Offset,
				Sym:    r.Sym,
				Kind:   r.Kind,
				Addend: r.Addend,
				Width:  r.Width,
			})
		}

	case *ast.DataStmt:
		ca.emitData(v, false)

	case *ast.ResStmt:
		n, _ := evaluator.Eval(v.Count, ca.newCtx(false))
		ca.cur.Data = append(ca.cur.Data, make([]byte, n*int64(v.Size))...)

	case *ast.TimesStmt:
		n, _ := evaluator.Eval(v.Count, ca.newCtx(false))
		for k := int64(0); k < n; k++ {
			ca.pass2RelocStmt(v.Body, mode)
		}

	case *ast.AlignStmt:
		b, err := evaluator.Eval(v.Bound, ca.newCtx(false))
		if err != nil || b <= 0 {
			return
		}
		cur := ca.cur.Base + int64(len(ca.cur.Data))
		pad := (b - cur%b) % b
		ca.cur.Data = append(ca.cur.Data, make([]byte, pad)...)
	}
}
