package ast

// ============================================================
// Expression
// ============================================================

type Expression interface{ expr() }

type IntLit struct{ Value int64 }
type CharLit struct{ Value int64 }
type IdentExpr struct{ Name string }
type SpecialExpr struct{ Kind byte } // '$'=1, '$$'=2
type UnaryExpr struct {
	Op string
	X  Expression
}
type BinaryExpr struct {
	Op   string
	L, R Expression
}

func (*IntLit) expr()     {}
func (*CharLit) expr()    {}
func (*IdentExpr) expr()  {}
func (*SpecialExpr) expr(){}
func (*UnaryExpr) expr()  {}
func (*BinaryExpr) expr() {}

