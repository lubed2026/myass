package macro

import (
	"fmt"
	"gitee.com/lubed/myass/token"
)

type PreprocEngine struct {
	sensitive    map[string]*MMacro
	insensitive  map[string]*MMacro
	singleMacros map[string]*SMacro
	singleCI     map[string]*SMacro
	// 流式模式
	streamIn    <-chan token.Token     // RunStream 时非 nil
	condStack   []CondFrame      // 流式/静态统一使用
	inputStack  []*IncludeFrame
	expandStack []*ExpansionFrame
	ctxStack    []*Context

	deadman *Deadman
	unique  int
	errs    []error
	output  []token.Token
}

func NewPreprocEngine() *PreprocEngine {
	return &PreprocEngine{
		sensitive:    map[string]*MMacro{},
		insensitive:  map[string]*MMacro{},
		singleMacros: map[string]*SMacro{},
		singleCI:     map[string]*SMacro{},
		deadman:      NewDeadman(),
	}
}

func (e *PreprocEngine) Errors() []error { return e.errs }
func (e *PreprocEngine) addErr(err error) {
	if err != nil {
		e.errs = append(e.errs, err)
	}
}

func (e *PreprocEngine) Run(tokens []token.Token) ([]token.Token, []error) {
	tokens = e.collectMMacros(tokens) // 如果还没有，必须加：扫全流提取 %macro 定义
	e.inputStack = []*IncludeFrame{{Tokens: tokens, Pos: 0}}
	for e.hasMoreInput() {
		line := e.readLogicalLine()
		if line == nil {
			continue
		}
		expanded := e.expandLine(line)
		if expanded == nil {
			continue // 宏展开结果已注入 expandStack
		}
		e.emitExpanded(expanded)
	}
	return e.output, e.errs
}

func (e *PreprocEngine) hasMoreInput() bool {
	if len(e.expandStack) > 0 {
		return true
	}
	for i := len(e.inputStack) - 1; i >= 0; i-- {
		if e.inputStack[i].Pos < len(e.inputStack[i].Tokens) {
			return true
		}
	}
	return false
}

func (e *PreprocEngine) readLogicalLine() []token.Token {
	// 优先从注入栈取行
	if len(e.expandStack) > 0 {
		top := e.expandStack[len(e.expandStack)-1]
		if len(top.Lines) == 0 {
			// 注入栈耗尽，检查是否需要重复
			if top.Kind == "rep" && !top.ExitRequest && top.Remaining > 1 {
				top.Remaining--
				// 重新填充 Lines 需要保存原始行，此处简化为一次性
			}
			e.expandStack = e.expandStack[:len(e.expandStack)-1]
			return nil
		}
		line := top.Lines[0]
		top.Lines = top.Lines[1:]
		return line
	}
	// 从输入栈读取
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
		return line
	}
	return nil
}

// collectArgs 按顶层逗号切分实参，尊重括号深度与贪婪参数。
func (e *PreprocEngine) collectArgs(tokens []token.Token, def *MMacro) ([][]token.Token, int) {
	var args [][]token.Token
	var current []token.Token
	depth := 0
	i := 0
	for i < len(tokens) {
		tok := tokens[i]
		if tok.Type == token.TokenNewline || tok.Type == token.TokenEOF {
			break
		}
		if tok.Type == token.TokenPunct {
			switch tok.Value {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				depth--
			case ",":
				isLast := def.Greedy && def.ParamMax >= 0 && len(args) == def.ParamMax-1
				if depth == 0 && !isLast {
					i++
					args = append(args, current)
					current = nil
					continue
				}
			}
		}
		current = append(current, tok)
		i++
	}
	if len(current) > 0 {
		args = append(args, current)
	}
	return args, i
}

