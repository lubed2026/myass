package lexer

import (
	"gitee.com/lubed/myass/token"
)

// TokenizeStream 流式产出 Token，调用方负责关闭 ch。
// Lexer 已有 emitFn 注入设计，这里只做 channel 适配。
func TokenizeStream(src string, ch chan<- token.Token) {
	l := NewLexer(src)
	l.emitFn = func(t token.Token) {
		ch <- t }
	l.run()
}


// TokenizeAll 同步收集所有 Token（小文件首选，零 goroutine 开销）。
func TokenizeAll(src string) []token.Token {
	var out []token.Token
	l := NewLexer(src)
	l.emitFn = func(t token.Token) { out = append(out, t) }
	l.run()
	return out
}
