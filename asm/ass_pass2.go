package asm

import (
	"gitee.com/lubed/myass/ast"
	"gitee.com/lubed/myass/encoder"
	"fmt"
	"gitee.com/lubed/myass/evaluator"
)

func (a *ASS) pass2(stmts []ast.Statement) {
	for _, n := range a.order {
		a.sections[n].Data = nil
	}
	a.switchSection(".text")
	for _, s := range stmts {
		a.pass2Stmt(s)
	}
}

func (a *ASS) pass2Stmt(s ast.Statement) {
	switch v := s.(type) {
	case *ast.SectionStmt:
		a.switchSection(v.Name)
	case *ast.LabelStmt:
	case *ast.EquStmt:
	// 已在 pass1 注册
	case *ast.InstrStmt:
		ctx := a.newCtx(false)
		//code, err := a.encodeInstr(v, ctx)
		enc := encoder.NewEncoder(v,encoder.RelocNone,a.bits)
		code, _, err := enc.Encode(ctx)

		if err != nil {
			a.errs = append(a.errs, fmt.Errorf("行%d: %v", v.Line, err))
			code = []byte{0x90}
		}
		a.cur.Data = append(a.cur.Data, code...)
	case *ast.DataStmt:
		a.emitData(v, false)
	case *ast.ResStmt:
		n, _ := evaluator.Eval(v.Count, a.newCtx(false))
		a.cur.Data = append(a.cur.Data, make([]byte, n*int64(v.Size))...)
	case *ast.TimesStmt:
		n, _ := evaluator.Eval(v.Count, a.newCtx(false))
		for k := int64(0); k < n; k++ {
			a.pass2Stmt(v.Body)
		}
	case *ast.AlignStmt:
		b, err := evaluator.Eval(v.Bound, a.newCtx(false))
		if err != nil || b <= 0 {
			return
		}
		cur := a.cur.Base + int64(len(a.cur.Data))
		pad := (b - cur%b) % b
		a.cur.Data = append(a.cur.Data, make([]byte, pad)...)
	}
}