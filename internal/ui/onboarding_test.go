package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestOnboardingInitAndQuit(t *testing.T) {
	called := false
	m := NewOnboarding("/tmp/demo", func(dir string) error {
		called = true
		return nil
	})
	mm, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	o := mm.(Onboarding)
	if !called || !o.Done() {
		t.Fatalf("回车未执行初始化: called=%v done=%v", called, o.Done())
	}

	m2 := NewOnboarding("/tmp/demo", nil)
	_, cmd := m2.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("Esc 应返回 Quit 命令")
	}
}

func TestOnboardingView(t *testing.T) {
	m := NewOnboarding("/tmp/demo", nil)
	v := m.View()
	if !strings.Contains(v, "gitc") || !strings.Contains(v, "/tmp/demo") {
		t.Fatalf("View 缺少内容: %q", v)
	}
}
