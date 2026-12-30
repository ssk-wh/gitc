package ui

import (
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
)

// TestProjectPickerRemembersLastSelectedInSession 同一会话内再次打开内置目录选择器时默认进入上次选择的路径；重启恢复主目录。
func TestProjectPickerRemembersLastSelectedInSession(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	first := t.TempDir()
	second := t.TempDir()

	a, _ := newFakeApp(t)
	a.openRepo = func(p string) (git.Service, error) { return &fakeSvc{root: p}, nil }

	// 首次打开：默认用户主目录。
	a.openProjectPicker()
	if a.modal == nil || a.modal.kind != modalDirPicker {
		t.Fatalf("首次未打开内置目录选择器: %+v", a.modal)
	}
	if got, want := a.modal.dir, cleanProjectPath(home); got != want {
		t.Fatalf("首次打开目录 = %q，期望主目录 %q", got, want)
	}
	// 选择 first 添加项目。
	a.loadProjectDir(first)
	a.modal.sel = 0
	a.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if a.modal != nil {
		t.Fatalf("选择目录后弹窗未关闭: %+v", a.modal)
	}
	if a.projectIndex(cleanProjectPath(first)) < 0 {
		t.Fatalf("首次选择目录未添加项目: %+v", a.projects)
	}

	// 第二次打开：默认上次选择的 first。
	a.openProjectPicker()
	if a.modal == nil || a.modal.kind != modalDirPicker {
		t.Fatalf("第二次未打开内置目录选择器: %+v", a.modal)
	}
	if got, want := a.modal.dir, cleanProjectPath(first); got != want {
		t.Fatalf("第二次打开目录 = %q，期望上次选择的 %q", got, want)
	}

	// 再选择 second，第三次打开应默认 second。
	a.loadProjectDir(second)
	a.modal.sel = 0
	a.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if a.modal != nil {
		t.Fatalf("第二次选择目录后弹窗未关闭: %+v", a.modal)
	}
	a.openProjectPicker()
	if got, want := a.modal.dir, cleanProjectPath(second); got != want {
		t.Fatalf("第三次打开目录 = %q，期望上次选择的 %q", got, want)
	}

	// 模拟重启：新 App 应恢复默认主目录。
	b, _ := newFakeApp(t)
	b.openProjectPicker()
	if b.modal == nil || b.modal.kind != modalDirPicker {
		t.Fatalf("重启后未打开内置目录选择器: %+v", b.modal)
	}
	if got, want := b.modal.dir, cleanProjectPath(home); got != want {
		t.Fatalf("重启后打开目录 = %q，期望恢复主目录 %q", got, want)
	}
}

// TestProjectPickerFallsBackWhenRememberedDirMissing 上次选择的目录已不存在时回退主目录。
func TestProjectPickerFallsBackWhenRememberedDirMissing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	a, _ := newFakeApp(t)
	a.projectPickerLastDir = filepath.Join(home, "deleted-dir")
	a.openProjectPicker()
	if a.modal == nil || a.modal.kind != modalDirPicker {
		t.Fatalf("未打开内置目录选择器: %+v", a.modal)
	}
	if got, want := a.modal.dir, cleanProjectPath(home); got != want {
		t.Fatalf("失效记忆应回退主目录: dir=%q want=%q", got, want)
	}
	if a.projectPickerLastDir != "" {
		t.Fatalf("失效记忆应被清空，实际 %q", a.projectPickerLastDir)
	}
}
