package macro

import (
	"fmt"
	"strconv"
	"strings"
	"gitee.com/lubed/myass/token"
)

type SMacro struct {
	Name              string
	Params            []string
	Body              []token.Token
	IsCaseInsensitive bool
	IsAssign          bool
	NumericVal        int64
	InProgress        bool // NASM SMacro.in_progress
}

// DefineSMacro 从 tokens 解析 %define / %idefine 并注册。
func (e *PreprocEngine) DefineSMacro(tokens []token.Token, isCI bool) {
	if len(tokens) == 0 {
		e.addErr(fmt.Errorf("%%define 缺少宏名"))
		return
	}
	nameTok := tokens[0]
	var params []string
	i := 1
	if i < len(tokens) && tokens[i].Type == token.TokenPunct && tokens[i].Value == "(" {
		i++
		for i < len(tokens) && !(tokens[i].Type == token.TokenPunct && tokens[i].Value == ")") {
			if tokens[i].Type == token.TokenIdent {
				params = append(params, tokens[i].Value)
			}
			i++
		}
		i++
	}
	var body []token.Token
	for ; i < len(tokens); i++ {
		body = append(body, tokens[i])
	}
	sm := &SMacro{Name: nameTok.Value, Params: params, Body: body, IsCaseInsensitive: isCI}
	if isCI {
		e.singleCI[strings.ToLower(nameTok.Value)] = sm
	} else {
		e.singleMacros[nameTok.Value] = sm
	}
}

// ExpandSMacro 对一行 Token 反复展开单行宏，直到不再变化或死循环被阻止。
func (e *PreprocEngine) ExpandSMacro(line []token.Token) []token.Token {
	for {
		expanded := false
		var out []token.Token
		for _, tok := range line {
			if tok.Type == token.TokenIdent {
				if expansion, ok := e.tryExpandSingle(tok); ok {
					out = append(out, expansion...)
					expanded = true
					continue
				}
			}
			out = append(out, tok)
		}
		line = out
		if !expanded {
			break
		}
		if !e.deadman.Consume(int64(len(line))) {
			e.addErr(fmt.Errorf("单行宏展开超过预算限制"))
			break
		}
	}
	return line
}

func (e *PreprocEngine) tryExpandSingle(tok token.Token) ([]token.Token, bool) {
	sm := e.lookupSingle(tok.Value)
	if sm == nil || sm.InProgress {
		return nil, false
	}
	sm.InProgress = true
	defer func() { sm.InProgress = false }()

	if sm.IsAssign {
		return []token.Token{{Type: token.TokenNumber, Value: strconv.FormatInt(sm.NumericVal, 10),
			Line: tok.Line, LogicalLine: tok.LogicalLine}}, true
	}
	if len(sm.Params) == 0 {
		return dupTokens(sm.Body), true
	}
	// 带参数的 smacro 调用：从调用点解析实参
	// 此处需要调用上下文，简化实现返回 false
	return nil, false
}

func (e *PreprocEngine) lookupSingle(name string) *SMacro {
	if sm, ok := e.singleMacros[name]; ok {
		return sm
	}
	if sm, ok := e.singleCI[strings.ToLower(name)]; ok {
		return sm
	}
	return nil
}
