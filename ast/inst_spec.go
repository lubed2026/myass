package ast

// ============================================================
// 类型定义
// ============================================================

type OperandKind int

const (
	KindReg OperandKind = 1 << iota
	KindMem
	KindImm
	KindLabel
)

type ImmKind int

// Size 返回立即数类型的字节宽度
func (k ImmKind) Size() OpSize {
	switch k {
	case Imm8, Imm8U:
		return 1
	case Imm16, Imm16U:
		return 2
	case Imm32, Imm32U:
		return 4
	case Imm64:
		return 8
	}
	return 0
}

const ImmNone ImmKind = 0
const (
	Imm8 ImmKind = 1 << iota
	Imm8U
	Imm16
	Imm16U
	Imm32
	Imm32U
	Imm64
	ImmRel8
	ImmRel32
)

type OpSize int

const SizeNone OpSize = 0

const (
	Size8 OpSize = 1 << iota
	Size16
	Size32
	Size64
)

type RegSrcKind int

const (
	RegUnused RegSrcKind = iota
	R
	R_IMM
	R_IMM8
	R_M
	R_R64
	R_RM //RegFromOp0
	R_RM_IMM8
	R_RM8
	R_RM16
	R8_IMM8
	R8_RM8 //RegFromOp0
	R64
	FS
	GS
	RM
	RM_IMM
	RM_IMM8
	RM_R
	RM8
	RM8_IMM8
	RM8_R8
	RM64
)

func BitsToSize(bits int) OpSize {
	switch bits {
	case 8:
		return Size8
	case 16:
		return Size16
	case 32:
		return Size32
	case 64:
		return Size64
	}
	return SizeNone
}

type InstSpec struct {
	Mnemonic      string
	Opcode        byte
	OpcodeExtra   byte
	OpcodeReg     bool
	OpcodeRegBase byte
	HasModRM      bool
	Ext           byte
	RegSrc        RegSrcKind
	OperandMasks  []OperandKind
	ImmKind       ImmKind
	ImmWidth int
	Size          OpSize
	IsAccumulator bool
	Priority      int
	LengthHint    int
	NeedsREXW     bool
	NoREX         bool
}