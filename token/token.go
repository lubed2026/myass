package token

import "fmt"

type TokenType int

const (
	TokenError TokenType = iota
	TokenEOF
	TokenNewline
	TokenComment
	TokenDirective
	TokenMacroName
	TokenParamCount
	TokenParamDefault
	TokenParamRef   // %1, %0, %-1, %+1
	TokenParamRange // %{x:y}
	TokenLocalLabel // %%label
	TokenIndirect   // %[...]
	TokenIdent
	TokenNumber
	TokenString
	TokenPunct
)

type Token struct {
	Type        TokenType
	Value       string
	Line        int
	Col         int
	LogicalLine int
	SpaceBefore bool // 与前一个 Token 之间是否有空白
}

func (t Token) String() string {
	return fmt.Sprintf("%-16s %-24q 行 %d", tokenName(t.Type), t.Value, t.LogicalLine)
}

func tokenName(t TokenType) string {
	names := map[TokenType]string{
		TokenError: "Error", TokenEOF: "EOF", TokenNewline: "Newline",
		TokenComment: "Comment", TokenDirective: "Directive", TokenMacroName: "MacroName",
		TokenParamCount: "ParamCount", TokenParamDefault: "ParamDefault",
		TokenParamRef: "ParamRef", TokenParamRange: "ParamRange",
		TokenLocalLabel: "LocalLabel", TokenIndirect: "Indirect",
		TokenIdent: "Ident", TokenNumber: "Number", TokenString: "String",
		TokenPunct: "Punct",
	}
	return names[t]
}