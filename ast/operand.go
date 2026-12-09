package ast

type AddrMode int

const (
	AddrDefault AddrMode = iota // 64 位默认 RIP 相对
	AddrAbs                     // 强制绝对
	AddrRel                     // 强制 RIP 相对
)

// ============================================================
// Operand
// ============================================================

type Operand interface{ operand() }

type RegOperand struct {
	Name string
	Code int
	Size int
	Kind int // 0=GP, 1=Seg, 2=FPU, 3=XMM, 4=YMM
}

type ImmOperand struct {
	Expr Expression
	Size int
}

type MemOperand struct {
	Segment string
	Base    string
	Index   string
	Scale   int
	Disp    Expression
	Size    int
	AddrMode AddrMode
}

func (*RegOperand) operand() {}
func (*ImmOperand) operand() {}
func (*MemOperand) operand() {}

