package lexer

import (
	"gitee.com/lubed/myass/token"
)

// TokenizeSource 同步执行词法分析，避免 channel 跨 goroutine 开销。
func TokenizeSource(src string) []token.Token {
	lex := NewLexer(src)
	go lex.Run()
	var tokens []token.Token
	lex.CollectTokens(&tokens)
	return tokens
	//l := NewLexer(src)
	//var out []token.Token
	//l.collector = &out
	//for state := lexText; state != nil; {
	//	state = state(l)
	//}
	//return out
}