func (e *PreprocEngine) expandLine(line []token.Token) []token.Token {
	line = e.expandMmacParams(line)
	line = e.ExpandSMacro(line)
	if result, handled := e.doDirective(line); handled {
		return result
	}
	// Phase 4：多行宏调用 → 展开结果注入 expandStack，由 readLogicalLine 递归取出
	if len(line) > 0 && line[0].Type == token.TokenIdent {
		if def := e.lookupMMacro(line[0].Value); def != nil {
			e.expandMMacroCall(def, line[1:])
			return nil // 已注入，无当前行输出
		}
	}
	return line
}

func (e *PreprocEngine) expandMMacroCall(def *MMacro, argTokens []token.Token) {
	args, _ := e.collectArgs(argTokens, def)
	argc := len(args)

	// 补默认值
	for i := argc; i < len(def.Defaults) && (def.ParamMax < 0 || i < def.ParamMax); i++ {
		args = append(args, def.Defaults[i])
	}
	if def.ParamMax >= 0 {
		for i := len(args); i < def.ParamMax; i++ {
			args = append(args, nil)
		}
	}

	if argc < def.ParamMin {
		e.addErr(fmt.Errorf("宏 %s 需要至少 %d 个参数，实际 %d 个", def.Name, def.ParamMin, argc))
	}
	if def.ParamMax >= 0 && argc > def.ParamMax {
		e.addErr(fmt.Errorf("宏 %s 最多 %d 个参数，实际 %d 个", def.Name, def.ParamMax, argc))
	}

	if def.InProgress {
		e.addErr(fmt.Errorf("宏 %s 递归展开", def.Name))
		return
	}

	// 保存并设置展开状态（def 是共享的）
	savedParams, savedN, savedRot, savedU, savedIP :=
		def.Params, def.NParam, def.Rotate, def.Unique, def.InProgress
	defer func() {
		def.Params, def.NParam, def.Rotate, def.Unique, def.InProgress =
			savedParams, savedN, savedRot, savedU, savedIP
	}()

	e.unique++
	def.Params = args
	def.NParam = argc
	def.Rotate = 0
	def.Unique = e.unique
	def.InProgress = true

	expanded := ExpandMMacParams(def.Body, def, &e.errs)
	if !e.deadman.Consume(int64(len(expanded))) {
		e.addErr(fmt.Errorf("宏 %s 展开超过预算", def.Name))
		return
	}

	// 按 Newline 拆行，注入 expandStack（LIFO 顶部）
	lines := splitExpansionLines(expanded)
	if len(lines) > 0 {
		e.expandStack = append(e.expandStack, &ExpansionFrame{
			Lines: lines, Kind: "mmacro",
		})
	}
}

func splitExpansionLines(tokens []token.Token) [][]token.Token {
	var lines [][]token.Token
	var cur []token.Token
	for _, t := range tokens {
		if t.Type == token.TokenNewline {
			lines = append(lines, cur)
			cur = nil
			continue
		}
		cur = append(cur, t)
	}
	if len(cur) > 0 {
		lines = append(lines, cur)
	}
	return lines
}
// expandMmacParams 使用当前活跃的 MMacro 上下文展开参数引用。
func (e *PreprocEngine) expandMmacParams(line []token.Token) []token.Token {
	mac := e.currentMMacro()
	if mac == nil {
		return line
	}
	return ExpandMMacParams(line, mac, &e.errs)
}

// currentMMacro 返回当前正在展开的多行宏，用于 %n 替换。
func (e *PreprocEngine) currentMMacro() *MMacro {
	if len(e.expandStack) == 0 {
		return nil
	}
	// 简化：从 expandStack 的 frame 中取
	return nil // 实际实现需要在 frame 中携带 *MMacro
}

func (e *PreprocEngine) emitExpanded(line []token.Token) {
	if stack := e.currentCondStack(); len(stack) > 0 {
		if !emitting(stack[len(stack)-1].State) {
			return
		}
	}
	if len(line) == 0 {
		return
	}
	e.output = append(e.output, line...)
	if line[len(line)-1].Type != token.TokenNewline {
		e.output = append(e.output, token.Token{Type: token.TokenNewline})
	}
}

