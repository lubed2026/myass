package encoder

import (
	"fmt"
	"sort"
	"strings"
	"gitee.com/lubed/myass/ast"
	"gitee.com/lubed/myass/parser"
	"gitee.com/lubed/myass/evaluator"
	"math"
	"encoding/binary"
)

var gDebug = false

func selectShortest(candidates []ast.InstSpec, ops []ast.Operand) ast.InstSpec {
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Priority != candidates[j].Priority {
			return candidates[i].Priority > candidates[j].Priority
		}
		// 同优先级：预估长度更小优先
		return candidates[i].LengthHint < candidates[j].LengthHint
	})

	return candidates[0]
}

// 步骤 0：选模板
// SelectSpec 从指令表中选择最短合法模板
func (e *Encoder) SelectSpec(ctx *evaluator.EvalCtx) error {
	var specs, candidates []ast.InstSpec
	if e.inst.Mnemonic == "mov" {
		gDebug = false
	} else {
		gDebug = false
	}
	if specs = ast.GetInst(strings.ToUpper(e.inst.Mnemonic)); nil == specs || len(specs) == 0 {
		return fmt.Errorf("unknown instruction: %s", e.inst.Mnemonic)
	}
	if gDebug {
		fmt.Printf("get specs ok!!!\n")
	}
	if candidates = filterSpecs(specs, e.inst.Operands, ctx); len(candidates) == 0 {
		return fmt.Errorf("%s", describeSpecsFailure(e.inst.Mnemonic, specs, e.inst.Operands, ctx))
	}
	e.spec = selectShortest(candidates, e.inst.Operands)
	//fmt.Printf("-->selectSpec:spec:%+v\n", e.spec)
	return nil
}

// 步骤 1：前缀
// emitPrefix 生成操作数大小前缀 66 或 REX.W 0x48
func (e *Encoder) emitPrefix() {
	var opSize ast.OpSize
	for _, op := range e.inst.Operands {
		switch t := op.(type) {
		case *ast.RegOperand:
			opSize = ast.BitsToSize(t.Size)
		case *ast.ImmOperand:
			opSize = ast.BitsToSize(t.Size * 8)
		default:
			continue
		}
		if opSize != 0 {
			break
		}
	}

	if opSize == ast.Size16 {
		e.buf = append(e.buf, 0x66)
	}
	if false == e.spec.NoREX {
		var needsRex bool
		var rex byte
		if len(e.inst.Operands) > 1 {
			needsRex, rex = EncodeREX(&e.spec, e.inst.Operands[0], e.inst.Operands[1], opSize)
		} else {
			needsRex, rex = EncodeREX(&e.spec, e.inst.Operands[0], nil, opSize)
		}
		if needsRex && 0x40 != rex {
			e.buf = append(e.buf, rex) // REX.W
		}
	}
}

// 步骤 2：操作码
// emitOpcode 生成操作码
//
//   - 两字节：0F xx
//   - 操作码寄存器形式：B0+rb / B8+rd
//   - 普通：单字节
func (e *Encoder) emitOpcode() int {
	//fmt.Printf("emitOpcode:%+v\n", e.spec)
	// 两字节操作码
	if e.spec.OpcodeExtra != 0 {
		e.buf = append(e.buf, e.spec.Opcode, e.spec.OpcodeExtra)
		return 2
	}

	// B0+rb / B8+rd
	if e.spec.OpcodeReg {
		if reg, ok := e.inst.Operands[0].(*ast.RegOperand); ok {
			e.buf = append(e.buf, e.spec.OpcodeRegBase+byte(reg.Code&7))
			return 1
		}
	}

	e.buf = append(e.buf, e.spec.Opcode)
	return 1
}

// 步骤 3：ModR/M（原 modrm.go）
// emitModRM 生成 ModR/M 字节
func (e *Encoder) emitModRM(ctx *evaluator.EvalCtx) {
	if !e.spec.HasModRM {
		return
	}
	e.buf = append(e.buf, e.encodeModRM(ctx))
}

