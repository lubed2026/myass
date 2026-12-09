package macro

import (
	"fmt"
	"os"
	"strings"
	"gitee.com/lubed/myass/lexer"
	"gitee.com/lubed/myass/token"
)

func (e *PreprocEngine) doDirective(line []token.Token) ([]token.Token, bool) {
	if len(line) == 0 || line[0].Type != token.TokenDirective {
		return nil, false
	}
	d := line[0]
	rest := line[1:]
	switch d.Value {
	case "%define", "%idefine":
		e.DefineSMacro(rest, d.Value == "%idefine")
		return nil, true
	case "%undef":
		if len(rest) > 0 {
			delete(e.singleMacros, rest[0].Value)
			delete(e.singleCI, strings.ToLower(rest[0].Value))
		}
		return nil, true
	case "%assign":
		e.assignSMacro(rest)
		return nil, true
	case "%if", "%ifn", "%ifdef", "%ifndef":
		e.openCond(d.Value, rest)
		return nil, true
	case "%elif", "%else":
		e.middleCond(d.Value, rest)
		return nil, true
	case "%endif":
		e.closeCond()
		return nil, true
	case "%rep":
		e.openRep(rest)
		return nil, true
	case "%endrep":
		e.closeRep()
		return nil, true
	case "%exitrep":
		e.exitRep()
		return nil, true
	case "%rotate":
		e.rotateParams(rest)
		return nil, true
	case "%include":
		e.includeFile(rest)
		return nil, true
	case "%macro", "%imacro":
		e.addErr(fmt.Errorf("逻辑行 %d: %%macro 处理异常（预扫描未提取）", d.LogicalLine))
		return nil, true
	case "%endmacro":
		e.addErr(fmt.Errorf("逻辑行 %d: 孤立的 %%endmacro", d.LogicalLine))
		return nil, true
	default:
		return nil, false
	}
}

func (e *PreprocEngine) assignSMacro(tokens []token.Token) {
	if len(tokens) < 2 {
		e.addErr(fmt.Errorf("%%assign 缺少参数"))
		return
	}
	name := tokens[0].Value
	val, err := e.evalCritical(tokens[1:])
	if err != nil {
		e.addErr(fmt.Errorf("%%assign %s: %v", name, err))
		return
	}
	e.singleMacros[name] = &SMacro{Name: name, IsAssign: true, NumericVal: val}
}

func (e *PreprocEngine) evalCritical(tokens []token.Token) (int64, error) {
	if len(tokens) == 0 {
		return 0, fmt.Errorf("空表达式")
	}
	if len(tokens) == 1 {
		tok := tokens[0]
		if tok.Type == token.TokenNumber {
			return ParseNum(tok.Value)
		}
		if tok.Type == token.TokenIdent {
			if sm := e.lookupSingle(tok.Value); sm != nil && sm.IsAssign {
				return sm.NumericVal, nil
			}
			return 0, fmt.Errorf("未定义符号 %s", tok.Value)
		}
	}
	return 0, fmt.Errorf("复杂表达式暂不支持")
}

func (e *PreprocEngine) openCond(directive string, rest []token.Token) {
	var val bool
	switch directive {
	case "%if":
		v, err := e.evalCritical(rest)
		val = err == nil && v != 0
	case "%ifn":
		v, err := e.evalCritical(rest)
		val = err == nil && v == 0
	case "%ifdef":
		val = len(rest) > 0 && e.lookupSingle(rest[0].Value) != nil
	case "%ifndef":
		val = len(rest) > 0 && e.lookupSingle(rest[0].Value) == nil
	}
	state := CondIfTrue
	if !val {
		state = CondIfFalse
	}
	e.setCurrentCondStack(append(e.currentCondStack(), CondFrame{State: state}))
}

func (e *PreprocEngine) middleCond(directive string, rest []token.Token) {
	stack := e.currentCondStack()
	if len(stack) == 0 {
		e.addErr(fmt.Errorf("孤立的 %s", directive))
		return
	}
	top := &stack[len(stack)-1]
	switch directive {
	case "%elif":
		if top.State != CondIfFalse {
			e.addErr(fmt.Errorf("%%elif 出现在无效状态"))
			return
		}
		v, err := e.evalCritical(rest)
		if err != nil {
			e.addErr(fmt.Errorf("%%elif: %v", err))
			top.State = CondDone
			return
		}
		if v != 0 {
			top.State = CondIfTrue
		}
	case "%else":
		switch top.State {
		case CondIfTrue:
			top.State = CondDone
		case CondIfFalse:
			top.State = CondElseTrue
		}
	}
}

func (e *PreprocEngine) closeCond() {
	stack := e.currentCondStack()
	if len(stack) == 0 {
		e.addErr(fmt.Errorf("孤立的 %%endif"))
		return
	}
	e.setCurrentCondStack(stack[:len(stack)-1])
}

