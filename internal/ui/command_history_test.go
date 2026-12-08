package ui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
)

func TestCheckoutKeepsCommandHistory(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-b", "main")
	run("config", "user.name", "t")
	run("config", "user.email", "t@e.c")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("1\n"), 0o644)
	run("add", "-A")
	run("commit", "-m", "init")
	run("branch", "feature")

	repo, err := git.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := New(repo)
	repo.SetCommandHook(a.LogCommand)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.commands = []commandEntry{
		{at: time.Now(), line: "git status", status: 1},
		{at: time.Now(), line: "git log", status: 1},
	}
	a.logs = []string{"old log line"}

	cmd := a.runOp("checkout feature", func(ctx context.Context) (string, error) {
		return repo.Checkout(ctx, "feature")
	})
	pump(t, a, cmd)
	for i := 0; i < 100; i++ {
		select {
		case msg := <-a.Msgs():
			a.Update(msg)
		default:
			i = 100
		}
	}
	if len(a.commands) < 2 || a.commands[0].line != "git status" {
		t.Fatalf("命令历史被清空: %+v", a.commands)
	}
	if len(a.logs) == 0 || a.logs[0] != "old log line" {
		t.Fatalf("命令日志被清空: %+v", a.logs)
	}
}

// 项目切换时命令历史按项目保存，切回来能恢复。
func TestProjectSwitchRestoresCommandHistory(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	root := a.currentPath
	a.commands = []commandEntry{{at: time.Now(), line: "git status", status: 1}}
	a.logs = []string{"old output"}
	a.saveProjectCache()
	a.commands = nil
	a.logs = nil
	a.restoreProjectCache(root)
	if len(a.commands) != 1 || a.commands[0].line != "git status" {
		t.Fatalf("命令历史未恢复: %+v", a.commands)
	}
	if len(a.logs) != 1 || a.logs[0] != "old output" {
		t.Fatalf("命令日志未恢复: %+v", a.logs)
	}
}
