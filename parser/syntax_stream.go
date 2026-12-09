package parser

import (
	"gitee.com/lubed/myass/token"
	"fmt"
	"gitee.com/lubed/myass/ast"
)
func NewSyntaxParserStream(in <-chan token.Token) *SyntaxParser {
	return &SyntaxParser{in: in}
}

func (p *SyntaxParser) peek() token.Token {
	if p.in != nil {
		p.ensure(1)
		if p.bufLen() == 0 {
			return token.Token{Type: token.TokenEOF}
		}
		return p.buf[p.head]
	}
	if p.pos >= len(p.tokens) {
		return token.Token{Type: token.TokenEOF}
	}
	return p.tokens[p.pos]
}

func (p *SyntaxParser) peekAt(n int) token.Token {
	if p.in != nil {
		p.ensure(n + 1)
		if n >= p.bufLen() {
			return token.Token{Type: token.TokenEOF}
		}
		return p.buf[p.head+n]
	}
	if p.pos+n >= len(p.tokens) {
		return token.Token{Type: token.TokenEOF}
	}
	return p.tokens[p.pos+n]
}

func (p *SyntaxParser) peekType() token.TokenType { return p.peek().Type }

func (p *SyntaxParser) next() token.Token {
	if p.in != nil {
		p.ensure(1)
		if p.bufLen() == 0 {
			return token.Token{Type: token.TokenEOF}
		}
		t := p.buf[p.head]
		p.head++
		p.compactIfNeeded()
		return t
	}
	t := p.peek()
	if t.Type != token.TokenEOF {
		p.pos++
	}
	return t
}

func (p *SyntaxParser) accept(typ token.TokenType, v string) bool {
	t := p.peek()
	if t.Type == typ && (v == "" || t.Value == v) {
		p.next()
		return true
	}
	return false
}

func (p *SyntaxParser) bufLen() int { return len(p.buf) - p.head }

// ensure 保证 buffer 至少 n 个 Token；channel 关闭后补 EOF。
func (p *SyntaxParser) ensure(n int) {
	for p.bufLen() < n && !p.closed {
		t, ok := <-p.in
		if !ok {
			p.closed = true
			for p.bufLen() < n {
				p.buf = append(p.buf, token.Token{Type: token.TokenEOF})
			}
			return
		}
		p.buf = append(p.buf, t)
	}
}

// compactIfNeeded 消费超过 1024 且已消费占多数时压缩 buffer。
func (p *SyntaxParser) compactIfNeeded() {
	if p.head > 1024 && p.head*2 > len(p.buf) {
		n := copy(p.buf, p.buf[p.head:])
		p.buf = p.buf[:n]
		p.head = 0
	}
}

// ParseStream 启动后台 goroutine，逐 Statement 写到返回的 channel。
// channel 在 EOF 或解析崩溃后自动关闭，错误通过 Errors() 获取。
func (p *SyntaxParser) ParseStream() <-chan ast.Statement {
	out := make(chan ast.Statement, 256)
	go func() {
		defer close(out)
		defer func() {
			if r := recover(); r != nil {
				p.errs = append(p.errs, fmt.Errorf("语法解析崩溃: %v", r))
			}
		}()
		for p.peekType() != token.TokenEOF {
			ss := p.parseLogicalLine()
			for _, s := range ss {
				out <- s
			}
		}
	}()
	return out
}