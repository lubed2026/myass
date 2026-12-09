package lexer

import (
	"fmt"
	"gitee.com/lubed/myass/token"
	"unicode/utf8"
)

type stateFn func(*Lexer) stateFn

type Lexer struct {
	input       string
	pos         int
	start       int
	line        int
	col         int
	logicalLine int
	tokens      chan token.Token
	//collector   *[]token.Token // 非 nil 时 emit 追加到此，不走 channel
	emitFn func(token.Token)
}

func (l *Lexer)GetChan()chan token.Token{
	return l.tokens
}

func NewLexer(input string) *Lexer {
	return &Lexer{input: input, line: 1, col: 1, logicalLine: 1,tokens: make(chan token.Token, 4096) }
}

func (l *Lexer) CollectTokens(out *[]token.Token) {
	for t := range l.tokens {
		*out = append(*out, t)
	}
}

func (l *Lexer) next() rune {
	if l.pos >= len(l.input) {
		return 0
	}
	b := l.input[l.pos]
	if b < 0x80 {
		l.pos++
		if b == '\n' {
			l.line++
			l.col = 1
		} else {
			l.col++
		}
		return rune(b)
	}
	r, size := utf8.DecodeRuneInString(l.input[l.pos:])
	l.pos += size
	l.col++
	return r
}

func (l *Lexer) peek() rune {
	if l.pos >= len(l.input) {
		return 0
	}
	b := l.input[l.pos]
	if b < 0x80 {
		return rune(b)
	}
	r, _ := utf8.DecodeRuneInString(l.input[l.pos:])
	return r
}

func (l *Lexer) emit(typ token.TokenType) {
	v := string(l.input[l.start:l.pos])
	tok := token.Token{Type: typ, Value: v, Line: l.line, Col: l.col - utf8.RuneCountInString(v), LogicalLine: l.logicalLine}
	//if l.collector != nil {
	//	*l.collector = append(*l.collector, tok)
	//} else {
	//	l.tokens <- tok
	//}
	l.emitFn(tok)
	l.start = l.pos
}

func (l *Lexer) emitValue(typ token.TokenType, v string) {
	tok:=token.Token{Type: typ, Value: v, Line: l.line, Col: l.col - len([]rune(v)), LogicalLine: l.logicalLine}
	//if l.collector != nil {
	//	*l.collector = append(*l.collector, tok)
	//}else {
	//	l.tokens <- tok
	//}
	l.emitFn(tok)
	l.start = l.pos
}

func (l *Lexer) errorf(format string, args ...interface{}) stateFn {
	tok := token.Token{Type: token.TokenError, Value: fmt.Sprintf(format, args...),
		Line: l.line, LogicalLine: l.logicalLine}
	//if l.collector != nil {
	//	*l.collector = append(*l.collector, tok)
	//}else {
	//	l.tokens <- tok
	//}
	l.emitFn(tok)
	// 跳到逻辑行尾，恢复扫描
	for l.peek() != '\n' && l.peek() != 0 {
		l.next()
	}
	if l.peek() == '\n' {
		l.next()
		l.emit(token.TokenNewline)
		l.logicalLine++
	}
	return LexText
}
//TODO:remove
func (l *Lexer) Run() {
	//if l.collector != nil {
	//	for state := lexText; state != nil; {
	//		state = state(l)
	//	}
	//	return
	//}

	defer close(l.tokens)
	for state := LexText; state != nil; {
		state = state(l)
	}
}
func (l *Lexer) run() {
	for state := LexText; state != nil; {
		state = state(l)
	}
}

// 续行与空白
func (l *Lexer) tryCollapseContinuation() bool {
	if l.peek() != '\\' {
		return false
	}
	i := l.pos + 1
	for i < len(l.input) && (l.input[i] == ' ' || l.input[i] == '\t' || l.input[i] == '\r') {
		i++
	}
	if i >= len(l.input) || l.input[i] != '\n' {
		return false
	}
	for l.pos <= i {
		l.next()
	}
	return true
}

func (l *Lexer) skipSpacesAndContinuations() {
	for {
		for l.peek() == ' ' || l.peek() == '\t' || l.peek() == '\r' {
			l.next()
		}
		if !l.tryCollapseContinuation() {
			break
		}
	}
	l.start = l.pos
}

func (l *Lexer) peekAt(off int) rune {
	i := l.pos + off
	if i >= len(l.input) {
		return 0
	}
	b := l.input[i]
	if b < 0x80 {
		return rune(b)
	}
	r, _ := utf8.DecodeRuneInString(l.input[i:])
	return r
}