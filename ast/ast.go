package ast


// ============================================================
// Statement
// ============================================================

type Statement interface{ stmt() }

type LabelStmt struct {
	Name string
	Line int
}

type InstrStmt struct {
	Prefixes []string
	Mnemonic string
	Operands []Operand
	Line     int
}

type DataItem struct {
	Str  string
	Expr Expression
}

type DataStmt struct {
	Size  int
	Items []DataItem
	Line  int
}

type ResStmt struct {
	Size  int
	Count Expression
	Line  int
}

type EquStmt struct {
	Name  string
	Value Expression
	Line  int
}
func (*EquStmt) stmt() {}

type SectionStmt struct{ Name string }
type GlobalStmt struct{ Names []string }
type ExternStmt struct{ Names []string }
type AlignStmt struct {
	Bound Expression
	Line  int
}
type TimesStmt struct {
	Count Expression
	Body  Statement
	Line  int
}
type EmptyStmt struct{}

func (*LabelStmt) stmt()   {}
func (*InstrStmt) stmt()   {}
func (*DataStmt) stmt()    {}
func (*ResStmt) stmt()     {}
func (*SectionStmt) stmt() {}
func (*GlobalStmt) stmt()  {}
func (*ExternStmt) stmt()  {}
func (*AlignStmt) stmt()   {}
func (*TimesStmt) stmt()   {}
func (*EmptyStmt) stmt()   {}
