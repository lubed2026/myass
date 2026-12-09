package encoder

import (
	"fmt"
	"strings"
	"gitee.com/lubed/myass/ast"
	"gitee.com/lubed/myass/evaluator"
)

// ============================================================================
// Matcher：判断指令模板能否匹配给定操作数
//
// 匹配分六个维度，按顺序执行：
//
//  1. matchCount        操作数数量
//  2. matchKinds        操作数类型（Reg / Imm / Mem / Label）
//  3. matchSizes        操作数宽度（8 / 16 / 32 / 64）
//  4. matchImmRange     立即数范围
//  5. matchAccumulator  累加器专用约束
//  6. matchOpcodeReg    B0+rb / B8+rd 约束
//
// 用法：
//
//	ok := NewMatcher(spec, ops).Match()
//	ok := matchOperands(spec, ops)     // 兼容入口
//
// 失败时可用 FailReason() 获取第一个失败原因，便于调试和报错。
type Matcher struct {
	spec       ast.InstSpec
	ops        []ast.Operand
	failReason string
}

// NewMatcher 创建匹配器
func NewMatcher(spec ast.InstSpec, ops []ast.Operand) *Matcher {
	return &Matcher{spec: spec, ops: ops}
}

// Match 执行全部六个维度检查，短路返回
func (m *Matcher) Match(ctx *evaluator.EvalCtx) bool {
	return m.matchCount() &&
		m.matchKinds() &&
		m.matchSizes() &&
		m.matchImmRange(ctx) &&
		m.matchAccumulator() &&
		m.matchOpcodeReg()
}

// FailReason 返回第一个失败原因，匹配成功时返回空串
func (m *Matcher) FailReason() string {
	return m.failReason
}

// Spec 返回被匹配的模板
func (m *Matcher) Spec() ast.InstSpec { return m.spec }

// Ops 返回被匹配的操作数
func (m *Matcher) Ops() []ast.Operand { return m.ops }

// fail 记录第一个失败原因并返回 false
func (m *Matcher) fail(format string, args ...interface{}) bool {
	if m.failReason == "" {
		m.failReason = fmt.Sprintf(format, args...)
	}
	return false
}

// matchCount 校验操作数数量
func (m *Matcher) matchCount() bool {
	if len(m.spec.OperandMasks) != len(m.ops) {
		return m.fail("operand count mismatch: spec expects %d, got %d",
			len(m.spec.OperandMasks), len(m.ops))
	}
	return true
}

// matchKinds 校验每个操作数的类型是否落在允许的掩码中
func (m *Matcher) matchKinds() bool {
	for i, mask := range m.spec.OperandMasks {
		var kind ast.OperandKind = 0
		switch m.ops[i].(type) {
		case *ast.RegOperand:
			kind = ast.KindReg
		case *ast.ImmOperand:
			kind = ast.KindImm
		case *ast.MemOperand:
			kind = ast.KindMem
		}
		if !matchKind(mask, kind) {
			return m.fail("operand %d: kind %v not allowed by mask %#x", i, kind, mask)
		}
	}
	return true
}

// matchKind 判断操作数类型是否落在允许的掩码中
func matchKind(mask ast.OperandKind, kind ast.OperandKind) bool {
	//if gDebug {
		//fmt.Printf("matchKind\tmask=%d\tOperandKind=%d\n", mask, kind)
	//}
	switch kind {
	case ast.KindReg:
		return mask&ast.KindReg != 0
	case ast.KindImm:
		return mask&ast.KindImm != 0
	case ast.KindMem:
		return mask&ast.KindMem != 0
	case ast.KindLabel:
		return mask&ast.KindLabel != 0
	}
	return false
}

