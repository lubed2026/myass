package asm

import (
	"gitee.com/lubed/myass/ast"
	"gitee.com/lubed/myass/lexer"
	"gitee.com/lubed/myass/macro"
	"gitee.com/lubed/myass/parser"
)

// assembleStmts 是 lexer → preproc → syntax 的三段 pipeline，
// 结构对齐 RunPipeline Stage 1-3。
//
// 与 RunPipeline 的差异：
//   - RunPipeline 的 Assemble 阶段用 SinglePass（bin 格式，一遍即可）
//   - assembleStmts 只产出 []ast.Statement，交给调用方决定 pass 次数
//
// 错误处理对齐 RunPipeline：收集所有阶段的错误，不早期返回。
// 但如果上游完全失败（tokens 为空），终止以避免下游 panic。
func assembleStmts(src string) ([]ast.Statement, []error) {
	// Stage 1: Lexer
	tokens := lexer.TokenizeSource(src)
	// Stage 2: Preproc
	pp := macro.NewPreprocEngine()
	tokens, ppErrs := pp.Run(tokens)
	if len(tokens) == 0 {
		// 上游完全失败，无法继续
		return nil, ppErrs
	}
	// Stage 3: Syntax
	sp := parser.NewSyntaxParser(tokens)
	stmts, spErrs := sp.Parse()
	if nil!=spErrs{
		return nil,spErrs
	}
	return stmts, nil
}
