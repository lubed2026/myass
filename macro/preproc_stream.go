package macro

import (
	"gitee.com/lubed/myass/token"
	"fmt"
)

// nextLine 是统一的行源入口：
//   - 流式模式（streamIn != nil）：expandStack 优先，其次从 streamIn 读取
//   - 静态模式（streamIn == nil）：expandStack 优先，其次从 inputStack 读取
//
// expandStack 的 %rep 帧在 Lines 耗尽时自动重放（Remaining--），
// 直到 Remaining == 1 或 ExitRequested。
func (e *PreprocEngine) nextLine() ([]token.Token, bool) {
	for {
		// 1. expandStack 优先
		if top := e.topExpandFrame(); top != nil {
			if len(top.Lines) > 0 {
				l := top.Lines[0]
				top.Lines = top.Lines[1:]
				return l, true
			}
			// 帧耗尽：%rep 检查重放
			if top.Kind == "rep" && top.Remaining > 1 && !top.ExitRequest {
				top.Remaining--
				top.Lines = top.OriginalLines
				continue
			}
			e.popExpandFrame()
			continue
		}
		// 2. 底层源
		if e.streamIn != nil {
			return e.readLineFromChan()
		}
		return e.readLineFromInputStack()
	}
}

func (e *PreprocEngine) topExpandFrame() *ExpansionFrame {
	if len(e.expandStack) == 0 {
		return nil
	}
	return e.expandStack[len(e.expandStack)-1]
}

func (e *PreprocEngine) popExpandFrame() {
	if len(e.expandStack) > 0 {
		e.expandStack = e.expandStack[:len(e.expandStack)-1]
	}
}

func (e *PreprocEngine) readLineFromChan() ([]token.Token, bool) {
	var line []token.Token
	for {
		tok, ok := <-e.streamIn
		if !ok {
			if len(line) > 0 {
				return line, true
			}
			return nil, false
		}
		if tok.Type == token.TokenNewline {
			return line, true
		}
		line = append(line, tok)
	}
}

func (e *PreprocEngine) readLineFromInputStack() ([]token.Token, bool) {
	for len(e.inputStack) > 0 {
		frame := e.inputStack[len(e.inputStack)-1]
		if frame.Pos >= len(frame.Tokens) {
			e.inputStack = e.inputStack[:len(e.inputStack)-1]
			continue
		}
		var line []token.Token
		for frame.Pos < len(frame.Tokens) {
			tok := frame.Tokens[frame.Pos]
			frame.Pos++
			if tok.Type == token.TokenNewline {
				break
			}
			line = append(line, tok)
		}
		return line, true
	}
	return nil, false
}

/*

func (e *PreprocEngine) RunStream(in <-chan token.Token, out chan<- token.Token) {
	// 按行聚合（因为预处理是行级语义）
	var line []token.Token
	for tok := range in {
		if tok.Type == token.TokenNewline {
			expanded := e.expandLine(line)
			for _, t := range expanded {
				out <- t
			}
			out <- tok
			line = nil
			continue
		}
		line = append(line, tok)
	}
	if len(line) > 0 {
		for _, t := range e.expandLine(line) {
			out <- t
		}
	}
}
 */

// RunStream 流式执行预处理：从 in 读 Token，向 out 写展开后的 Token。
// 内部维护 expandStack（%rep / %include / 多行宏），按需展开。
// 条件栈使用 e.condStack（流式下不再按 include 隔离）。
func (e *PreprocEngine) RunStream(in <-chan token.Token, out chan<- token.Token) {
	defer func() {
		if r := recover(); r != nil {
			e.addErr(fmt.Errorf("预处理崩溃: %v", r))
		}
	}()

	e.streamIn = in
	defer func() { e.streamIn = nil }()

	for {
		line, ok := e.nextLine()
		if !ok {
			return
		}
		// 主循环拦截 %macro / %imacro 定义
		if isMacroStart(line) {
			e.collectMacroDef(line)
			continue
		}

		expanded := e.expandLine(line)
		e.emitStreamExpanded(expanded, out)
	}
}

func isMacroStart(line []token.Token) bool {
	if len(line) == 0 || line[0].Type != token.TokenDirective {
		return false
	}
	return line[0].Value == "%macro" || line[0].Value == "%imacro"
}

// collectMacroDef 从 nextLine 持续收集直到 %endmacro，注册到宏表。
func (e *PreprocEngine) collectMacroDef(firstLine []token.Token) {
	var buf []token.Token
	buf = append(buf, firstLine...)
	buf = append(buf, token.Token{Type: token.TokenNewline})

	depth := 1
	for depth > 0 {
		line, ok := e.nextLine()
		if !ok {
			e.addErr(fmt.Errorf("宏定义缺少 %%endmacro"))
			return
		}
		if len(line) > 0 && line[0].Type == token.TokenDirective {
			switch line[0].Value {
			case "%macro", "%imacro":
				depth++
			case "%endmacro":
				depth--
				if depth == 0 {
					buf = append(buf, line...)
					buf = append(buf, token.Token{Type: token.TokenNewline})
					break
				}
			}
		}
		buf = append(buf, line...)
		buf = append(buf, token.Token{Type: token.TokenNewline})
	}

	// 复用现有 ParseDefinition
	isCI := firstLine[0].Value == "%imacro"
	def, _ := ParseMMacroDef(buf, 1, isCI, &e.errs)
	e.defineMMacro(def)
}

// emitStreamExpanded 检查条件栈，激活则逐 Token 写到 out。
func (e *PreprocEngine) emitStreamExpanded(line []token.Token, out chan<- token.Token) {
	if len(line) == 0 {
		return
	}
	if !emitting(e.currentCondState()) {
		return
	}
	for _, t := range line {
		out <- t
	}
	out <- token.Token{Type: token.TokenNewline, LogicalLine: line[len(line)-1].LogicalLine}
}

func (e *PreprocEngine) currentCondStack() []CondFrame { return e.condStack }
func (e *PreprocEngine) setCurrentCondStack(s []CondFrame) { e.condStack = s }
func (e *PreprocEngine) currentCondState() CondState {
	if len(e.condStack) == 0 { return CondIfTrue }
	return e.condStack[len(e.condStack)-1].State
}