// resolveRegField 决定 Reg 字段来源
//
//   - spec.Ext != 0xFF        -> /digit 扩展
//   - "r, r/m" 方向的操作码    -> ops[0]
//   - "r/m, r" 方向的操作码    -> ops[1]
func (e *Encoder) resolveRegField() byte {
	// /digit 扩展
	if e.spec.Ext != 0xFF {
		return e.spec.Ext & 7
	}

	ops := e.inst.Operands

	switch e.spec.Opcode {
	// "r, r/m" 方向
	case 0x02, 0x03, // ADD r, r/m
		0x2A, 0x2B, // SUB r, r/m
		0x3A, 0x3B, // CMP r, r/m
		0x8A, 0x8B, // MOV r, r/m
		0x8D: // LEA r, m
		if reg, ok := ops[0].(*ast.RegOperand); ok {
			return byte(reg.Code & 7)
		}
		return 0

	// "r/m, r" 方向
	case 0x00, 0x01, // ADD r/m, r
		0x28, 0x29, // SUB r/m, r
		0x38, 0x39, // CMP r/m, r
		0x84, 0x85, // TEST r/m, r
		0x88, 0x89: // MOV r/m, r
		if len(ops) >= 2 {
			if reg, ok := ops[1].(*ast.RegOperand); ok {
				return byte(reg.Code & 7)
			}
		}
		return 0
	}

	// 兜底
	if len(ops) >= 2 {
		if reg, ok := ops[1].(*ast.RegOperand); ok {
			return byte(reg.Code & 7)
		}
	}
	if reg, ok := ops[0].(*ast.RegOperand); ok {
		return byte(reg.Code & 7)
	}
	return 0
}

// resolveRmOperand 找出作为 R/M 字段的操作数
//
//   - /digit 立即数形式 -> ops[0]
//   - "r, r/m" 方向      -> ops[1]
//   - "r/m, r" 方向      -> ops[0]
func (e *Encoder) resolveRmOperand() ast.Operand {
	ops := e.inst.Operands

	if e.spec.Ext != 0xFF {
		if _, ok := ops[0].(*ast.RegOperand); ok {
			return ops[0]
		}
		if _, ok := ops[0].(*ast.MemOperand); ok {
			return ops[0]
		}
		return nil
	}

	switch e.spec.Opcode {
	// "r, r/m" 方向
	case 0x02, 0x03, 0x2A, 0x2B, 0x3A, 0x3B, 0x8A, 0x8B, 0x8D:
		if len(ops) >= 2 {
			return ops[1]
		}
		return nil

	// "r/m, r" 方向
	case 0x00, 0x01, 0x28, 0x29, 0x38, 0x39, 0x84, 0x85, 0x88, 0x89:
		if _, ok := ops[0].(*ast.RegOperand); ok {
			return ops[0]
		}
		if _, ok := ops[0].(*ast.MemOperand); ok {
			return ops[0]
		}
		return nil
	}

	if _, ok := ops[0].(*ast.RegOperand); ok {
		return ops[0]
	}
	if _, ok := ops[0].(*ast.MemOperand); ok {
		return ops[0]
	}
	if len(ops) >= 2 {
		if _, ok := ops[1].(*ast.RegOperand); ok {
			return ops[1]
		}
		if _, ok := ops[1].(*ast.MemOperand); ok {
			return ops[1]
		}
	}
	return nil
}

// memModRM 计算内存操作数的 Mod 与 R/M 字段
func (e *Encoder) memModRM(op ast.Operand, ctx *evaluator.EvalCtx) (mod, rm byte) {
	var m *ast.MemOperand
	var ok bool
	if m, ok = op.(*ast.MemOperand); !ok {
		return
	}
	baseReg, yes := parser.GetRegInfo(m.Base)

	// ---- abs：强制 SIB，mod=00 r/m=100，SIB.base=101 ----
	if m.AddrMode == ast.AddrAbs {
		mod = 0b00
		rm = 4
		return
	}

	// ---- rel 或 [无 base 无 index]：RIP 相对，mod=00 r/m=101 ----
	if m.AddrMode == ast.AddrRel || (m.Base == "" && m.Index == "") {
		mod = 0b00
		rm = 5
		return
	}

	if e.needsSIB(op) {
		rm = 4 // 使用 SIB
	} else if m.Base == "" {
		rm = 5 // 绝对地址
	} else {
		if yes {
			rm = byte(baseReg.Code & 7)
		}
	}

	disp, err := evaluator.Eval(m.Disp, ctx)
	if err != nil {
		//TODO:error
		return
	}

	switch {
	case m.Base == "":
		mod = 0b00
	case yes && baseReg.Code == 5 && disp == 0:
		mod = 0b01 // EBP/RBP + 0，必须显式 disp8=0
	case disp == 0:
		mod = 0b00
	case disp >= -128 && disp <= 127:
		mod = 0b01
	default:
		mod = 0b10
	}
	return
}

