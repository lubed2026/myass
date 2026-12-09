package macro

import (
	"fmt"
	"strconv"
	"strings"
	"gitee.com/lubed/myass/token"
)

// MMacro 对应 NASM 的 struct MMacro
type MMacro struct {
	Name              string
	IsCaseInsensitive bool
	ParamMin          int
	ParamMax          int // -1 表示 *
	Greedy            bool // 对应 NASM 的 plus 字段
	Defaults          [][]token.Token
	Body              []token.Token
	CallSite          token.Token

	// 调用时的状态
	Params    [][]token.Token // 实际参数
	ParamLen  []int
	NParam    int
	Rotate    int // NASM 的 rotate 字段
	Unique    int // NASM 的 unique 字段
	InProgress bool
}

// ParseMMacroDef 从 tokens[start] 开始解析多行宏定义。
// 调用前 tokens[start] 应为 TokenMacroName。
func ParseMMacroDef(tokens []token.Token, start int, isCI bool, errs *[]error) (*MMacro, int) {
	i := start
	if i >= len(tokens) || tokens[i].Type != token.TokenMacroName {
		*errs = append(*errs, fmt.Errorf("宏名缺失"))
		return nil, i
	}
	nameTok := tokens[i]
	i++

	if i >= len(tokens) || tokens[i].Type != token.TokenParamCount {
		*errs = append(*errs, fmt.Errorf("宏 %s: 参数范围缺失", nameTok.Value))
		return nil, i
	}
	rangeTok := tokens[i]
	min, max, greedy, err := ParseParamRange(rangeTok.Value)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("宏 %s: %v", nameTok.Value, err))
		return nil, i
	}
	i++

	// 默认参数：逗号分隔，括号深度内不拆分
	defaults, next := collectDefaults(tokens, i, errs)
	i = next

	// 宏体：到 %endmacro
	var body []token.Token
	depth := 1
	for i < len(tokens) && depth > 0 {
		tok := tokens[i]
		if tok.Type == token.TokenEOF {
			*errs = append(*errs, fmt.Errorf("宏 %s 缺少 %%endmacro", nameTok.Value))
			break
		}
		if tok.Type == token.TokenDirective {
			if tok.Value == "%macro" || tok.Value == "%imacro" {
				depth++
			} else if tok.Value == "%endmacro" {
				depth--
				if depth == 0 {
					i++
					break
				}
			}
		}
		body = append(body, tok)
		i++
	}

	return &MMacro{
		Name: nameTok.Value, IsCaseInsensitive: isCI,
		ParamMin: min, ParamMax: max, Greedy: greedy,
		Defaults: defaults, Body: body, CallSite: nameTok,
	}, i
}

func ParseParamRange(s string) (min, max int, greedy bool, err error) {
	if strings.HasSuffix(s, "+") {
		greedy = true
		s = s[:len(s)-1]
	}
	if strings.Contains(s, "-") {
		parts := strings.SplitN(s, "-", 2)
		lo, e1 := strconv.Atoi(parts[0])
		if e1 != nil {
			return 0, 0, false, fmt.Errorf("非法参数范围 %q", s)
		}
		min = lo
		if parts[1] == "*" {
			max = -1
		} else {
			hi, e2 := strconv.Atoi(parts[1])
			if e2 != nil {
				return 0, 0, false, fmt.Errorf("非法参数范围 %q", s)
			}
			max = hi
		}
	} else {
		n, e := strconv.Atoi(s)
		if e != nil {
			return 0, 0, false, fmt.Errorf("非法参数范围 %q", s)
		}
		min, max = n, n
	}
	if max >= 0 && min > max {
		return 0, 0, false, fmt.Errorf("参数范围下界大于上界 %q", s)
	}
	return
}

// collectDefaults 收集默认参数，返回 Token 切片和下一个位置。
func collectDefaults(tokens []token.Token, i int, errs *[]error) ([][]token.Token, int) {
	var defaults [][]token.Token
	var current []token.Token
	depth := 0
	for i < len(tokens) {
		tok := tokens[i]
		if tok.Type == token.TokenNewline || tok.Type == token.TokenEOF {
			if len(current) > 0 {
				defaults = append(defaults, current)
			}
			if tok.Type == token.TokenNewline {
				i++
			}
			break
		}
		if tok.Type == token.TokenPunct {
			switch tok.Value {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				depth--
			case ",":
				if depth == 0 {
					if len(current) == 0 {
						*errs = append(*errs, fmt.Errorf("空默认参数"))
					}
					defaults = append(defaults, current)
					current = nil
					i++
					continue
				}
			}
		}
		current = append(current, tok)
		i++
	}
	return defaults, i
}
