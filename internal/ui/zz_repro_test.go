package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
)

func TestReproDuplicateRows(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 119, Height: 41})
	a.commits[0].Subject = "fix(text): VS16 选择符参与 emoji 判定，恢复彩色 emoji 宽度测试"
	a.status.Untracked = []git.FileChange{{Path: "x.txt", Untracked: true}}
	a.refs = append(a.refs, git.Ref{Name: "feature_android_sdk_jzx_v1.0.V1.3.1088", Kind: git.RefTag, Target: "aaaaaaaaaaaa1111"})
	a.commands = []commandEntry{{at: time.Now(), line: "git branch -D fix/device-space-text-baseline"}}
	a.rebuildSidebar()
	a.rebuildChanges()
	v := plainView(a)
	seen := map[string]int{}
	for _, line := range strings.Split(v, string(rune(10))) {
		trimmed := strings.TrimSpace(line)
		if strWidth(trimmed) < 8 {
			continue
		}
		if strings.Trim(trimmed, "─│┃║═╭╮╰╯ ") == "" {
			continue
		}
		seen[trimmed]++
		if seen[trimmed] > 1 {
			t.Errorf("重复行: %q", trimmed)
		}
	}
}
