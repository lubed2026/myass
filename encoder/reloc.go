package encoder

import (
	"gitee.com/lubed/myass/ast"
)

// RelocKind 汇编器内部的重定位类型（与 ELF 无关，由下游映射）
type RelocKind int

const (
	RelocAbs8   RelocKind = iota // R_X86_64_8  / R_386_8
	RelocAbs16                   // R_X86_64_16 / R_386_16
	RelocAbs32                   // R_X86_64_32 / R_386_32
	RelocAbs32S                  // R_X86_64_32S（仅 64 位）
	RelocAbs64                   // R_X86_64_64
	RelocPC8                     // R_X86_64_PC8 / R_386_PC8
	RelocPC32                    // R_X86_64_PC32 / R_386_PC32
	RelocPLT32                   // R_X86_64_PLT32 / R_386_PLT32
)

// RelocMode 由调用方设置，决定是否收集重定位
type RelocMode int

const (
	RelocNone  RelocMode = iota // bin / ELF EXEC：直接求值回填
	RelocELF32                  // ET_REL 32 位：字段内隐式 addend
	RelocELF64                  // ET_REL 64 位：显式 addend
	RelocCOFF32
	RelocCOFF64
)

// Reloc 描述指令内一处需要链接器修正的字段
type Reloc struct {
	Offset int    // 相对指令起始的字节偏移
	Sym    string // 符号名
	Kind   RelocKind
	Addend int64 // 用户语义的 addend（不含 -4 的 PC 修正）
	Width  int   // 字段宽度（字节），供 ELF32 Rel 预填
}

// splitSymbolExpr 把表达式拆成 (符号名, 常量偏移)。
// 只有"纯符号"或"符号 ± 常量"可生成重定位；含 $、$$、双边符号的返回 hasSym=false。
func splitSymbolExpr(e ast.Expression) (sym string, addend int64, hasSym bool) {
	switch v := e.(type) {
	case nil:
		return "", 0, false
	case *ast.IdentExpr:
		return v.Name, 0, true
	case *ast.IntLit:
		return "", v.Value, false
	case *ast.SpecialExpr:
		return "", 0, false
	case *ast.UnaryExpr:
		s, a, ok := splitSymbolExpr(v.X)
		if v.Op == "-" {
			return s, -a, ok
		}
		if v.Op == "+" {
			return s, a, ok
		}
	case *ast.BinaryExpr:
		if v.Op != "+" && v.Op != "-" {
			return "", 0, false
		}
		s1, a1, ok1 := splitSymbolExpr(v.L)
		s2, a2, ok2 := splitSymbolExpr(v.R)
		if v.Op == "-" {
			a2 = -a2
		}
		switch {
		case ok1 && !ok2:
			return s1, a1 + a2, true
		case !ok1 && ok2:
			return s2, a1 + a2, true
		}
	}
	return "", 0, false
}

// addReloc 登记一条重定位，字段在调用方已被填充为 0
func (e *Encoder) addReloc(off int, sym string, kind RelocKind, addend int64, width int) {
	e.Relocs = append(e.Relocs, Reloc{
		Offset: off, Sym: sym, Kind: kind, Addend: addend, Width: width,
	})
}

// ---- 立即数重定位类型的判定 ----

// operandWidth 从操作数推断操作数宽度（寄存器 > 显式内存 > 无）
func (e *Encoder) operandWidth() ast.OpSize {
	for _, op := range e.inst.Operands {
		switch t := op.(type) {
		case *ast.RegOperand:
			return ast.BitsToSize(t.Size)
		case *ast.MemOperand:
			if t.Size != 0 {
				return ast.BitsToSize(t.Size * 8)
			}
		}
	}
	return 0
}

// immRelocKind 根据 spec.ImmKind 和操作数宽度决定重定位类型
func (e *Encoder) immRelocKind() RelocKind {
	// 相对跳转
	if e.spec.ImmKind == ast.ImmRel8 {
		return RelocPC8
	}
	if e.spec.ImmKind == ast.ImmRel32 {
		return RelocPC32
	}
	// 累加器短形式：B8+rd id 用 Imm64 时是 Abs64
	if e.spec.ImmKind == ast.Imm64 {
		return RelocAbs64
	}
	// 按操作数宽度推断
	switch e.operandWidth() {
	case ast.Size64:
		return RelocAbs32S // 64 位模式 32 位立即数，符号扩展
	case ast.Size32:
		return RelocAbs32
	case ast.Size16:
		return RelocAbs16
	case ast.Size8:
		return RelocAbs8
	}
	// fallback：按 ImmKind
	switch e.spec.ImmKind {
	case ast.Imm32:
		return RelocAbs32
	case ast.Imm16:
		return RelocAbs16
	}
	return RelocAbs8
}

// immWidth 立即数字段宽度（字节）
func (e *Encoder) immWidth() int {
	switch e.spec.ImmKind {
	case ast.Imm8, ast.Imm8U, ast.ImmRel8:
		return 1
	case ast.Imm16:
		return 2
	case ast.Imm32, ast.ImmRel32:
		return 4
	case ast.Imm64:
		return 8
	}
	switch e.operandWidth() {
	case ast.Size8:
		return 1
	case ast.Size16:
		return 2
	case ast.Size32:
		return 4
	case ast.Size64:
		return 8
	}
	return 0
}