package lexer

import (
	"gitee.com/lubed/myass/token"
	"unicode"
)

// 主状态
func LexText(l *Lexer) stateFn {
	for {
		r := l.peek()
		if r == 0 {
			l.emit(token.TokenEOF)
			return nil
		}
		if r == '\\' {
			if l.tryCollapseContinuation() {
				l.start = l.pos
				continue
			}
			l.next()
			return l.errorf("非法续行符")
		}
		if r == '\n' {
			l.next()
			l.emit(token.TokenNewline)
			l.logicalLine++
			continue
		}
		if r == ' ' || r == '\t' || r == '\r' {
			l.next()
			l.start = l.pos
			continue
		}
		if r == ';' {
			return lexComment
		}
		if r == '%' {
			return lexPercent
		}
		if r == '"' || r == '\'' || r == '`' {
			return lexString
		}
		if unicode.IsLetter(r) || r == '_' || r == '.' || r == '?' || r > 127 {
			return lexIdentifier
		}
		if r == '$' {
			if isIdentStart(l.peekAt(1)) || l.peekAt(1) == '$' {
				l.next()
				return lexIdentifier // $foo / $$ 走标识符
			}
			// 单独的 $，作为标点发出（表达式层识别为 SpecialExpr）
			l.next()
			l.emitValue(token.TokenPunct, "$")
			return LexText
		}
		if unicode.IsDigit(r) {
			return lexNumber
		}
		return lexPunct
	}
}

func lexComment(l *Lexer) stateFn {
	for l.peek() != '\n' && l.peek() != 0 {
		l.next()
	}
	l.emit(token.TokenComment)
	return LexText
}

func lexIdentifier(l *Lexer) stateFn {
	for isIdentPart(l.peek()) {
		l.next()
	}
	l.emit(token.TokenIdent)
	return LexText
}

func isIdentStart(r rune) bool {
	return unicode.IsLetter(r) || r == '_' || r == '.' || r == '?' || r > 127
}

func isIdentPart(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '.' ||
		r == '?' || r == '$' || r == '#' || r == '@' || r == '~' || r > 127
}

func lexString(l *Lexer) stateFn {
	q := l.next()
	for {
		r := l.peek()
		if r == 0 {
			return l.errorf("字符串未闭合")
		}
		if r == '\\' {
			l.next()
			l.next()
			continue
		}
		if r == q {
			l.next()
			l.emit(token.TokenString)
			return LexText
		}
		if r == '\n' {
			return l.errorf("字符串内换行")
		}
		l.next()
	}
}

func lexNumber(l *Lexer) stateFn {
	// 前缀：0x / 0b / 0o
	if l.peek() == '0' {
		l.next()
		switch l.peek() {
		case 'x', 'X':
			l.next()
			for isHexDigit(l.peek()) || l.peek() == '_' {
				l.next()
			}
			l.emit(token.TokenNumber)
			return LexText
		case 'b', 'B':
			l.next()
			for l.peek() == '0' || l.peek() == '1' || l.peek() == '_' {
				l.next()
			}
			l.emit(token.TokenNumber)
			return LexText
		case 'o', 'O':
			l.next()
			for (l.peek() >= '0' && l.peek() <= '7') || l.peek() == '_' {
				l.next()
			}
			l.emit(token.TokenNumber)
			return LexText
		}
	}
	// 十进制 / 十六进制字符序列
	for isHexDigit(l.peek()) || l.peek() == '_' {
		l.next()
	}
	// 后缀：h/H/b/B/o/O/q/Q/d/D
	if isNumSuffix(l.peek()) {
		l.next()
	}
	l.emit(token.TokenNumber)
	return LexText
}

func isHexDigit(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
}

func isNumSuffix(r rune) bool {
	switch r {
	case 'h', 'H', 'b', 'B', 'o', 'O', 'q', 'Q', 'd', 'D':
		return true
	}
	return false
}

func lexPunct(l *Lexer) stateFn {
	r := l.next()
	switch r {
	case ',', '(', ')', '[', ']', '+', '-', '*', '/', ':', '.':
		l.emit(token.TokenPunct)
	default:
		return l.errorf("未知字符 %q", r)
	}
	return LexText
}

