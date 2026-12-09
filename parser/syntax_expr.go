package parser

import (
	"gitee.com/lubed/myass/token"
	"gitee.com/lubed/myass/macro"
	"gitee.com/lubed/myass/ast"
)


// ============================================================
// 表达式
// ============================================================

var exprPrec = map[string]int{
	"|": 1, "^": 2, "&": 3, "<<": 4, ">>": 4,
	"+": 5, "-": 5, "*": 6, "/": 6, "%": 6,
}

func (p *SyntaxParser) parseExpr() ast.Expression { return p.parseBinary(0) }

func (p *SyntaxParser) parseBinary(min int) ast.Expression {
	l := p.parseUnary()
	if l == nil {
		return nil
	}
	for {
		t := p.peek()
		if t.Type != token.TokenPunct {
			break
		}
		prec, ok := exprPrec[t.Value]
		if !ok || prec < min {
			break
		}
		p.next()
		r := p.parseBinary(prec + 1)
		if r == nil {
			p.errorf("运算符 %s 缺少右操作数", t.Value)
			return l
		}
		l = &ast.BinaryExpr{Op: t.Value, L: l, R: r}
	}
	return l
}

func (p *SyntaxParser) parseUnary() ast.Expression {
	if t := p.peek(); t.Type == token.TokenPunct && (t.Value == "-" || t.Value == "+" || t.Value == "~") {
		p.next()
		x := p.parseUnary()
		if x == nil {
			p.errorf("一元运算符缺少操作数")
			return nil
		}
		return &ast.UnaryExpr{Op: t.Value, X: x}
	}
	return p.parsePrimary()
}

func (p *SyntaxParser) parsePrimary() ast.Expression {
	t := p.peek()
	switch t.Type {
	case token.TokenNumber:
		p.next()
		v, err := macro.ParseNum(t.Value)
		if err != nil {
			p.errorf("非法数字 %q", t.Value)
			return nil
		}
		return &ast.IntLit{Value: v}
	case token.TokenIdent:
		p.next()
		if t.Value == "$$" {
			return &ast.SpecialExpr{Kind: 2}
		}
		if t.Value == "$" {
			return &ast.SpecialExpr{Kind: 1}
		}
		return &ast.IdentExpr{Name: t.Value}
	case token.TokenString:
		p.next()
		raw := t.Value
		if len(raw) < 2 {
			return nil
		}
		var v int64
		for _, r := range []rune(raw[1 : len(raw)-1]) {
			v = v<<8 | int64(byte(r))
		}
		return &ast.CharLit{Value: v}
	case token.TokenPunct:
		if t.Value == "(" {
			p.next()
			e := p.parseExpr()
			if !p.accept(token.TokenPunct, ")") {
				p.errorf("括号未闭合")
			}
			return e
		}
		if t.Value == "$" {
			p.next()
			return &ast.SpecialExpr{Kind: 1}
		}
	}
	return nil
}