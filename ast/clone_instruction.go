package ast

func CloneInstruction(src *InstrStmt) *InstrStmt {
	dst := &InstrStmt{
		Mnemonic: src.Mnemonic,
		Operands: make([]Operand, len(src.Operands)),
	}
	copy(dst.Operands, src.Operands)
	return dst
}
