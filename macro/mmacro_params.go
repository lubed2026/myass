package macro

import (
	"fmt"
	"strconv"
	"strings"
	"gitee.com/lubed/myass/token"
)

// ExpandMMacParams 替换宏体中的 %n / %0 / %+n / %-n / %00 / %%label / %{x:y}。
// 对应 NASM 的 expand_mmac_params。
func ExpandMMacParams(tokens []token.Token, mac *MMacro, errs *[]error) []token.Token {
	if mac == nil {
		return tokens
	}
	var out []token.Token
	for _, tok := range tokens {
		switch tok.Type {
		case token.TokenParamRef:
			out = append(out, expandParamRef(tok, mac, errs)...)
		case token.TokenParamRange:
			out = append(out, expandParamRange(tok, mac, errs)...)
		case token.TokenLocalLabel:
			out = append(out, token.Token{
				Type: token.TokenIdent,
				Value: fmt.Sprintf("..@%d.%s", mac.Unique,
					strings.TrimPrefix(tok.Value, "%%")),
				Line: tok.Line, LogicalLine: tok.LogicalLine,
			})
		default:
			out = append(out, tok)
		}
	}
	return out
}

// expandParamRef 处理 %0 / %00 / %n / %+n / %-n。
func expandParamRef(tok token.Token, mac *MMacro, errs *[]error) []token.Token {
	v := tok.Value
	if v == "%0" {
		return []token.Token{{Type: token.TokenNumber, Value: strconv.Itoa(mac.NParam),
			Line: tok.Line, LogicalLine: tok.LogicalLine}}
	}
	if v == "%00" {
		// NASM: %00 返回宏调用前的标签
		return []token.Token{{Type: token.TokenIdent, Value: mac.CallSite.Value,
			Line: tok.Line, LogicalLine: tok.LogicalLine}}
	}

	neg := false
	rest := v[1:]
	if rest[0] == '+' {
		rest = rest[1:]
	} else if rest[0] == '-' {
		neg = true
		rest = rest[1:]
	}
	n, err := strconv.Atoi(rest)
	if err != nil || n <= 0 {
		*errs = append(*errs, fmt.Errorf("逻辑行 %d: 非法参数引用 %s", tok.LogicalLine, v))
		return nil
	}

	var idx int
	if neg {
		idx = mac.NParam - n // %-1 → 最后一个参数
	} else {
		idx = n - 1 // %1 → 第一个参数
	}
	idx = mac.rotateIndex(idx) // 应用 %rotate

	if idx < 0 || idx >= len(mac.Params) {
		*errs = append(*errs, fmt.Errorf("逻辑行 %d: 参数引用 %s 越界", tok.LogicalLine, v))
		return nil
	}

	if neg {
		// %-n 在 NASM 中也用于条件码反转，但纯参数引用时就是取倒数第 n 个
		return dupTokens(mac.Params[idx])
	}
	if strings.HasPrefix(v, "%+") {
		// %+n 用于条件码验证，纯参数引用时返回原值
		return dupTokens(mac.Params[idx])
	}
	return dupTokens(mac.Params[idx])
}

// expandParamRange 处理 %{x:y}，支持正负索引和反向范围。
func expandParamRange(tok token.Token, mac *MMacro, errs *[]error) []token.Token {
	inner := strings.TrimSuffix(strings.TrimPrefix(tok.Value, "%{"), "}")
	parts := strings.Split(inner, ":")
	if len(parts) != 2 {
		*errs = append(*errs, fmt.Errorf("逻辑行 %d: 非法参数范围 %s", tok.LogicalLine, tok.Value))
		return nil
	}
	x, e1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	y, e2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if e1 != nil || e2 != nil {
		*errs = append(*errs, fmt.Errorf("逻辑行 %d: 非法参数范围 %s", tok.LogicalLine, tok.Value))
		return nil
	}

	ix := toParamIndex(x, mac.NParam)
	iy := toParamIndex(y, mac.NParam)
	if ix < 0 || iy < 0 || ix >= len(mac.Params) || iy >= len(mac.Params) {
		*errs = append(*errs, fmt.Errorf("逻辑行 %d: 参数范围越界 %s", tok.LogicalLine, tok.Value))
		return nil
	}
	// 应用 rotate
	ix = mac.rotateIndex(ix)
	iy = mac.rotateIndex(iy)
	if ix < 0 || ix >= len(mac.Params) || iy < 0 || iy >= len(mac.Params) {
		*errs = append(*errs, fmt.Errorf("逻辑行 %d: 参数范围 rotate 后越界", tok.LogicalLine))
		return nil
	}

	step := 1
	if ix > iy {
		step = -1
	}
	var out []token.Token
	first := true
	for i := ix; ; i += step {
		if !first {
			out = append(out, token.Token{Type: token.TokenPunct, Value: ",",
				Line: tok.Line, LogicalLine: tok.LogicalLine})
		}
		first = false
		out = append(out, dupTokens(mac.Params[i])...)
		if i == iy {
			break
		}
	}
	return out
}

func toParamIndex(n int, argc int) int {
	if n > 0 {
		return n - 1
	}
	if n < 0 {
		return argc + n
	}
	return -1
}