// 步骤 4：SIB
// emitSIB 生成 SIB 字节
func (e *Encoder) emitSIB() error{
	mem := e.findMemOperand()
	if mem == nil || !e.needsSIB(mem) {
		return nil
	}
	var sib byte
	var err error
	if sib,err = e.encodeSIB(mem);nil==err{
		e.buf = append(e.buf, sib)
		return nil
	}
	return err
}

// encodeModRM 计算 ModR/M 字节
func (e *Encoder) encodeModRM(ctx *evaluator.EvalCtx) byte {
	reg := e.resolveRegField()
	rmOp := e.resolveRmOperand()

	if rmOp == nil {
		return 0
	}

	var mod, rm byte

	if reg, ok := rmOp.(*ast.RegOperand); ok {
		mod = 3
		rm = byte(reg.Code & 7)
	} else {
		mod, rm = e.memModRM(rmOp, ctx)
	}
	//fmt.Printf("encodeModRM:mod=%d\trm=%d\treg=%d\n",mod,rm,reg)
	return (mod << 6) | (reg << 3) | rm
}

// needsSIB 判断内存操作数是否需要 SIB 字节
func (e *Encoder) needsSIB(op ast.Operand) bool {
	if op == nil {
		return false
	}
	var m *ast.MemOperand
	var ok bool
	if m, ok = op.(*ast.MemOperand); !ok {
		return false
	}
	// abs 模式必须走 SIB 才能表达"纯 disp32"
	if m.AddrMode == ast.AddrAbs {
		return true
	}
	// rel 模式是 RIP 相对，绝不能用 SIB
	if m.AddrMode == ast.AddrRel {
		return false
	}
	//fmt.Printf("needsSIB:%+v\n",*m)
	if m.Index != "" {
		return true
	}
	if m.Base == "" {
		return false
	}
	if baseReg, ok := parser.GetRegInfo(m.Base); ok && baseReg.Code == 4 { // ESP/RSP
		return true
	}
	return false
}

// encodeSIB 生成 SIB 字节
func (e *Encoder) encodeSIB(op ast.Operand) (byte,error) {
	m, ok := op.(*ast.MemOperand)
	if !ok {
		return 0,fmt.Errorf("Encode SIB failed:%s","Invalid MemOperaand!")
	}
	var scaleBits byte
	switch m.Scale {
	case 2:
		scaleBits = 1
	case 4:
		scaleBits = 2
	case 8:
		scaleBits = 3
	default:
		scaleBits = 0
	}

	var indexBits byte = 4
	if m.Index != "" {
		if idxReg, yes := parser.GetRegInfo(m.Index); yes {
			indexBits = byte(idxReg.Code & 7)
		}
	}

	// abs 模式：base 固定为 5（mod=00 + base=101 → 纯 disp32）
	var baseBits byte = 5
	if m.AddrMode != ast.AddrAbs && m.Base != "" {
		if baseReg, yes := parser.GetRegInfo(m.Base); yes {
			baseBits = byte(baseReg.Code & 7)
		}
	}
	return (scaleBits << 6) | (indexBits << 3) | baseBits,nil
}

// 步骤 5：位移（原 sib.go）
// emitDisp 生成位移字节
func (e *Encoder) emitDisp(ctx *evaluator.EvalCtx) {
	mem := e.findMemOperand()
	if mem == nil {
		return
	}
	e.buf = append(e.buf, e.encodeDisp(mem,ctx)...)
}

