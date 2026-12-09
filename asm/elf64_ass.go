package asm

import (
	"gitee.com/lubed/myass/ef"
	"gitee.com/lubed/myass/evaluator"
	"gitee.com/lubed/myass/ast"
	"gitee.com/lubed/myass/encoder"
	"fmt"
)

type Elf64Ass struct {
	ASS
	relocs64    map[string][]ef.Elf64Rela // ELF64 重定位
	preCtx64    *elf64Ctx                 // ELF64 预建上下文
	//
	secRelocs map[string][]RawReloc // 按段名分桶
}

func NewElf64Ass() *Elf64Ass {
	return &Elf64Ass{
		ASS:ASS{sections: map[string]*ef.Section{},
			symbols:     map[string]*ef.Symbol{},
			globalSet64: map[string]bool{},
		},
		relocs64:    map[string][]ef.Elf64Rela{},
		secRelocs:   map[string][]RawReloc{},
	}
}

func (a *Elf64Ass) newCtx(allowUndef bool) *evaluator.EvalCtx {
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

func (a *Elf64Ass) pass2EL64(stmts []ast.Statement) {
	for _, n := range a.order {
		a.sections[n].Data = nil
	}
	a.switchSection(".text")
	for _, s := range stmts {
		a.pass2EL64Stmt(s) // ★ 统一走 pass2EL64Stmt
	}
}

func (a *Elf64Ass) pass2EL64Stmt(s ast.Statement) {
	switch v := s.(type) {
	case *ast.SectionStmt:
		a.switchSection(v.Name)
	case *ast.LabelStmt:
	case *ast.InstrStmt:
		// 注意：relocs 是局部切片，避免对 map 索引取地址
		var relocs []ef.Elf64Rela
		ctx := a.newCtx(false)
		ctx.CurrentSection=a.cur.Name
		ctx.Relocs64 = &relocs
		ctx.SymIndex64 = a.preCtx64.symName
		ctx.RelocType64 = ef.R_X86_64_32_64
		//code, err := a.encodeInstr(v, ctx)
		enc := encoder.NewEncoder(v,encoder.RelocELF64,a.bits)
		code,_,err := enc.Encode(ctx)
		if err != nil {
			a.errs = append(a.errs, fmt.Errorf("行%d: %v", v.Line, err))
			code = []byte{0x90}
		}
		instrStart := len(a.cur.Data)
		a.cur.Data = append(a.cur.Data, code...)
		// ★ 关键：enc.Relocs → a.relocs64
		for _, r := range enc.Relocs {
			symIdx := uint32(0)
			if a.preCtx64 != nil {
				symIdx = a.preCtx64.symName[r.Sym]
			}
			var elfType uint32
			var addend int64
			switch r.Kind {
			case encoder.RelocAbs8:   elfType = 14  // R_X86_64_8
			case encoder.RelocAbs16:  elfType = 12  // R_X86_64_16
			case encoder.RelocAbs32:  elfType = 10  // R_X86_64_32
			case encoder.RelocAbs32S: elfType = 11  // R_X86_64_32S
			case encoder.RelocAbs64:  elfType = 1   // R_X86_64_64
			case encoder.RelocPC8:    elfType = 15; addend = -4 + r.Addend
			case encoder.RelocPC32:   elfType = 2;  addend = -4 + r.Addend
			default:
				a.errs = append(a.errs, fmt.Errorf("未知重定位类型 %d", r.Kind))
				continue
			}
			// 非 PC 类型：addend 直接用用户值
			if r.Kind != encoder.RelocPC8 && r.Kind != encoder.RelocPC32 {
				addend = r.Addend
			}
			a.relocs64[a.cur.Name] = append(a.relocs64[a.cur.Name], ef.Elf64Rela{
				Offset: uint64(instrStart + r.Offset),
				Info:   (uint64(symIdx) << 32) | uint64(elfType),
				Addend: addend,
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
		n, _ := evaluator.Eval(v.Count, ctx)
		for k := int64(0); k < n; k++ {
			a.pass2EL64Stmt(v.Body)
		}
	case *ast.AlignStmt:
		ctx := a.newCtx(false)
		b, err := evaluator.Eval(v.Bound, ctx)
		if err != nil || b <= 0 {
			return
		}
		cur := a.cur.Base + int64(len(a.cur.Data))
		pad := (b - cur%b) % b
		a.cur.Data = append(a.cur.Data, make([]byte, pad)...)
	}
}

func (a *Elf64Ass) buildSymIndex64() map[string]uint32 {
	m := map[string]uint32{}
	for name := range a.symbols {
		m[name] = 0 // 实际索引在 buildELF64 中分配，此处只占位
	}
	return m
}