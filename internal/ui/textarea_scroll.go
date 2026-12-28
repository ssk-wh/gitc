package ui

import (
	"reflect"
	"unsafe"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
)

// defaultTextAreaRows 是多行提交信息编辑器的默认可视行数。
const defaultTextAreaRows = 12

// textAreaRows 返回当前终端下多行编辑器可用高度：默认 12 行，
// 终端过矮时收缩，保证弹窗（标题+边框+按钮等固定 7 行）不超出屏幕。
func (a *App) textAreaRows() int {
	rows := defaultTextAreaRows
	if a.height > 0 {
		if max := a.height - 7; rows > max {
			rows = max
		}
	}
	if rows < 1 {
		rows = 1
	}
	return rows
}

// textAreaViewport 返回 bubbles textarea 内部 viewport 指针。
// textarea 未导出其 viewport，这里通过反射取得字段偏移，用于右侧滚动条与鼠标滚轮滚动。
func textAreaViewport(ta *textarea.Model) *viewport.Model {
	if ta == nil {
		return nil
	}
	field, ok := reflect.TypeOf(*ta).FieldByName("viewport")
	if !ok {
		return nil
	}
	return *(**viewport.Model)(unsafe.Add(unsafe.Pointer(ta), field.Offset))
}

// textAreaContentRows 返回编辑器实际内容行数与可视行数。
// textarea.View 在内容行后会补 visible 行 EndOfBuffer，且末尾多一个换行。
func textAreaContentRows(ta *textarea.Model) (total, visible int) {
	vp := textAreaViewport(ta)
	if vp == nil {
		return 0, 0
	}
	visible = vp.Height
	total = vp.TotalLineCount() - visible - 1
	if total < 1 {
		total = 1
	}
	return total, visible
}

// textAreaScrollState 返回多行编辑器当前滚动位置、内容总行数与可视行数。
func textAreaScrollState(ta *textarea.Model) (off, total, visible int) {
	vp := textAreaViewport(ta)
	if vp == nil {
		return 0, 0, 0
	}
	_ = ta.View()
	total, visible = textAreaContentRows(ta)
	maxOff := total - visible
	if maxOff < 0 {
		maxOff = 0
	}
	off = vp.YOffset
	if off < 0 {
		off = 0
	}
	if off > maxOff {
		off = maxOff
		vp.YOffset = off
	}
	return off, total, visible
}

// scrollTextArea 按行滚动多行编辑器可视区域（不移动编辑光标）。
func scrollTextArea(ta *textarea.Model, delta int) {
	vp := textAreaViewport(ta)
	if vp == nil {
		return
	}
	_ = ta.View()
	total, visible := textAreaContentRows(ta)
	maxOff := total - visible
	if maxOff < 0 {
		maxOff = 0
	}
	off := vp.YOffset + delta
	if off < 0 {
		off = 0
	}
	if off > maxOff {
		off = maxOff
	}
	vp.YOffset = off
}
