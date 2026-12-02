package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
)

// TestDumpRealFrames 用真实仓库导出带 ANSI 颜色的界面帧，供 README 示意图/GIF 使用。
// 设置 GITC_DUMP_ANSI_DIR 与 GITC_DEMO_REPO 时生效。
func TestDumpRealFrames(t *testing.T) {
	dir := os.Getenv("GITC_DUMP_ANSI_DIR")
	repoPath := os.Getenv("GITC_DEMO_REPO")
	if dir == "" || repoPath == "" {
		t.Skip("未设置 GITC_DUMP_ANSI_DIR / GITC_DEMO_REPO")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	svc, err := git.Open(repoPath)
	if err != nil {
		t.Fatal(err)
	}
	i18n.Set("zh")
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)
	a := New(svc)
	a.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	pump(t, a, a.Init())
	// 截图展示版本号；放在 Init 之后，避免测试触发联网更新检查
	ver := os.Getenv("GITC_DEMO_VERSION")
	if ver == "" {
		ver = "v1.2.7"
	}
	SetVersion(ver)
	defer SetVersion("")
	frame := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name+".ansi"), []byte(a.View()), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 选中第一条正常提交，加载文件与 diff。
	a.pane = PaneCommits
	a.graphSel = a.dirtyOffset()
	a.clampSelection()
	if c := a.selectedCommit(); c != nil {
		a.selHash = c.Hash
		pump(t, a, a.loadFilesForSelection())
	}
	// 填充命令历史，让静态主图能看到右下角命令日志区。
	if len(a.commands) == 0 {
		now := time.Now()
		a.commands = []commandEntry{
			{at: now.Add(-4 * time.Minute), line: "git status --porcelain=v2 --branch", status: 1},
			{at: now.Add(-3 * time.Minute), line: "git log --graph --date=iso --format=%h %s", status: 1},
			{at: now.Add(-2 * time.Minute), line: "git diff --stat HEAD", status: 1},
			{at: now.Add(-1 * time.Minute), line: "git fetch --prune", status: 1},
		}
		a.invalidateView()
	}

	// 静态主图：提交右键菜单与命令日志区同时可见。
	if a.selectedCommit() != nil {
		a.modalAnchorX, a.modalAnchorY = 58, 8
		_ = a.openContextMenu()
	}
	frame("01-main")
	a.modal = nil
	frame("02-workspace")

	// 行内搜索：逐字输入，每步一帧
	pump(t, a, sendKey(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")}))
	frame("03-search-empty")
	for i, step := range []string{"work", "tree"} {
		pump(t, a, sendRunes(a, step))
		frame(fmt.Sprintf("04-search-%d", i+1))
	}
	pump(t, a, sendKey(a, tea.KeyMsg{Type: tea.KeyEsc}))

	// 提交详情
	a.pane = PaneCommits
	a.graphSel = a.dirtyOffset()
	a.clampSelection()
	if c := a.selectedCommit(); c != nil {
		pump(t, a, a.openCommitDetail(c.Hash))
		frame("05-detail")
		a.overlay = overlayNone
	}

	// 复制提示
	text := "copied commit message"
	if c := a.selectedCommit(); c != nil {
		text = c.Subject
	}
	a.copyToClipboard(text)
	a.Update(copyMsg{label: copyLabel(text)})
	frame("06-copied")
}
