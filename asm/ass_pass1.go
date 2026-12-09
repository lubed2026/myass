package asm

import (
	"gitee.com/lubed/myass/ast"
	"gitee.com/lubed/myass/ef"
	"fmt"
	"gitee.com/lubed/myass/encoder"
	"gitee.com/lubed/myass/evaluator"
)

func (a *ASS) pass1(stmts []ast.Statement) {
	a.switchSection(".text")
	for _, s := range stmts {
		a.pass1Stmt(s)
	}
	//fmt.Printf("global ass:%+v\n",a.globalSet64)
}

func (a *ASS) pass1Stmt(s ast.Statement) {
	switch v := s.(type) {
	case *ast.SectionStmt:
		a.switchSection(v.Name)
	case *ast.LabelStmt:
		a.symbols[v.Name] = &ef.Symbol{Name: v.Name, Section: a.cur.Name, Offset: int64(len(a.cur.Data)), Defined: true}
	case *ast.InstrStmt:
		ctx := a.newCtx(true)
		//code, err := a.encodeInstr(v, ctx)
		enc := encoder.NewEncoder(v,encoder.RelocNone,a.bits)
		code, _, err := enc.Encode(ctx)
		if err != nil {
			a.errs = append(a.errs, fmt.Errorf("行%d: %v", v.Line, err))
			code = []byte{0x90}
		}
		a.cur.Data = append(a.cur.Data, code...)
	case *ast.DataStmt:
		a.emitData(v, true)
	case *ast.ResStmt:
		n, _ := evaluator.Eval(v.Count, a.newCtx(true))
		a.cur.Data = append(a.cur.Data, make([]byte, n*int64(v.Size))...)
	case *ast.TimesStmt:
		n, _ := evaluator.Eval(v.Count, a.newCtx(true))
		for k := int64(0); k < n; k++ {
			a.pass1Stmt(v.Body)
		}
	case *ast.EquStmt:
		ctx := a.newCtx(true)
		val, err := evaluator.Eval(v.Value, ctx)
		if err != nil {
			a.errs = append(a.errs, fmt.Errorf("行%d: equ %s: %v", v.Line, v.Name, err))
			val = 0
		}
		a.symbols[v.Name] = &ef.Symbol{Name: v.Name, Section: ".abs", Offset: val, Defined: true}
	case *ast.AlignStmt:
		b, err := evaluator.Eval(v.Bound, a.newCtx(true))
		if err != nil || b <= 0 {
			return
		}
		cur := a.cur.Base + int64(len(a.cur.Data))
		pad := (b - cur%b) % b
		a.cur.Data = append(a.cur.Data, make([]byte, pad)...)
	case *ast.ExternStmt:
		for _, n := range v.Names {
			if _, ok := a.symbols[n]; !ok {
				a.symbols[n] = &ef.Symbol{Name: n, Defined: false}
			}
		}
	case *ast.GlobalStmt:
		for _, n := range v.Names {
			a.globalSet64[n] = true
		}
	}
}