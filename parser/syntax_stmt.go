package parser

import (
	"gitee.com/lubed/myass/token"
	"strings"
	"gitee.com/lubed/myass/ast"
)


var instrPrefixes = map[string]bool{
	"lock": true, "rep": true, "repe": true, "repz": true,
	"repne": true, "repnz": true, "o16": true, "o32": true, "o64": true,
	"a16": true, "a32": true, "a64": true,
}

var dataDirectives = map[string]int{
	"db": 1, "dw": 2, "dd": 4, "dq": 8, "dt": 10, "do": 16, "dy": 32, "dz": 64,
}

var resDirectives = map[string]int{
	"resb": 1, "resw": 2, "resd": 4, "resq": 8, "rest": 10, "reso": 16, "resy": 32, "resz": 64,
}

var knownMnemonics = map[string]bool{
	"mov": true, "add": true, "sub": true, "cmp": true,
	"and": true, "or": true, "xor": true,
	"inc": true, "dec": true, "neg": true, "not": true,
	"push": true, "pop": true,
	"jmp": true, "je": true, "jz": true, "jne": true, "jnz": true,
	"jl": true, "jle": true, "jg": true, "jge": true,
	"ja": true, "jb": true, "jae": true, "jbe": true,
	"jc": true, "jnc": true,
	"call": true, "ret": true, "nop": true,
	"shl": true, "shr": true, "lea": true,
	"int": true,"syscall": true,
}

func isKnownKeyword(s string) bool {
	low := strings.ToLower(s)
	if _, ok := dataDirectives[low]; ok { return true }
	if _, ok := resDirectives[low]; ok { return true }
	if instrPrefixes[low] { return true }
	if knownMnemonics[low] { return true }
	switch low {
	case "section", "segment", "global", "extern", "times", "align", "alignb":
		return true
	}
	return false
}

func (p *SyntaxParser) Parse() ([]ast.Statement, []error) {
	var stmts []ast.Statement
	for p.peekType() != token.TokenEOF {
		stmts = append(stmts, p.parseLogicalLine()...)
	}
	return stmts, p.errs
}

func (p *SyntaxParser) parseLogicalLine() []ast.Statement {
	// ★ 跳过注释
	for p.peekType() == token.TokenComment {
		p.next()
	}

	if p.accept(token.TokenNewline, "") {
		return nil
	}
	if p.peekType() == token.TokenEOF {
		return nil
	}
	var stmts []ast.Statement
	//line := p.peek().LogicalLine

	for {
		tok := p.peek()
		if tok.Type != token.TokenIdent || isKnownKeyword(tok.Value) {
			break
		}
		next := p.peekAt(1)
		if next.Type == token.TokenPunct && next.Value == ":" {
			p.next()
			p.next()
			stmts = append(stmts, p.makeLabel(tok))
			continue
		}
		if next.Type == token.TokenNewline || next.Type == token.TokenEOF {
			p.next()
			stmts = append(stmts, p.makeLabel(tok))
			continue
		}
		if next.Type == token.TokenIdent || next.Type == token.TokenDirective {
			p.next()
			stmts = append(stmts, p.makeLabel(tok))
			continue
		}
		break
	}

	if p.peekType() == token.TokenNewline {
		p.next()
		if len(stmts) == 0 {
			stmts = append(stmts, &ast.EmptyStmt{})
		}
		return stmts
	}
	if p.peekType() == token.TokenEOF {
		return stmts
	}
	// Label: equ expr  →  合并为 EquStmt
	if p.peekType() == token.TokenIdent && strings.ToLower(p.peek().Value) == "equ" && len(stmts) > 0 {
		if lbl, ok := stmts[len(stmts)-1].(*ast.LabelStmt); ok {
			stmts = stmts[:len(stmts)-1]
			p.next() // 消耗 equ
			e := p.parseExpr()
			p.skipToEOL()
			stmts = append(stmts, &ast.EquStmt{Name: lbl.Name, Value: e, Line: lbl.Line})
			p.accept(token.TokenNewline, "")
			return stmts
		}
	}
	if body := p.parseBody(); body != nil {
		stmts = append(stmts, body)
	}
	//行尾注释
	for p.peekType() == token.TokenComment {
		p.next()
	}
	p.accept(token.TokenNewline, "")
	return stmts
}

