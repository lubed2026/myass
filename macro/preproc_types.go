package macro

import "gitee.com/lubed/myass/token"

// Deadman 全局展开预算，参考 NASM 的 deadman 机制。
type Deadman struct {
	total     int64
	levels    int64
	triggered bool
}

const (
	DeadmanTokens = int64(1 << 20)
	DeadmanLevels = int64(1 << 20)
)

func NewDeadman() *Deadman { return &Deadman{total: DeadmanTokens, levels: DeadmanLevels} }
func (d *Deadman) Reset()  { d.total = DeadmanTokens; d.levels = DeadmanLevels; d.triggered = false }
func (d *Deadman) Consume(n int64) bool {
	d.total -= n
	d.levels--
	if d.total <= 0 || d.levels <= 0 {
		d.triggered = true
		return false
	}
	return true
}

// CondState 六状态机，对应 NASM 的条件汇编状态。
type CondState int

const (
	CondIfTrue    CondState = iota
	CondIfFalse
	CondElseTrue
	CondElseFalse
	CondDone
	CondNever
)

func emitting(s CondState) bool { return s == CondIfTrue || s == CondElseTrue }

type CondFrame struct {
	State CondState
	Line  int
}

// ExpansionFrame 行注入栈，%rep / 多行宏 / include 共用。
type ExpansionFrame struct {
	OriginalLines [][]token.Token
	Lines       [][]token.Token
	Remaining   int64
	ExitRequest bool
	Kind        string // "rep" / "mmacro" / "include"
}

// IncludeFrame 每个 include 层级独立的条件栈。
type IncludeFrame struct {
	Tokens    []token.Token
	Pos       int
	CondStack []CondFrame
	FileName  string
}

// Context 上下文栈。
type Context struct {
	Name   string
	Labels map[string]string
	Macros map[string]*SMacro
}
