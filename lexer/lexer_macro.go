package lexer

import (
	"gitee.com/lubed/myass/token"
	"unicode"
	"strings"
)

func lexPercent(l *Lexer) stateFn {
	l.next()
	if l.peek() == '{' {
		return lexParamRange
	}
	if l.peek() == '[' {
		return lexIndirect
	}
	if l.peek() == '%' {
		l.next()
		for isIdentPart(l.peek()) {
			l.next()
		}
		l.emit(token.TokenLocalLabel)
		return LexText
	}
	if l.peek() == '+' || l.peek() == '-' {
		l.next()
		if unicode.IsDigit(l.peek()) {
			for unicode.IsDigit(l.peek()) {
				l.next()
			}
			l.emit(token.TokenParamRef)
			return LexText
		}
		return l.errorf("%%±后必须跟数字")
	}
	if unicode.IsDigit(l.peek()) {
		for unicode.IsDigit(l.peek()) {
			l.next()
		}
		l.emit(token.TokenParamRef)
		return LexText
	}
	for unicode.IsLetter(l.peek()) || l.peek() == '_' {
		l.next()
	}
	word := string(l.input[l.start:l.pos])
	l.emit(token.TokenDirective)
	if word == "%macro" || word == "%imacro" {
		return lexMacroHeader
	}
	return LexText
}

func lexParamRange(l *Lexer) stateFn {
	l.next()
	for {
		r := l.peek()
		if r == 0 {
			return l.errorf("%%{未闭合")
		}
		if r == '}' {
			l.next()
			l.emit(token.TokenParamRange)
			return LexText
		}
		if unicode.IsDigit(r) || r == '-' || r == '+' || r == ':' || r == ',' {
			l.next()
			continue
		}
		return l.errorf("%%{...}非法字符")
	}
}

func lexIndirect(l *Lexer) stateFn {
	l.next()
	depth := 1
	for depth > 0 {
		r := l.peek()
		if r == 0 {
			return l.errorf("%%[未闭合")
		}
		if r == ']' {
			l.next()
			depth--
			continue
		}
		if r == '%' && l.peekAt(1) == '[' {
			l.next()
			l.next()
			depth++
			continue
		}
		l.next()
	}
	l.emit(token.TokenIndirect)
	return LexText
}

func lexMacroHeader(l *Lexer) stateFn {
	l.skipSpacesAndContinuations()
	if !isIdentStart(l.peek()) {
		return l.errorf("宏名缺失")
	}
	for isIdentPart(l.peek()) {
		l.next()
	}
	l.emit(token.TokenMacroName)

	l.skipSpacesAndContinuations()
	start := l.pos
	if !unicode.IsDigit(l.peek()) {
		return l.errorf("缺少参数范围")
	}
	for unicode.IsDigit(l.peek()) {
		l.next()
	}
	if l.peek() == '-' {
		l.next()
		if l.peek() == '*' {
			l.next()
		} else if unicode.IsDigit(l.peek()) {
			for unicode.IsDigit(l.peek()) {
				l.next()
			}
		} else {
			return l.errorf("非法参数范围")
		}
	}
	if l.peek() == '+' {
		l.next()
	}
	l.emitValue(token.TokenParamCount, string(l.input[start:l.pos]))

	for {
		l.skipSpacesAndContinuations()
		if l.peek() == '\n' {
			l.next()
			l.emit(token.TokenNewline)
			l.logicalLine++
			return LexText
		}
		if l.peek() == 0 {
			return LexText
		}
		if l.peek() == ',' {
			l.next()
			l.emit(token.TokenPunct)
			continue
		}
		var sb strings.Builder
		for {
			r := l.peek()
			if r == ',' || r == '\n' || r == 0 {
				break
			}
			if r == '\\' && l.tryCollapseContinuation() {
				continue
			}
			sb.WriteRune(l.next())
		}
		v := strings.TrimSpace(sb.String())
		if v != "" {
			l.emitValue(token.TokenParamDefault, v)
		}
	}
}
