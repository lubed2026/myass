package asm

import (
	"gitee.com/lubed/myass/ef"
)


type BinAss struct {
	ASS
}

func (ba *BinAss) Output() []byte {
	var out []byte
	for _, n := range ba.order {
		if n == ".bss" {
			continue
		}
		out = append(out, ba.sections[n].Data...)
	}
	return out
}


func NewBinAss() *BinAss {
	return &BinAss{
		ASS:ASS{sections: map[string]*ef.Section{},
			symbols:     map[string]*ef.Symbol{},
			globalSet64: map[string]bool{},
		},
	}
}
