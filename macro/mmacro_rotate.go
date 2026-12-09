package macro

// rotateIndex 把逻辑索引转换为 rotate 之后的物理索引。
// mac.Rotate 是当前旋转偏移量，rotateIndex 返回 (idx - rotate) mod nparam。
func (m *MMacro) rotateIndex(idx int) int {
	n := len(m.Params)
	if n == 0 {
		return idx
	}
	r := ((idx - m.Rotate) % n + n) % n
	return r
}

// ApplyRotate 修改旋转量。n 为正左移，为负右移。
func (m *MMacro) ApplyRotate(n int) {
	if len(m.Params) == 0 {
		return
	}
	m.Rotate = ((m.Rotate + n) % len(m.Params) + len(m.Params)) % len(m.Params)
}

// RotateParams 直接旋转 Params 切片（另一种实现方式，用于需要物化旋转的场景）
func (m *MMacro) RotateParams(n int) {
	if len(m.Params) == 0 {
		return
	}
	n = ((n % len(m.Params)) + len(m.Params)) % len(m.Params)
	m.Params = append(m.Params[n:], m.Params[:n]...)
}
