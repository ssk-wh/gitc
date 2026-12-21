package ui

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestUpdateToastExpire(t *testing.T) {
	a := &App{toast: "saved", toastGen: 3, toastTTL: time.Second}
	if _, cmd := a.update(toastExpireMsg{gen: 2}); cmd != nil || a.toast != "saved" {
		t.Fatal("stale generation must not clear toast")
	}
	if _, cmd := a.update(toastExpireMsg{gen: 3}); cmd != nil || a.toast != "" {
		t.Fatalf("matching generation must clear toast, got %q", a.toast)
	}

	persistent := &App{toast: "keep", toastGen: 1, toastPersistent: true}
	persistent.update(toastExpireMsg{gen: 1})
	if persistent.toast != "keep" {
		t.Fatal("persistent toast must not be cleared")
	}
}

func TestUpdateWindowSize(t *testing.T) {
	a := &App{}
	_, _ = a.update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if a.width != 100 || a.height != 29 {
		t.Fatalf("window size = (%d, %d), want (100, 29) (one-row safety margin)", a.width, a.height)
	}
	// 高度为 1 时不扣安全余量。
	b := &App{}
	_, _ = b.update(tea.WindowSizeMsg{Width: 80, Height: 1})
	if b.height != 1 {
		t.Fatalf("height = %d, want 1", b.height)
	}
}

func TestUpdateUnknownMessageIsNoop(t *testing.T) {
	a := &App{toast: "x"}
	if _, cmd := a.update("not-a-known-message"); cmd != nil {
		t.Fatalf("unknown message returned cmd %v", cmd)
	}
	if a.toast != "x" {
		t.Fatal("unknown message mutated state")
	}
}