//func (e *PreprocEngine) currentCondStack() []CondFrame {
//	if len(e.inputStack) == 0 {
//		return nil
//	}
//	return e.inputStack[len(e.inputStack)-1].CondStack
//}
//
//func (e *PreprocEngine) setCurrentCondStack(stack []CondFrame) {
//	if len(e.inputStack) > 0 {
//		e.inputStack[len(e.inputStack)-1].CondStack = stack
//	}
//}

// collectMMacros 扫遍 Token 流，提取所有 %macro / %imacro 定义并注册，
// 返回剩余的 Token（宏定义块已被移除）。
func (e *PreprocEngine) collectMMacros(tokens []token.Token) []token.Token {
	var out []token.Token
	i := 0
	for i < len(tokens) {
		tok := tokens[i]
		if tok.Type == token.TokenDirective && (tok.Value == "%macro" || tok.Value == "%imacro") {
			def, next := e.parseMMacroAt(tokens, i+1, tok.Value == "%imacro")
			if def != nil {
				e.defineMMacro(def)
			}
			i = next
			continue
		}
		out = append(out, tok)
		i++
	}
	return out
}

// parseMMacroAt 从 tokens[start]（= 宏名位置）读一个完整宏定义直到 %endmacro。
func (e *PreprocEngine) parseMMacroAt(tokens []token.Token, start int, isCI bool) (*MMacro, int) {
	i := start
	if i >= len(tokens) || tokens[i].Type != token.TokenMacroName {
		e.addErr(fmt.Errorf("宏名缺失"))
		return nil, i
	}
	nameTok := tokens[i]
	i++

	if i >= len(tokens) || tokens[i].Type != token.TokenParamCount {
		e.addErr(fmt.Errorf("宏 %s: 参数范围缺失", nameTok.Value))
		return nil, i
	}
	rangeTok := tokens[i]
	min, max, greedy, err := ParseParamRange(rangeTok.Value)
	if err != nil {
		e.addErr(fmt.Errorf("宏 %s: %v", nameTok.Value, err))
		return nil, i
	}
	i++

	// 默认参数：到 Newline
	var defaults [][]token.Token
	var current []token.Token
	depth := 0
	for i < len(tokens) {
		tok := tokens[i]
		if tok.Type == token.TokenNewline {
			if len(current) > 0 {
				defaults = append(defaults, current)
			}
			i++
			break
		}
		if tok.Type == token.TokenEOF {
			break
		}
		if tok.Type == token.TokenPunct {
			switch tok.Value {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				depth--
			case ",":
				if depth == 0 {
					defaults = append(defaults, current)
					current = nil
					i++
					continue
				}
			}
		}
		current = append(current, tok)
		i++
	}

	// 宏体：到 %endmacro（支持嵌套 %macro 定义）
	var body []token.Token
	d := 1
	for i < len(tokens) && d > 0 {
		tok := tokens[i]
		if tok.Type == token.TokenEOF {
			e.addErr(fmt.Errorf("宏 %s 缺少 %%endmacro", nameTok.Value))
			break
		}
		if tok.Type == token.TokenDirective {
			if tok.Value == "%macro" || tok.Value == "%imacro" {
				d++
			} else if tok.Value == "%endmacro" {
				d--
				if d == 0 {
					i++
					break
				}
			}
		}
		body = append(body, tok)
		i++
	}

	return &MMacro{
		Name: nameTok.Value, IsCaseInsensitive: isCI,
		ParamMin: min, ParamMax: max, Greedy: greedy,
		Defaults: defaults, Body: body, CallSite: nameTok,
	}, i
}

// dupTokens 深拷贝 Token 切片（Value 是不可变字符串，浅拷贝即可）
func dupTokens(src []token.Token) []token.Token {
	out := make([]token.Token, len(src))
	copy(out, src)
	return out
}
