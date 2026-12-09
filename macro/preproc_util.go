package macro

import (
    "fmt"
	"strconv"
	"strings"
)

func ParseNum(s string) (int64, error) {
	s = strings.ReplaceAll(s, "_", "")
	if s == "" {
		return 0, fmt.Errorf("空数字")
	}
	// 前缀：0x / 0b / 0o
	if len(s) >= 2 && s[0] == '0' {
		switch s[1] {
		case 'x', 'X':
			if len(s) == 2 {
				return 0, nil
			}
			return strconv.ParseInt(s[2:], 16, 64)
		case 'b', 'B':
			if len(s) == 2 {
				return 0, nil
			}
			return strconv.ParseInt(s[2:], 2, 64)
		case 'o', 'O':
			if len(s) == 2 {
				return 0, nil
			}
			return strconv.ParseInt(s[2:], 8, 64)
		}
	}
	// 后缀：h / b / o|q / d
	last := s[len(s)-1]
	switch last {
	case 'h', 'H':
		if len(s) < 2 {
			return 0, fmt.Errorf("非法数字 %q", s)
		}
		return strconv.ParseInt(s[:len(s)-1], 16, 64)
	case 'b', 'B':
		if len(s) < 2 {
			return 0, fmt.Errorf("非法数字 %q", s)
		}
		return strconv.ParseInt(s[:len(s)-1], 2, 64)
	case 'o', 'O', 'q', 'Q':
		if len(s) < 2 {
			return 0, fmt.Errorf("非法数字 %q", s)
		}
		return strconv.ParseInt(s[:len(s)-1], 8, 64)
	case 'd', 'D':
		if len(s) < 2 {
			return 0, fmt.Errorf("非法数字 %q", s)
		}
		return strconv.ParseInt(s[:len(s)-1], 10, 64)
	}
	return strconv.ParseInt(s, 10, 64)
}