// matchSizes 校验操作数宽度是否与 spec.Size 位掩码相容
//
// 规则：
//   - 立即数与标签没有宽度，跳过
//   - 只对 Reg 与 Mem 求宽度
//   - 多个操作数宽度必须一致
//   - 无带宽度操作数时直接通过
func (m *Matcher) matchSizes() bool {
	var width ast.OpSize
	hasWidth := false

	for _, op := range m.ops {
		var opSize ast.OpSize
		switch t := op.(type) {
		case *ast.RegOperand:
			opSize = ast.BitsToSize(t.Size)
		case *ast.MemOperand:
			opSize = ast.BitsToSize(t.Size * 8)
		case *ast.ImmOperand:
			continue
		}

		if opSize == 0 {
			continue
		}

		if hasWidth && opSize != width {
			return m.fail("operand size mismatch: %v vs %v", width, opSize)
		}
		width = opSize
		hasWidth = true
	}

	if !hasWidth {
		return true
	}

	switch width {
	case ast.Size8:
		return m.checkSizeBit(ast.Size8, "Size8")
	case ast.Size16:
		return m.checkSizeBit(ast.Size16, "Size16")
	case ast.Size32:
		return m.checkSizeBit(ast.Size32, "Size32")
	case ast.Size64:
		return m.checkSizeBit(ast.Size64, "Size64")
	}
	return m.fail("unknown operand size %v", width)
}

// checkSizeBit 检查 spec.Size 是否包含该位
func (m *Matcher) checkSizeBit(sz ast.OpSize, name string) bool {
	if m.spec.Size&sz == 0 {
		return m.fail("spec.Size does not include %s", name)
	}
	return true
}

// matchImmRange 校验立即数是否落在 spec.ImmKind 允许的范围内
//
// 规则：
//   - ImmNone 直接通过
//   - 遇到 KindLabel 直接通过（范围检查留到重定位后）
//   - Imm8  [-128, 127]
//   - Imm8U [0, 255]
//   - Imm16 [-32768, 32767]
//   - Imm32 [-2^31, 2^31-1]
//   - Imm64 全范围
//   - ImmRel8 / ImmRel32 与对应有符号版本一致
func (m *Matcher) matchImmRange(ctx *evaluator.EvalCtx) bool {
	if m.spec.ImmKind == ast.ImmNone {
		return true
	}

	var immVal int64
	var haveImm bool
	for _, op := range m.ops {
		imm, ok := op.(*ast.ImmOperand)
		if !ok {
			continue
		}
		haveImm = true

		// ★ 符号立即数：范围检查留到链接阶段
		if _, _, hasSym := splitSymbolExpr(imm.Expr); hasSym {
			return true
		}

		v, err := evaluator.Eval(imm.Expr, ctx)
		if err != nil {
			// ★ 求值失败（未定义符号等）：跳过范围检查
			return true
		}
		immVal = v
		break
	}
	if !haveImm {
		return m.fail("spec requires immediate, but no immediate operand present")
	}

	switch m.spec.ImmKind {
	case ast.Imm8:
		if immVal < -128 || immVal > 127 {
			return m.fail("imm8 out of range: %d", immVal)
		}
	case ast.Imm8U:
		if immVal < 0 || immVal > 255 {
			return m.fail("imm8u out of range: %d", immVal)
		}
	case ast.Imm16:
		if immVal < -32768 || immVal > 32767 {
			return m.fail("imm16 out of range: %d", immVal)
		}
	case ast.Imm32:
		if immVal < -2147483648 || immVal > 2147483647 {
			return m.fail("imm32 out of range: %d", immVal)
		}
	case ast.Imm64:
		// 全部通过
	case ast.ImmRel8:
		if immVal < -128 || immVal > 127 {
			return m.fail("rel8 out of range: %d", immVal)
		}
	case ast.ImmRel32:
		if immVal < -2147483648 || immVal > 2147483647 {
			return m.fail("rel32 out of range: %d", immVal)
		}
	}
	return true
}

// matchAccumulator 校验累加器专用操作码（04/05/0C/0D/.../A8/A9/3C/3D 等）
func (m *Matcher) matchAccumulator() bool {
	if !m.spec.IsAccumulator {
		return true
	}
	if len(m.ops) == 0 {
		return m.fail("accumulator spec requires at least one operand")
	}
	if !isAccumulatorSpec(m.spec, m.ops[0]) {
		return m.fail("operand 0 is not the accumulator required by opcode %#x",
			m.spec.Opcode)
	}
	return true
}

