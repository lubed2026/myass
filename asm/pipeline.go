package asm

import (
	"gitee.com/lubed/myass/ast"
	"gitee.com/lubed/myass/lexer"
	"gitee.com/lubed/myass/macro"
	"gitee.com/lubed/myass/parser"
	"gitee.com/lubed/myass/encoder"
	"gitee.com/lubed/myass/token"
	"gitee.com/lubed/myass/ef"
)

// assembleStmtsStream 用 pipeline 产出 []Statement。
// Stage 1-3 三段并发，Stage 4 在主 goroutine 收集。
func assembleStmtsStream(src string) ([]ast.Statement, []error) {
	tokenCh := make(chan token.Token, 4096)
	preprocCh := make(chan token.Token, 4096)

	// Stage 1: Lexer
	go func() {
		defer close(tokenCh)
		lexer.TokenizeStream(src, tokenCh)
	}()
	// Stage 2: Preproc
	pp := macro.NewPreprocEngine()
	go func() {
		defer close(preprocCh)
		pp.RunStream(tokenCh, preprocCh)
	}()
	// Stage 3: Syntax
	sp := parser.NewSyntaxParserStream(preprocCh)
	stmtCh := sp.ParseStream()
	// Stage 4: 物化 stmts（ELF EXEC 两遍扫描需要）
	var stmts []ast.Statement
	for s := range stmtCh {
		stmts = append(stmts, s)
	}
	var errs []error
	errs = append(errs, pp.Errors()...)
	//errs = append(errs, sp.Errors()...)
	return stmts, errs
}

// AssembleELF 源码 → ELF64 EXEC 字节流。
// 用流式 pipeline 生成 stmts，再走 pass1 + layoutSectionsELF + pass2。
func AssembleELF(src string, bits int) ([]byte, []error) {
	stmts, stageErrs := assembleStmtsStream(src)

	as := NewElfAss()
	as.bits = bits
	as.pass1(stmts)
	as.layoutSectionsELF()
	as.pass2(stmts)

	data, err := as.buildELF()
	if err != nil {
		return nil, append(stageErrs, as.errs...)
	}
	return data, append(stageErrs, as.errs...)
}

// AssembleELF64 源码 → ELF64 ET_REL。
func AssembleELF64(src string, bits int) ([]byte, []error) {
	stmts, stageErrs := assembleStmtsStream(src)

	as := NewElf64Ass()
	as.bits = bits
	as.secRelocs = map[string][]RawReloc{}
	as.pass1(stmts)
	as.relocs64 = map[string][]ef.Elf64Rela{}

	// 预建 ctx
	c := NewElf64Ctx()
	for _, name := range as.order {
		c.secNames = append(c.secNames, name)
		c.secIndex[name] = len(c.secNames) - 1
	}

	// ★ 2.1 节符号（SECTION，全部 LOCAL）
	for _, name := range as.order {
		c.AddSymbol("", name, 0, ef.STB_LOCAL64, ef.STT_SECTION64)
	}

	// ★ 2.2 具名 LOCAL 符号
	for name, sym := range as.symbols {
		if !sym.Defined {
			continue // 未定义符号放到 GLOBAL 轮
		}
		if !as.isGlobal(name) {
			c.AddSymbol(name, sym.Section, uint64(sym.Offset), ef.STB_LOCAL64, ef.STT_NOTYPE64)
		}
	}

	// ★ 2.3 记录 firstGlobal = LOCAL 符号总数
	c.firstGlobal = len(c.syms)

	// ★ 2.4 具名 GLOBAL 符号 + 未定义符号
	for name, sym := range as.symbols {
		if !sym.Defined {
			c.AddSymbol(name, "", 0, ef.STB_GLOBAL64, ef.STT_NOTYPE64)
			continue
		}
		if as.isGlobal(name) {
			c.AddSymbol(name, sym.Section, uint64(sym.Offset), ef.STB_GLOBAL64, ef.STT_NOTYPE64)
		}
	}

	as.preCtx64 = c
	as.layoutSections()
	as.pass2EL64(stmts)
	data, err := as.buildELF64()
	if err != nil {
		return nil, append(stageErrs, as.errs...)
	}
	return data, append(stageErrs, as.errs...)
}

// AssembleELF32 源码 → ELF32 可重定位目标文件
func AssembleELF32(src string,bits int) ([]byte, []error) {
	stmts, stageErrs := assembleStmtsStream(src)
	as := NewElf32Ass()
	as.bits=bits
	as.pass1(stmts)

	// 预建 ctx：注册所有节和符号，供 pass2EL32 查索引
	c := NewElf32Ctx()
	for _, name := range as.order {
		c.secNames = append(c.secNames, name)
		c.secIndex[name] = len(c.secNames) - 1
	}

	// 2. 注册符号：先 LOCAL 后 GLOBAL（ELF 规范要求）
	for _, name := range as.order {
		c.AddSymbol(name, name, 0, ef.STB_LOCAL, ef.STT_SECTION)
	}

	// 2.1 具名 LOCAL 符号
	for name, sym := range as.symbols {
		if !sym.Defined {
			continue // 未定义符号（extern）放到 GLOBAL 轮
		}
		if !as.isGlobal(name) {
			c.AddSymbol(name, sym.Section, uint32(sym.Offset), ef.STB_LOCAL, ef.STT_NOTYPE)
		}
	}

	// 2.2 记录 firstGlobal = LOCAL 符号总数
	firstGlobal := len(c.syms)

	// 2.3 具名 GLOBAL 符号 + 未定义符号
	for name, sym := range as.symbols {
		if !sym.Defined {
			c.AddSymbol(name, "", 0, ef.STB_GLOBAL, ef.STT_NOTYPE)
			continue
		}
		if as.isGlobal(name) {
			c.AddSymbol(name, sym.Section, uint32(sym.Offset), ef.STB_GLOBAL, ef.STT_NOTYPE)
		}
	}

	c.firstGlobal = firstGlobal
	as.preCtx32 = c
	as.layoutSections()
	as.pass2EL32(stmts)

	data, err := as.buildELF32()

	if err != nil {
		return nil, append(stageErrs, as.errs...)
	}
	return data, append(stageErrs, as.errs...)
}

// AssembleCOFF 源码 → COFF OBJ。
func AssembleCOFF(src string, machine uint16, is64 bool) ([]byte, []error) {
	stmts, stageErrs := assembleStmtsStream(src)

	as := NewCoffAss()
	if is64 {
		as.bits = 64
	} else {
		as.bits = 32
	}
	as.secRelocs = map[string][]RawReloc{}
	as.pass1(stmts)
	as.layoutSections()

	var mode encoder.RelocMode
	if is64 {
		mode = encoder.RelocCOFF64
	} else {
		mode = encoder.RelocCOFF32
	}
	as.pass2Reloc(stmts, mode)

	data, err := as.buildCOFF(machine, is64)
	if err != nil {
		return nil, append(stageErrs, as.errs...)
	}
	return data, append(stageErrs, as.errs...)
}