//func (e *PreprocEngine) openRep(rest []token.Token) {
//	count, err := e.evalCritical(rest)
//	if err != nil {
//		e.addErr(fmt.Errorf("%%rep: %v", err))
//		return
//	}
//	frame := e.inputStack[len(e.inputStack)-1]
//	bodyStart := frame.Pos
//	depth := 1
//	end := bodyStart
//	for end < len(frame.Tokens) && depth > 0 {
//		tok := frame.Tokens[end]
//		if tok.Type == token.TokenDirective {
//			switch tok.Value {
//			case "%rep":
//				depth++
//			case "%endrep":
//				depth--
//				if depth == 0 {
//					break
//				}
//			}
//		}
//		end++
//	}
//	if depth > 0 {
//		e.addErr(fmt.Errorf("%%rep 缺少 %%endrep"))
//		return
//	}
//	var lines [][]token.Token
//	var current []token.Token
//	for i := bodyStart; i < end; i++ {
//		tok := frame.Tokens[i]
//		if tok.Type == token.TokenNewline {
//			if len(current) > 0 {
//				lines = append(lines, current)
//				current = nil
//			}
//			continue
//		}
//		current = append(current, tok)
//	}
//	if len(current) > 0 {
//		lines = append(lines, current)
//	}
//	frame.Pos = end + 1
//	if count > 0 {
//		e.expandStack = append(e.expandStack, &ExpansionFrame{
//			Lines: lines, Remaining: count, Kind: "rep",
//		})
//	}
//}

func (e *PreprocEngine) closeRep() {}
func (e *PreprocEngine) exitRep() {
	if len(e.expandStack) > 0 {
		if top := e.expandStack[len(e.expandStack)-1]; top.Kind == "rep" {
			top.ExitRequest = true
		}
	}
}

func (e *PreprocEngine) rotateParams(rest []token.Token) {
	n, err := e.evalCritical(rest)
	if err != nil {
		e.addErr(fmt.Errorf("%%rotate: %v", err))
		return
	}
	if mac := e.currentMMacro(); mac != nil {
		mac.ApplyRotate(int(n))
	}
}

//func (e *PreprocEngine) includeFile(rest []token.Token) {
//	filename := ""
//	if len(rest) > 0 {
//		filename = strings.Trim(rest[0].Value, "\"'")
//	}
//	if filename == "" {
//		e.addErr(fmt.Errorf("%%include 缺少文件名"))
//		return
//	}
//	data, err := os.ReadFile(filename)
//	if err != nil {
//		e.addErr(fmt.Errorf("%%include %s: %v", filename, err))
//		return
//	}
//	tokens := lexer.TokenizeSource(string(data))
//	e.inputStack = append(e.inputStack, &IncludeFrame{
//		Tokens: tokens, Pos: 0, FileName: filename,
//	})
//}

func (e *PreprocEngine) defineMMacro(def *MMacro) {
	if def == nil {
		return
	}
	if def.IsCaseInsensitive {
		e.insensitive[strings.ToLower(def.Name)] = def
	} else {
		e.sensitive[def.Name] = def
	}
}

func (e *PreprocEngine) lookupMMacro(name string) *MMacro {
	if def, ok := e.sensitive[name]; ok {
		return def
	}
	if def, ok := e.insensitive[strings.ToLower(name)]; ok {
		return def
	}
	return nil
}

// openRep 从 nextLine 收集循环体直到 %endrep，推入 expandStack。
// 静态模式和流式模式共用。
func (e *PreprocEngine) openRep(rest []token.Token) {
	count, err := e.evalCritical(rest)
	if err != nil {
		e.addErr(fmt.Errorf("%%rep: %v", err))
		return
	}
	var body [][]token.Token
	depth := 1
	for depth > 0 {
		line, ok := e.nextLine()
		if !ok {
			e.addErr(fmt.Errorf("%%rep 缺少 %%endrep"))
			return
		}
		if len(line) > 0 && line[0].Type == token.TokenDirective {
			switch line[0].Value {
			case "%rep":
				depth++
			case "%endrep":
				depth--
				if depth == 0 {
					break
				}
			}
		}
		body = append(body, line)
	}
	if count > 0 {
		e.expandStack = append(e.expandStack, &ExpansionFrame{
			OriginalLines: body,
			Lines:         body,
			Remaining:     count,
			Kind:          "rep",
		})
	}
}

// includeFile 读整个文件到 expandStack，作为 include 帧。
// 流式和静态模式共用——不再按 include 层级隔离条件栈（简化）。
func (e *PreprocEngine) includeFile(rest []token.Token) {
	filename := ""
	if len(rest) > 0 {
		filename = strings.Trim(rest[0].Value, "\"'")
	}
	if filename == "" {
		e.addErr(fmt.Errorf("%%include 缺少文件名"))
		return
	}
	data, err := os.ReadFile(filename)
	if err != nil {
		e.addErr(fmt.Errorf("%%include %s: %v", filename, err))
		return
	}
	tokens := lexer.TokenizeAll(string(data))
	lines := splitByNewline(tokens)
	if len(lines) > 0 {
		e.expandStack = append(e.expandStack, &ExpansionFrame{
			OriginalLines: lines,
			Lines:         lines,
			Kind:          "include",
		})
	}
}

func splitByNewline(tokens []token.Token) [][]token.Token {
	var lines [][]token.Token
	var cur []token.Token
	for _, t := range tokens {
		if t.Type == token.TokenNewline {
			lines = append(lines, cur)
			cur = nil
			continue
		}
		if t.Type == token.TokenEOF {
			break
		}
		cur = append(cur, t)
	}
	if len(cur) > 0 {
		lines = append(lines, cur)
	}
	return lines
}