package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// TestDetailOverlayHintPinnedToBottom 验证详情页底部按键说明始终位于终端最后一行，
// 短内容/空内容/加载中/出错时内容区补空行，而不是把提示行顶在内容下方。
func TestDetailOverlayHintPinnedToBottom(t *testing.T) {
	t.Cleanup(func() { applyTheme(defaultTheme()) })
	for _, size := range []struct {
		name          string
		width, height int
	}{
		{"wide", 120, 30},
		{"narrow", 80, 24},
	} {
		for _, kind := range []string{"commit", "file"} {
			cases := []struct {
				name  string
				setup func(*App)
				want  string // 首个内容行应包含的文本；为空表示内容区应全空
			}{
				{
					name: "short",
					setup: func(a *App) {
						a.detail.lines = []string{"first diff line", "second diff line"}
					},
					want: "first diff line",
				},
				{
					name:  "empty",
					setup: func(a *App) {},
				},
				{
					name: "loading",
					setup: func(a *App) {
						a.detail.loading = true
					},
					want: "加载中",
				},
				{
					name: "error",
					setup: func(a *App) {
						a.detail.err = "读取 diff 失败"
					},
					want: "读取 diff 失败",
				},
			}
			for _, tc := range cases {
				t.Run(size.name+"/"+kind+"/"+tc.name, func(t *testing.T) {
					a, _ := newFakeApp(t)
					a.Update(tea.WindowSizeMsg{Width: size.width, Height: size.height})
					height := a.height
					a.overlay = overlayDetail
					a.detail = detailModel{kind: kind, title: "详情标题"}
					tc.setup(a)

					lines := strings.Split(plainView(a), "\n")
					if len(lines) != height {
						t.Fatalf("渲染行数 = %d，期望 %d", len(lines), height)
					}
					if !strings.Contains(lines[height-1], "Esc 返回") {
						t.Fatalf("最后一行不是底部按键提示: %q", lines[height-1])
					}
					if tc.want != "" {
						if !strings.Contains(lines[1], tc.want) {
							t.Fatalf("首个内容行 = %q，期望包含 %q", lines[1], tc.want)
						}
					} else if strings.TrimSpace(lines[1]) != "" {
						t.Fatalf("空内容时首行应为空: %q", lines[1])
					}
					if strings.TrimSpace(lines[height-2]) != "" {
						t.Fatalf("最后一个内容行应补空并紧邻提示行: %q", lines[height-2])
					}
				})
			}
		}
	}
}

// TestDetailOverlayLongContentScrollsToLastLine 宽屏下滚动上限必须与渲染高度一致：
// 滚到底后最后一行 diff 可见，底部提示仍固定在最后一行。
func TestDetailOverlayLongContentScrollsToLastLine(t *testing.T) {
	for _, kind := range []string{"commit", "file"} {
		t.Run(kind, func(t *testing.T) {
			a, _ := newFakeApp(t)
			const width, reqHeight = 120, 30
			a.Update(tea.WindowSizeMsg{Width: width, Height: reqHeight})
			height := a.height
			a.overlay = overlayDetail
			a.detail = detailModel{kind: kind, title: "长 diff"}
			for i := 0; i < 100; i++ {
				a.detail.lines = append(a.detail.lines, fmt.Sprintf("line %d", i))
			}
			a.Update(tea.KeyMsg{Type: tea.KeyEnd})

			lines := strings.Split(plainView(a), "\n")
			if len(lines) != height {
				t.Fatalf("渲染行数 = %d，期望 %d", len(lines), height)
			}
			if !strings.Contains(lines[height-1], "Esc 返回") {
				t.Fatalf("最后一行不是底部按键提示: %q", lines[height-1])
			}
			body := strings.Join(lines[:height-1], "\n")
			if !strings.Contains(body, "line 99") {
				t.Fatalf("滚到底后最后一行内容不可见:\n%s", body)
			}
		})
	}
}

// TestLogOverlayHintPinnedToBottom 命令日志浮层与详情页共用“标题 + 内容 + 提示”结构，
// 同样需要贴底与一致的滚动上限。
func TestLogOverlayHintPinnedToBottom(t *testing.T) {
	a, _ := newFakeApp(t)
	const width, reqHeight = 120, 24
	a.Update(tea.WindowSizeMsg{Width: width, Height: reqHeight})
	height := a.height
	a.overlay = overlayLog
	a.logs = []string{"only log"}

	lines := strings.Split(plainView(a), "\n")
	if len(lines) != height {
		t.Fatalf("渲染行数 = %d，期望 %d", len(lines), height)
	}
	if !strings.Contains(lines[height-1], "Esc 返回") {
		t.Fatalf("最后一行不是底部按键提示: %q", lines[height-1])
	}
	if strings.TrimSpace(lines[height-2]) != "" {
		t.Fatalf("最后一个内容行应补空: %q", lines[height-2])
	}

	a.logs = nil
	for i := 0; i < 80; i++ {
		a.logs = append(a.logs, fmt.Sprintf("log %d", i))
	}
	a.Update(tea.KeyMsg{Type: tea.KeyEnd})
	lines = strings.Split(plainView(a), "\n")
	if !strings.Contains(lines[height-1], "Esc 返回") {
		t.Fatalf("滚到底后最后一行不是底部按键提示: %q", lines[height-1])
	}
	if !strings.Contains(strings.Join(lines[:height-1], "\n"), "log 79") {
		t.Fatalf("滚到底后最后一条日志不可见:\n%s", strings.Join(lines, "\n"))
	}
}