// isAccumulatorSpec 判断操作数是否为该累加器专用操作码要求的累加器
//
// 累加器编码一览：
//
//	0x04 (ADD AL, imm8)   -> AL
//	0x05 (ADD eAX, imm32) -> AX/EAX/RAX
//	0x0C (OR  AL, imm8)   -> AL
//	0x0D (OR  eAX, imm32) -> AX/EAX/RAX
//	0x14 (ADC AL, imm8)   -> AL
//	0x15 (ADC eAX, imm32) -> AX/EAX/RAX
//	0x1C (SBB AL, imm8)   -> AL
//	0x1D (SBB eAX, imm32) -> AX/EAX/RAX
//	0x24 (AND AL, imm8)   -> AL
//	0x25 (AND eAX, imm32) -> AX/EAX/RAX
//	0x2C (SUB AL, imm8)   -> AL
//	0x2D (SUB eAX, imm32) -> AX/EAX/RAX
//	0x34 (XOR AL, imm8)   -> AL
//	0x35 (XOR eAX, imm32) -> AX/EAX/RAX
//	0x3C (CMP AL, imm8)   -> AL
//	0x3D (CMP eAX, imm32) -> AX/EAX/RAX
//	0xA8 (TEST AL, imm8)  -> AL
//	0xA9 (TEST eAX, imm32)-> AX/EAX/RAX
func isAccumulatorSpec(spec ast.InstSpec, op ast.Operand) bool {
	switch t:=op.(type) {
	case *ast.RegOperand:
		// 累加器寄存器码始终为 0
		if t.Code != 0 {
			return false
		}

		switch spec.Opcode {
		// AL 专用
		case 0x04, 0x0C, 0x14, 0x1C, 0x24, 0x2C, 0x34, 0x3C, 0xA8:
			return t.Size == 8

		// AX / EAX / RAX 专用
		case 0x05, 0x0D, 0x15, 0x1D, 0x25, 0x2D, 0x35, 0x3D, 0xA9:
			return t.Size == 16 || t.Size == 32 || t.Size == 64
		}
		return false
	default:
		return false
	}
}

// matchOpcodeReg 校验操作码寄存器形式
//
//   - 第一个操作数必须是通用寄存器
//   - 8 位时不允许 AH/CH/DH/BH（编码 4~7）
func (m *Matcher) matchOpcodeReg() bool {
	if !m.spec.OpcodeReg {
		return true
	}
	if len(m.ops) == 0 {
		return m.fail("OpcodeReg spec requires first operand to be a register")
	}
	switch t:=m.ops[0].(type){
	case *ast.RegOperand:
		if t.Size == 8 && t.Code >= 4 {
			return m.fail("OpcodeReg spec does not allow high 8-bit register %s", t.Name)
		}
	}

	return true
}

// ============================================================================
// 兼容入口与批量筛选
// ============================================================================

// filterSpecs 从模板列表里筛出所有匹配的候选
//
// 可选：把失败原因也一并返回，便于调试
func filterSpecs(specs []ast.InstSpec, ops []ast.Operand,ctx *evaluator.EvalCtx) []ast.InstSpec {
	var out []ast.InstSpec
	for _, s := range specs {
		if NewMatcher(s, ops).Match(ctx) {
			out = append(out, s)
		}
	}
	return out
}

// filterSpecsWithReasons 返回候选列表与每个失败模板的原因
//
// 用于诊断 "no matching encoding" 这类错误，
// 可打印每个模板失败在哪一维度。
func filterSpecsWithReasons(specs []ast.InstSpec, ops []ast.Operand,ctx *evaluator.EvalCtx) (
	matched []ast.InstSpec,
	reasons map[int]string,
) {
	reasons = make(map[int]string)
	for i, s := range specs {
		matcher := NewMatcher(s, ops)
		if matcher.Match(ctx) {
			matched = append(matched, s)
		} else {
			reasons[i] = matcher.FailReason()
		}
	}
	return
}

// describeSpecsFailure 生成诊断字符串
//
// 示例：
//
//	no matching encoding for CMP:
//	  spec[0] (opcode=0x80): operand 0: kind Imm not allowed by mask 0x3
//	  spec[1] (opcode=0x81): imm8 out of range: 1000
//	  ...
func describeSpecsFailure(mnemonic string, specs []ast.InstSpec, ops []ast.Operand,ctx *evaluator.EvalCtx) string {
	_, reasons := filterSpecsWithReasons(specs, ops,ctx)
	var sb strings.Builder
	fmt.Fprintf(&sb, "no matching encoding for %s:", mnemonic)
	for i, reason := range reasons {
		fmt.Fprintf(&sb, "\n  spec[%d] (opcode=%#x): %s", i, specs[i].Opcode, reason)
	}
	return sb.String()
}