func (e *Encoder) encodeDisp(op ast.Operand, ctx *evaluator.EvalCtx) []byte {
	m, ok := op.(*ast.MemOperand)
	if !ok {
		return nil
	}

	// ★ 32 位 x86 没有 RIP 相对寻址：AddrDefault + 无 base/index 是绝对地址
	// ★ 只有 64 位模式下，同样的操作数才走 RIP 相对
	isRel := m.AddrMode == ast.AddrRel ||
		(m.AddrMode == ast.AddrDefault &&
			e.Bits == 64 &&
			m.Base == "" && m.Index == "")
	// ★ ET_REL：RIP 相对符号 → PC32 重定位
	if isRel {
		off := len(e.buf)
		if e.Mode != RelocNone {
			if sym, addend, hasSym := splitSymbolExpr(m.Disp); hasSym {
				e.addReloc(off, sym, RelocPC32, addend, 4)
				return []byte{0, 0, 0, 0}
			}
		}
		// 常量：走原有回填
		disp, err := evaluator.Eval(m.Disp, ctx)
		if err != nil {
			return []byte{0, 0, 0, 0}
		}
		e.rel = &relDisp{off: off, target: disp, width: 4}

		return []byte{0, 0, 0, 0}
	}

	// ★ ET_REL：绝对符号 → 32S（64 位）或 32（32 位）
	if m.AddrMode == ast.AddrAbs || m.Base == "" {
		off := len(e.buf)
		if e.Mode != RelocNone {
			if sym, addend, hasSym := splitSymbolExpr(m.Disp); hasSym {
				kind := RelocAbs32
				if e.Mode == RelocELF64 {
					kind = RelocAbs32S
				}
				e.addReloc(off, sym, kind, addend, 4)
				return []byte{0, 0, 0, 0}
			}
		}
		disp, err := evaluator.Eval(m.Disp, ctx)
		if err != nil {
			return []byte{0, 0, 0, 0}
		}
		return disp32ToBytes(int32(disp))
	}

	// 有 base/index：位移是常量偏移，正常求值
	disp, err := evaluator.Eval(m.Disp, ctx)
	if err != nil {
		return nil
	}
	if baseReg, yes := parser.GetRegInfo(m.Base); yes && baseReg.Code == 5 && disp == 0 {
		return []byte{0x00}
	}
	if disp == 0 {
		return nil
	}
	if disp >= -128 && disp <= 127 {
		return []byte{byte(disp)}
	}
	return disp32ToBytes(int32(disp))
}
// findMemOperand 返回第一个内存操作数
func (e *Encoder) findMemOperand() ast.Operand {
	for i := range e.inst.Operands {
		if m,ok:=e.inst.Operands[i].(*ast.MemOperand);ok{
			return m
		}
	}
	return nil
}

func (e *Encoder) encodeImm(ctx *evaluator.EvalCtx) ([]byte, error) {
	// 只找 ImmOperand，跳过 RegOperand 和 MemOperand
	var immExpr ast.Expression
	for _, op := range e.inst.Operands {
		if t, ok := op.(*ast.ImmOperand); ok {
			immExpr = t.Expr
			break
		}
	}
	if immExpr == nil {
		return nil, nil // 无立即数操作数（如 mov reg, reg / dec ebp）
	}
	// 掩码判断，不依赖 switch
	if e.spec.ImmKind&ast.ImmRel8 != 0 {
		off := len(e.buf)
		v, err := evaluator.Eval(immExpr, ctx)
		if err != nil {
			return nil, err
		}
		e.rel = &relDisp{off: off, target: v, width: 1}
		return []byte{0}, nil
	}

	if e.spec.ImmKind&ast.ImmRel32 != 0 {
		off := len(e.buf)
		if e.Mode != RelocNone {
			if sym, addend, hasSym := splitSymbolExpr(immExpr); hasSym {
				s, exists := ctx.Symbols[sym]
				if exists && s.Defined && s.Section == ctx.CurrentSection {
					target := s.Offset + addend
					nextIP := ctx.PC + int64(len(e.buf)) + 4
					rel := target - nextIP
					if rel < math.MinInt32 || rel > math.MaxInt32 {
						return nil, fmt.Errorf("rel32 out of range: %d", rel)
					}
					b := make([]byte, 4)
					binary.LittleEndian.PutUint32(b, uint32(int32(rel)))
					return b, nil
				}
				e.addReloc(off, sym, RelocPC32, addend, 4)
				return []byte{0, 0, 0, 0}, nil
			}
		}
		v, err := evaluator.Eval(immExpr, ctx)
		if err != nil {
			return nil, err
		}
		e.rel = &relDisp{off: off, target: v, width: 4}
		return []byte{0, 0, 0, 0}, nil
	}

	// ★ 普通立即数：ET_REL 下截胡符号（.abs 常量除外）
	if e.Mode != RelocNone {
		if sym, addend, hasSym := splitSymbolExpr(immExpr); hasSym {
			if s, ok := ctx.Symbols[sym]; ok && s.Section == ".abs" {
				// .abs 常量：走求值，不重定位
			} else {
				width := e.immWidth()
				if width == 0 {
					return nil, fmt.Errorf("无法确定符号立即数宽度(%s)", e.inst.Mnemonic)
				}
				e.addReloc(len(e.buf), sym, e.immRelocKind(), addend, width)
				return make([]byte, width), nil
			}
		}
	}

	imm, err := evaluator.Eval(immExpr, ctx)
	if err != nil {
		return nil, err
	}
	// ★ spec 显式声明固定宽度（如 C7 /0 存内存立即数 = imm32），优先于一切自动推断
	//fmt.Printf("ImmWidth:%d\n",e.spec.ImmWidth)
	if e.spec.ImmWidth != 0 {
		switch e.spec.ImmWidth {
		case 1:
			return []byte{byte(imm)}, nil
		case 2:
			return []byte{byte(imm), byte(imm >> 8)}, nil
		case 4:
			return []byte{byte(imm), byte(imm >> 8), byte(imm >> 16), byte(imm >> 24)}, nil
		case 8:
			return []byte{
				byte(imm), byte(imm >> 8), byte(imm >> 16), byte(imm >> 24),
				byte(imm >> 32), byte(imm >> 40), byte(imm >> 48), byte(imm >> 56),
			}, nil
		}
	}
	// 8 位立即数固定 1 字节
	if e.spec.ImmKind == ast.Imm8 || e.spec.ImmKind == ast.Imm8U {
		return []byte{byte(imm)}, nil
	}

	width := e.operandWidth()
	if width == 0 {
		width = e.spec.ImmKind.Size()
		if width == 0 {
			switch {
			case imm >= -128 && imm <= 127:
				width = ast.Size8
			case imm >= -32768 && imm <= 32767:
				width = ast.Size16
			case imm >= -2147483648 && imm <= 2147483647:
				width = ast.Size32
			default:
				width = ast.Size64
			}
		}
	}
	switch width {
	case ast.Size8:
		return []byte{byte(imm)}, nil
	case ast.Size16:
		return []byte{byte(imm), byte(imm >> 8)}, nil
	case ast.Size32:
		return []byte{byte(imm), byte(imm >> 8), byte(imm >> 16), byte(imm >> 24)}, nil
	case ast.Size64:
		return []byte{
			byte(imm), byte(imm >> 8), byte(imm >> 16), byte(imm >> 24),
			byte(imm >> 32), byte(imm >> 40), byte(imm >> 48), byte(imm >> 56),
		}, nil
	}
	return nil, fmt.Errorf("unknown immediate width for %v", width)
}

