package parser

import (
	"fmt"
)

// ============================================================
// 寄存器表
// ============================================================

type RegInfo struct {
	Code int
	Size int
	Kind int
}

type RegTable struct {
	tbl map[string]RegInfo
}

func NewRegTable() *RegTable {
	var t = new(RegTable)
	t.init()
	return t
}

func (rt *RegTable) init() {
	rt.tbl = map[string]RegInfo{
		"al": {0, 8, 0}, "cl": {1, 8, 0}, "dl": {2, 8, 0}, "bl": {3, 8, 0},
		"ah": {4, 8, 0}, "ch": {5, 8, 0}, "dh": {6, 8, 0}, "bh": {7, 8, 0},
		"spl": {4, 8, 0}, "bpl": {5, 8, 0}, "sil": {6, 8, 0}, "dil": {7, 8, 0},
		"ax": {0, 16, 0}, "cx": {1, 16, 0}, "dx": {2, 16, 0}, "bx": {3, 16, 0},
		"sp": {4, 16, 0}, "bp": {5, 16, 0}, "si": {6, 16, 0}, "di": {7, 16, 0},
		"eax": {0, 32, 0}, "ecx": {1, 32, 0}, "edx": {2, 32, 0}, "ebx": {3, 32, 0},
		"esp": {4, 32, 0}, "ebp": {5, 32, 0}, "esi": {6, 32, 0}, "edi": {7, 32, 0},
		"rax": {0, 64, 0}, "rcx": {1, 64, 0}, "rdx": {2, 64, 0}, "rbx": {3, 64, 0},
		"rsp": {4, 64, 0}, "rbp": {5, 64, 0}, "rsi": {6, 64, 0}, "rdi": {7, 64, 0},
		"es": {0, 16, 1}, "cs": {1, 16, 1}, "ss": {2, 16, 1},
		"ds": {3, 16, 1}, "fs": {4, 16, 1}, "gs": {5, 16, 1},
	}
	for i := 8; i <= 15; i++ {
		//rt.tbl[fmt.Sprintf("r%d", i)] = RegInfo{i - 8, 64, 0}
		//rt.tbl[fmt.Sprintf("r%dd", i)] = RegInfo{i - 8, 32, 0}
		//rt.tbl[fmt.Sprintf("r%dw", i)] = RegInfo{i - 8, 16, 0}
		//rt.tbl[fmt.Sprintf("r%db", i)] = RegInfo{i - 8, 8, 0}
		rt.tbl[fmt.Sprintf("r%d", i)] = RegInfo{i, 64, 0}
		rt.tbl[fmt.Sprintf("r%dd", i)] = RegInfo{i, 32, 0}
		rt.tbl[fmt.Sprintf("r%dw", i)] = RegInfo{i, 16, 0}
		rt.tbl[fmt.Sprintf("r%db", i)] = RegInfo{i, 8, 0}
	}
	for i := 0; i < 16; i++ {
		rt.tbl[fmt.Sprintf("xmm%d", i)] = RegInfo{i, 128, 3}
		rt.tbl[fmt.Sprintf("ymm%d", i)] = RegInfo{i, 256, 4}
	}
}

func (rt *RegTable) GetReg(n string) (RegInfo, bool) {
	r, ok := rt.tbl[n]
	return r, ok
}

func (rt *RegTable) IsEmpty(r RegInfo) bool {
	return r == RegInfo{}
}

func GetRegInfo(n string)(RegInfo,bool){
	return regTbl.GetReg(n)
}
