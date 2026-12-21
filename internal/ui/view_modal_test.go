package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/ssk-wh/gitc/internal/i18n"
)

func TestModalOKLabel(t *testing.T) {
	if got := (&App{}).modalOKLabel(); got != "" {
		t.Fatalf("nil modal label = %q, want empty", got)
	}
	cases := []struct {
		kind modalKind
		want string
	}{
		{modalInput, i18n.S("[ 确认 ⏎ ]", "[ confirm ⏎ ]")},
		{modalText, i18n.S("[ 提交 Ctrl+S ]", "[ submit Ctrl+S ]")},
		{modalWorktree, i18n.S("[ 创建 Ctrl+S ]", "[ create Ctrl+S ]")},
		{modalConfirm, i18n.S("[ 确认 y ]", "[ confirm y ]")},
	}
	for _, c := range cases {
		a := &App{modal: &modal{kind: c.kind}}
		if got := a.modalOKLabel(); got != c.want {
			t.Errorf("modalOKLabel(%v) = %q, want %q", c.kind, got, c.want)
		}
	}
}

func TestModalButtonLineRendersBothButtons(t *testing.T) {
	a := &App{modal: &modal{danger: true}}
	out := a.modalButtonLine("OK")
	plain := ansi.Strip(out)
	if !strings.Contains(plain, "OK") {
		t.Fatalf("button line missing OK: %q", plain)
	}
	if !strings.Contains(plain, i18n.S("[ 取消 Esc ]", "[ cancel Esc ]")) {
		t.Fatalf("button line missing cancel: %q", plain)
	}
}

func TestWithOverlayScrollbar(t *testing.T) {
	a := &App{width: 20}
	lines := make([]string, 10)
	for i := range lines {
		lines[i] = "line"
	}
	content := strings.Join(lines, "\n")
	if got := a.withOverlayScrollbar(content, 5, 0, 5); got != content {
		t.Fatal("content that fits should be returned unchanged")
	}
	got := a.withOverlayScrollbar(content, 20, 0, 5)
	plain := ansi.Strip(got)
	if !strings.Contains(plain, "┃") {
		t.Fatalf("scrolled content missing thumb: %q", plain)
	}
	if len(strings.Split(got, "\n")) != len(lines) {
		t.Fatal("scrollbar must not change line count")
	}
}
