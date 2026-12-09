package parser

import (
	"fmt"
	"gitee.com/lubed/myass/token"
)

// ============================================================
// SyntaxParser
// ============================================================

type SyntaxParser struct {
	tokens       []token.Token
	pos          int
	// 流式模式
	in     <-chan token.Token
	buf    []token.Token
	head   int
	closed bool
	errs         []error
	prevNonLocal string
}

func NewSyntaxParser(tokens []token.Token) *SyntaxParser {
	return &SyntaxParser{tokens: tokens}
}

//func (p *SyntaxParser) peek() token.Token {
//	if p.pos >= len(p.tokens) {
//		return token.Token{Type: token.TokenEOF}
//	}
//	return p.tokens[p.pos]
//}
//
//func (p *SyntaxParser) peekType() token.TokenType { return p.peek().Type }
//
//func (p *SyntaxParser) peekAt(n int) token.Token {
//	if p.pos+n >= len(p.tokens) {
//		return token.Token{Type: token.TokenEOF}
//	}
//	return p.tokens[p.pos+n]
//}
//
//func (p *SyntaxParser) next() token.Token {
//	t := p.peek()
//	if t.Type != token.TokenEOF {
//		p.pos++
//	}
//	return t
//}

//func (p *SyntaxParser) accept(typ token.TokenType, v string) bool {
//	t := p.peek()
//	if t.Type == typ && (v == "" || t.Value == v) {
//		p.pos++
//		return true
//	}
//	return false
//}

func (p *SyntaxParser) errorf(format string, args ...interface{}) {
	p.errs = append(p.errs, fmt.Errorf("行%d: %s", p.peek().LogicalLine, fmt.Sprintf(format, args...)))
}

func (p *SyntaxParser) skipToEOL() {
	for {
		t := p.peekType()
		if t == token.TokenEOF || t == token.TokenNewline {
			return
		}
		p.next()
	}
}