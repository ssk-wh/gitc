package ui

import (
	"testing"
)

// 进入加载历史状态后旋转图标必须自动启动（曾经静止不动）。
func TestSpinnerStartsWhenLoading(t *testing.T) {
	a, _ := newFakeApp(t)
	a.loadingLog = true
	a.ticking = false
	a.spinner = 0
	_, cmd := a.Update(struct{}{})
	if !a.ticking || cmd == nil {
		t.Fatalf("加载历史时未启动动画: ticking=%v cmd=%v", a.ticking, cmd)
	}
	// tick 消息应推进帧并继续调度。
	_, cmd = a.Update(spinnerTickMsg{})
	if a.spinner != 1 || cmd == nil {
		t.Fatalf("spinner 未推进: frame=%d cmd=%v", a.spinner, cmd)
	}
	// 结束加载后 tick 不再续期。
	a.loadingLog = false
	_, cmd = a.Update(spinnerTickMsg{})
	if a.ticking || cmd != nil {
		t.Fatalf("加载结束后仍在下一次调度: ticking=%v cmd=%v", a.ticking, cmd)
	}
}

// Init 时若已处于加载状态，也应启动动画。
func TestSpinnerStartsOnInit(t *testing.T) {
	a, _ := newFakeApp(t)
	a.loadingLog = true
	a.ticking = false
	cmd := a.Init()
	if !a.ticking || cmd == nil {
		t.Fatalf("Init 未启动旋转动画: ticking=%v cmd=%v", a.ticking, cmd)
	}
}
