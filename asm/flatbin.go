package asm

import (
	"gitee.com/lubed/myass/lexer"
	"gitee.com/lubed/myass/macro"
	"gitee.com/lubed/myass/parser"
	"gitee.com/lubed/myass/token"
)

//FlatBin 平坦二进制
func FlatBin(src string) ([]byte, []error) {
	//词法分析
	lex := lexer.NewLexer(src)
	go lex.Run()
	var tokens []token.Token
	lex.CollectTokens(&tokens)
	//todo:
	//lex.emitFn = func(t token.Token) { tokens = append(tokens, t) }
	//lex.run
	//预处理（宏展开、%if、%rep 等）
	pp := macro.NewPreprocEngine()
	var ppErrs []error
	if tokens, ppErrs = pp.Run(tokens); nil != ppErrs {
		return nil, ppErrs
	}
	//语义分析
	sp := parser.NewSyntaxParser(tokens)
	stmts, spErrs := sp.Parse()
	//汇编
	as := NewBinAss()
	as.pass1(stmts)
	as.layoutSections()
	as.pass2(stmts)
	code := as.Output()
	return code, append(spErrs, as.errs...)
}