// 步骤 6：立即数（原 imm.go）
// emitImm 生成立即数
func (e *Encoder) emitImm(ctx *evaluator.EvalCtx) error {
	//fmt.Printf("->emitImm:spec=%+v\n", e.spec.ImmKind)
	if e.spec.ImmKind == ast.ImmNone {
		return nil
	}
	imm, err := e.encodeImm(ctx)
	if err != nil {
		return err
	}
	e.buf = append(e.buf, imm...)
	return nil
}

// Encode 执行完整编码流程
func (e *Encoder) Encode(ctx *evaluator.EvalCtx) ([]byte, int, error) {
	if gDebug {
		fmt.Printf("select spec begin...\n")
	}
	e.rel=nil
	if err := e.SelectSpec(ctx); err != nil {
		return nil, 0, err
	}
	//
	e.buf = make([]byte, 0, 16)
	e.emitPrefix()
	e.emitOpcode()
	if gDebug {
		fmt.Printf("buf1:% X\n", e.buf)
	}
	e.emitModRM(ctx)
	if gDebug {
		fmt.Printf("buf2.modrm:% X\n", e.buf)
	}
	if err := e.emitSIB(); nil!=err {
		return nil,0,err
	}
	r := len(e.buf)
	e.emitDisp(ctx)
	if err := e.emitImm(ctx); err != nil {
		return nil, 0, err
	}

	// ---- rel 回填：按 width 分派 ----
	if e.rel != nil {
		nextIP := ctx.PC + int64(len(e.buf))
		rel := e.rel.target - nextIP

		switch e.rel.width {
		case 1:
			if rel < -128 || rel > 127 {
				return nil, 0, fmt.Errorf(
					"rel8 out of range: %d (target=0x%X, nextIP=0x%X, mnemonic=%s)",
					rel, e.rel.target, nextIP, e.inst.Mnemonic)
			}
			e.buf[e.rel.off] = byte(rel)

		case 4:
			if rel < math.MinInt32 || rel > math.MaxInt32 {
				return nil, 0, fmt.Errorf(
					"rel32 out of range: %d (target=0x%X, nextIP=0x%X, mnemonic=%s)",
					rel, e.rel.target, nextIP, e.inst.Mnemonic)
			}
			binary.LittleEndian.PutUint32(e.buf[e.rel.off:], uint32(int32(rel)))

		default:
			return nil, 0, fmt.Errorf(
				"内部错误：relDisp.width=%d（mnemonic=%s, off=%d, bufLen=%d）",
				e.rel.width, e.inst.Mnemonic, e.rel.off, len(e.buf))
		}
	}
	//fmt.Printf("Encode:[% X]\n", e.buf)
	return e.buf, r, nil
}
