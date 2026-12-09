package encoder

import (
	"gitee.com/lubed/myass/ast"
	"gitee.com/lubed/myass/parser"
)

// 完整寄存器号：rax=0 ... rdi=7, r8=8 ... r15=15
// 高8位 ah/ch/dh/bh：Code=4,5,6,7（与 REX 互斥）
// 低8扩展 spl/bpl/sil/dil：Code=4,5,6,7（必须 REX）

func isExtendedReg(code int) bool {
	return code >= 8 && code <= 15
}

// ah/ch/dh/bh：无 REX 时的高字节，带 REX 非法
func isHigh8BitReg(name string) bool {
	return name == "ah" || name == "ch" || name == "dh" || name == "bh"
}

// spl/bpl/sil/dil：必须 REX 才能寻址
func isLow8ExtReg(name string) bool {
	return name == "spl" || name == "bpl" || name == "sil" || name == "dil"
}

func EncodeREX(opSpec *ast.InstSpec, op0, op1 ast.Operand, operandSize ast.OpSize) (needRex bool, rexByte byte) {
	rex := byte(0x40)
	needRex = false

	if opSpec.NoREX {
		return false, 0
	}

	// ---------- 步骤1：REX.W (bit3) ----------
	if operandSize == ast.Size64 && opSpec.NeedsREXW {
		rex |= 1 << 3
		needRex = true
	}

	// 收集所有出现过的寄存器名，供 8bit 冲突校验
	var regNames []string

	// ---------- 步骤2.0：OpcodeReg 形式（B8+r / B0+r，寄存器嵌操作码低3位）→ B 位 ----------
	// 例：mov r8d, imm32  (0xB8+r)
	if opSpec.OpcodeReg {
		if reg, ok := op0.(*ast.RegOperand); ok {
			regNames = append(regNames, reg.Name)
			if info, yes := parser.GetRegInfo(reg.Name); yes {
				if isExtendedReg(info.Code) {
					rex |= 1 << 0 // B
					needRex = true
				}
			}
		}
	}

	// ---------- 步骤2.1：ModRM.reg 字段 → R 位 ----------
	var regFieldCode int
	if nil != op0 { //opSpec.RegSrc == ast.RegFromOp0 {
		if reg, ok := op0.(*ast.RegOperand); ok {
			regNames = append(regNames, reg.Name)
			if info, yes := parser.GetRegInfo(reg.Name); yes {
				regFieldCode = info.Code
			}
		}
	} else if nil!= op1 { //opSpec.RegSrc == ast.RegFromOp1 {
		if reg, ok := op1.(*ast.RegOperand); ok {
			regNames = append(regNames, reg.Name)
			if info, yes := parser.GetRegInfo(reg.Name); yes {
				regFieldCode = info.Code
			}
		}
	}
	if isExtendedReg(regFieldCode) {
		rex |= 1 << 2 // R
		needRex = true
	}

	// ---------- 步骤2.2 / 2.3：扫描两个操作数里的内存，index→X，base→B ----------
	scanMem := func(m *ast.MemOperand) {
		if m.Index != "" {
			regNames = append(regNames, m.Index)
			if info, yes := parser.GetRegInfo(m.Index); yes {
				if isExtendedReg(info.Code) {
					rex |= 1 << 1 // X
					needRex = true
				}
			}
		}
		if m.Base != "" {
			regNames = append(regNames, m.Base)
			if info, yes := parser.GetRegInfo(m.Base); yes { // ← Base，不是 Index
				if isExtendedReg(info.Code) {
					rex |= 1 << 0 // B
					needRex = true
				}
			}
		}
	}
	if m, ok := op0.(*ast.MemOperand); ok {
		scanMem(m)
	}
	if m, ok := op1.(*ast.MemOperand); ok {
		scanMem(m)
	}

	// ---------- 步骤3：低8扩展寄存器 spl/bpl/sil/dil 强制 REX ----------
	for _, n := range regNames {
		if isLow8ExtReg(n) {
			needRex = true
			break
		}
	}

	// ---------- 步骤4：冲突校验 ah/ch/dh/bh 不能与 REX 共存 ----------
	for _, n := range regNames {
		if isHigh8BitReg(n) && needRex {
			panic("illegal: high 8-bit reg (ah/bh/ch/dh) cannot be used with REX prefix")
		}
	}

	if opSpec.NoREX {
		needRex = false
		rex = 0
	}

	return needRex, rex
}
