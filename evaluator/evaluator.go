package evaluator

import (
	"gitee.com/lubed/myass/ast"
	"fmt"
)

func Eval(e ast.Expression, ctx *EvalCtx) (int64, error) {
	switch v := e.(type) {
	case nil:
		return 0, nil
	case *ast.IntLit:
		return v.Value, nil
	case *ast.CharLit:
		return v.Value, nil
	case *ast.SpecialExpr:
		if v.Kind == 2 {
			return ctx.SecBase, nil
		}
		return ctx.PC, nil
	case *ast.IdentExpr:
		//// ELF32 ET_REL：符号引用返回 0，生成 R_386_32
		//if ctx.Relocs != nil {
		//	symIdx := ctx.SymIndex[v.Name]
		//	*ctx.Relocs = append(*ctx.Relocs, ef.Elf32Rel{
		//		Offset: uint32(ctx.PC),
		//		Info:   (symIdx << 8) | ef.R_386_32,
		//	})
		//	return 0, nil
		//}
		//// ELF64 ET_REL：符号引用返回 0，生成 Rela
		//if ctx.Relocs64 != nil {
		//	symIdx := ctx.SymIndex64[v.Name]
		//	typ := ctx.RelocType64
		//	if typ == 0 {
		//		typ = ef.R_X86_64_32_64
		//	}
		//	*ctx.Relocs64 = append(*ctx.Relocs64, ef.Elf64Rela{
		//		Offset: uint64(ctx.PC),
		//		Info:   (uint64(symIdx) << 32) | uint64(typ),
		//		Addend: 0,
		//	})
		//	return 0, nil
		//}
		// 正常路径（bin / elf exec）
		if sym, ok := ctx.Symbols[v.Name]; ok && sym.Defined {
			var base int64
			if ctx.Sections != nil {
				if s, ok := ctx.Sections[sym.Section]; ok {
					base = s.Base  // .abs 不在 Sections 里，base = 0
				}
			}
			return sym.Offset + base, nil  // 返回 sym.Offset，即 len2 的值
		}
		if ctx.AllowUndef {
			return 0, nil
		}
		// ET_REL 中：符号由 extern 声明但地址未定，返回 0 交给重定位
		if ctx.Relocs != nil || ctx.Relocs64 != nil {
			return 0, nil
		}
		return 0, fmt.Errorf("未定义符号 %s", v.Name)
	case *ast.UnaryExpr:
		x, err := Eval(v.X, ctx)
		if err != nil {
			return 0, err
		}
		switch v.Op {
		case "-":
			return -x, nil
		case "~":
			return ^x, nil
		case "+":
			return x, nil
		}
	case *ast.BinaryExpr:
		l, err := Eval(v.L, ctx)
		if err != nil {
			return 0, err
		}
		r, err := Eval(v.R, ctx)
		if err != nil {
			return 0, err
		}
		switch v.Op {
		case "+":
			return l + r, nil
		case "-":
			return l - r, nil
		case "*":
			return l * r, nil
		case "/":
			if r == 0 {
				return 0, fmt.Errorf("除零")
			}
			return l / r, nil
		case "%":
			if r == 0 {
				return 0, fmt.Errorf("除零")
			}
			return l % r, nil
		case "<<":
			return l << uint(r), nil
		case ">>":
			return l >> uint(r), nil
		case "&":
			return l & r, nil
		case "|":
			return l | r, nil
		case "^":
			return l ^ r, nil
		}
	}
	return 0, fmt.Errorf("无法求值")
}

