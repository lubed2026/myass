package encoder

import (
	"gitee.com/lubed/myass/ast"
)

// encoder/encoder.go
type relDisp struct {
	off    int   // e.buf 中 disp32 的起始偏移
	target int64 // 符号地址（尚未减去 nextIP）
	width int
}

//Encoder 单条指令的机器码生成器
type Encoder struct {
	inst *ast.InstrStmt
	spec ast.InstSpec
	buf  []byte
	rel *relDisp
	Mode   RelocMode // ★ 新增：由调用方在 Encode 前设置
	Relocs []Reloc   // ★ 新增：编码过程中收集
	Bits int //16 / 32 / 64，当前指令的寻址位宽
}

//NewEncoder 创建编码器
func NewEncoder(inst *ast.InstrStmt,m RelocMode,bits int) *Encoder {
	i := ast.CloneInstruction(inst)
	return &Encoder{inst: i,Mode:m,Bits:bits}
}

//Spec 返回选中的编码模板（Encode 成功后可用）
func (e *Encoder) Spec() ast.InstSpec { return e.spec }

//Bytes 返回当前已生成的机器码字节
func (e *Encoder) Bytes() []byte { return e.buf }

//disp32ToBytes 小端输出 int32（纯函数，保留为包级）
func disp32ToBytes(v int32) []byte {
	return []byte{
		byte(v),
		byte(v >> 8),
		byte(v >> 16),
		byte(v >> 24),
	}
}
