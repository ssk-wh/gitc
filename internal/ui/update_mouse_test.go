package ui

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestIsDoubleClick(t *testing.T) {
	a := &App{}
	if a.isDoubleClick("row:1") {
		t.Fatal("first click must not be a double click")
	}
	if !a.isDoubleClick("row:1") {
		t.Fatal("immediate second click on same key should be a double click")
	}
	if a.isDoubleClick("row:2") {
		t.Fatal("different key must not be a double click")
	}
	a.lastClick = time.Now().Add(-time.Second)
	if a.isDoubleClick("row:1") {
		t.Fatal("stale click must not be a double click")
	}
}

func TestHandleSearchKeyEscAndEmptyEnter(t *testing.T) {
	a := &App{searchActive: true, filter: "dirty", searchInput: newTextInput("")}
	a.searchInput.SetValue("dirty")
	_, cmd := a.handleSearchKey(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd != nil || a.searchActive || a.filter != "" {
		t.Fatalf("esc: cmd=%v active=%v filter=%q", cmd, a.searchActive, a.filter)
	}

	b := &App{searchActive: true, searchInput: newTextInput("")}
	b.searchInput.SetValue("   ")
	_, cmd = b.handleSearchKey(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || b.searchActive || b.filter != "" {
		t.Fatalf("empty enter: cmd=%v active=%v filter=%q", cmd, b.searchActive, b.filter)
	}
}

func TestHandleSearchKeyCtrlCQuits(t *testing.T) {
	a := &App{searchActive: true, searchInput: newTextInput("")}
	_, cmd := a.handleSearchKey(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("ctrl+c should return quit command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("ctrl+c cmd = %T, want tea.QuitMsg", cmd())
	}
}