func (p *SyntaxParser) makeLabel(tok token.Token) *ast.LabelStmt {
	name := tok.Value
	if strings.HasPrefix(name, ".") && len(name) > 1 {
		name = p.prevNonLocal + name
	} else {
		p.prevNonLocal = name
	}
	return &ast.LabelStmt{Name: name, Line: tok.LogicalLine}
}

func (p *SyntaxParser) parseBody() ast.Statement {
	tok := p.peek()
	line := tok.LogicalLine
	if tok.Type == token.TokenDirective {
		p.skipToEOL()
		return nil
	}
	if tok.Type != token.TokenIdent {
		p.errorf("无法识别语句")
		p.skipToEOL()
		return nil
	}
	low := strings.ToLower(tok.Value)
	// ★ 汇编模式 / 默认寻址 / CPU 伪指令：跳过整行
	if low == "bits" || low == "default" || low == "cpu" {
		p.skipToEOL()
		return nil
	}
	switch low {
	case "section", "segment":
		p.next()
		nt := p.next()
		if nt.Type != token.TokenIdent {
			p.errorf("段名缺失")
			return nil
		}
		p.skipToEOL()
		return &ast.SectionStmt{Name: nt.Value}
	case "global", "extern":
		return p.parseGlobalExtern(low == "global")
	case "times":
		return p.parseTimes(line)
	case "align", "alignb":
		p.next()
		e := p.parseExpr()
		p.skipToEOL()
		return &ast.AlignStmt{Bound: e, Line: line}
	}
	if sz, ok := dataDirectives[low]; ok {
		p.next()
		return p.parseData(sz, line)
	}
	if sz, ok := resDirectives[low]; ok {
		p.next()
		e := p.parseExpr()
		p.skipToEOL()
		return &ast.ResStmt{Size: sz, Count: e, Line: line}
	}
	return p.parseInstruction(line)
}

func (p *SyntaxParser) parseGlobalExtern(isGlobal bool) ast.Statement {
	p.next()
	var names []string
	for {
		t := p.next()
		if t.Type != token.TokenIdent {
			break
		}
		names = append(names, t.Value)
		if !p.accept(token.TokenPunct, ",") {
			break
		}
	}
	p.skipToEOL()
	if isGlobal {
		return &ast.GlobalStmt{Names: names}
	}
	return &ast.ExternStmt{Names: names}
}

func (p *SyntaxParser) parseTimes(line int) ast.Statement {
	p.next()
	c := p.parseExpr()
	var body ast.Statement
	if t := p.peek(); t.Type == token.TokenIdent {
		low := strings.ToLower(t.Value)
		if sz, ok := dataDirectives[low]; ok {
			p.next()
			body = p.parseData(sz, line)
		} else {
			body = p.parseInstruction(line)
		}
	}
	p.skipToEOL()
	return &ast.TimesStmt{Count: c, Body: body, Line: line}
}

func (p *SyntaxParser) parseData(size, line int) ast.Statement {
	var items []ast.DataItem
	for {
		tok := p.peek()
		if tok.Type == token.TokenString {
			p.next()
			raw := tok.Value
			if len(raw) >= 2 {
				raw = raw[1 : len(raw)-1]
			}
			items = append(items, ast.DataItem{Str: raw})
		} else {
			e := p.parseExpr()
			if e == nil {
				break
			}
			items = append(items, ast.DataItem{Expr: e})
		}
		if !p.accept(token.TokenPunct, ",") {
			break
		}
	}
	return &ast.DataStmt{Size: size, Items: items, Line: line}
}

func (p *SyntaxParser) parseInstruction(line int) ast.Statement {
	var prefixes []string
	for {
		t := p.peek()
		if t.Type != token.TokenIdent {
			break
		}
		if instrPrefixes[strings.ToLower(t.Value)] {
			prefixes = append(prefixes, strings.ToLower(t.Value))
			p.next()
			continue
		}
		break
	}
	m := p.next()
	if m.Type != token.TokenIdent {
		p.errorf("助记符缺失")
		p.skipToEOL()
		return nil
	}
	var ops []ast.Operand
	for {
		if p.peekType() == token.TokenNewline || p.peekType() == token.TokenEOF {
			break
		}
		op := p.parseOperand()
		if op == nil {
			break
		}
		ops = append(ops, op)
		if !p.accept(token.TokenPunct, ",") {
			break
		}
	}
	return &ast.InstrStmt{
		Prefixes: prefixes, Mnemonic: strings.ToLower(m.Value),
		Operands: ops, Line: line,
	}
}