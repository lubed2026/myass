package parser

import (
	"gitee.com/lubed/myass/token"
	"strings"
	"strconv"
	"gitee.com/lubed/myass/ast"
)

// ============================================================
// 操作数解析
// ============================================================
var (
	regTbl = NewRegTable()
)

var sizePrefixes = map[string]int{
	"byte": 1, "word": 2, "dword": 4, "qword": 8,
	"tword": 10, "oword": 16, "yword": 32, "zword": 64,
}

func (p *SyntaxParser) parseSizePrefix(name string, size *int) {
	var s int
	var ok bool
	if s, ok = sizePrefixes[name]; !ok {
		return
	}
	n := p.peekAt(1)
	if (n.Type == token.TokenIdent && strings.ToLower(n.Value) == "ptr") ||
		(n.Type == token.TokenPunct && n.Value == "[") {
		*size = s
		p.next()
		if p.peekType() == token.TokenIdent && strings.ToLower(p.peek().Value) == "ptr" {
			p.next()
		}
	}
}

func (p *SyntaxParser) parseOperand() ast.Operand {
	size := 0
	if t := p.peek(); t.Type == token.TokenIdent {
		low := strings.ToLower(t.Value)
		p.parseSizePrefix(low, &size)

		if ri, ok := regTbl.GetReg(low); ok && ri.Kind == 1 {
			if n := p.peekAt(1); n.Type == token.TokenPunct && n.Value == ":" {
				seg := low
				p.next()
				p.next()
				if p.accept(token.TokenPunct, "[") {
					m := p.parseMemInside(size)
					m.Segment = seg
					return m
				}
				return &ast.ImmOperand{Expr: p.parseExpr(), Size: size}
			}
		}
	}
	if p.peekType() == token.TokenPunct && p.peek().Value == "[" {
		p.next()
		return p.parseMemInside(size)
	}
	if t := p.peek(); t.Type == token.TokenIdent {
		if ri, ok := regTbl.GetReg(t.Value); ok {
			p.next()
			low := strings.ToLower(t.Value)
			return &ast.RegOperand{Name: low, Code: ri.Code, Size: ri.Size, Kind: ri.Kind}
		}
	}
	if p.peekType() == token.TokenString {
		p.errorf("指令操作数不支持字符串")
		p.next()
		return nil
	}
	//裸标识符：一律返回 ImmOperand（含 IdentExpr）
	e := p.parseExpr()
	if e == nil {
		return nil
	}
	return &ast.ImmOperand{Expr: e, Size: size}
}

func (p *SyntaxParser) parseMemInside(size int) *ast.MemOperand {
	m := &ast.MemOperand{Size: size, Scale: 1}
	depth := 1
	var inner []token.Token
	for depth > 0 {
		t := p.next()
		if t.Type == token.TokenEOF {
			p.errorf("内存操作数未闭合")
			return m
		}
		if t.Type == token.TokenPunct {
			if t.Value == "[" {
				depth++
			} else if t.Value == "]" {
				depth--
				if depth == 0 {
					break
				}
			}
		}
		inner = append(inner, t)
	}
	// ★ 识别方括号内的 abs / rel 前缀
	if len(inner) > 0 && inner[0].Type == token.TokenIdent {
		switch strings.ToLower(inner[0].Value) {
		case "abs":
			m.AddrMode = ast.AddrAbs
			inner = inner[1:]
		case "rel":
			m.AddrMode = ast.AddrRel
			inner = inner[1:]
		}
	}

	p.parseMemParts(inner, m)
	return m
}

func (p *SyntaxParser) parseMemParts(tokens []token.Token, m *ast.MemOperand) {
	i := 0
	var disp []token.Token
	first := true
	for i < len(tokens) {
		sign := "+"
		if t := tokens[i]; t.Type == token.TokenPunct && (t.Value == "+" || t.Value == "-") {
			sign = t.Value
			i++
			if i >= len(tokens) {
				break
			}
		}
		if t := tokens[i]; t.Type == token.TokenIdent {
			low := strings.ToLower(t.Value)
			if ri, ok := regTbl.GetReg(low); ok && ri.Kind == 0 {
				i++
				if i+1 < len(tokens) && tokens[i].Type == token.TokenPunct && tokens[i].Value == "*" &&
					tokens[i+1].Type == token.TokenNumber {
					sc, _ := strconv.Atoi(tokens[i+1].Value)
					if m.Index == "" {
						m.Index = low
						m.Scale = sc
					} else if m.Base == "" {
						m.Base = low
					}
					i += 2
				} else {
					if m.Base == "" {
						m.Base = low
					} else if m.Index == "" {
						m.Index = low
						m.Scale = 1
					}
				}
				first = false
				continue
			}
		}
		start := i
		depth := 0
		for i < len(tokens) {
			t := tokens[i]
			if t.Type == token.TokenPunct {
				if t.Value == "(" || t.Value == "[" {
					depth++
				} else if t.Value == ")" || t.Value == "]" {
					depth--
				} else if (t.Value == "+" || t.Value == "-") && depth == 0 && i > start {
					break
				}
			}
			i++
		}
		if sign == "-" {
			disp = append(disp, token.Token{Type: token.TokenPunct, Value: "-"})
		} else if !first && len(disp) > 0 {
			disp = append(disp, token.Token{Type: token.TokenPunct, Value: "+"})
		}
		disp = append(disp, tokens[start:i]...)
		first = false
	}
	if len(disp) > 0 {
		sub := &SyntaxParser{tokens: disp}
		m.Disp = sub.parseExpr()
	}
}
