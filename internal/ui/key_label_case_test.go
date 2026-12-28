package ui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/ssk-wh/gitc/internal/i18n"
)

// badKeyLabels 匹配非标题式大小写的按键名（单字母绑定不在此列）。
var badKeyLabels = regexp.MustCompile(`\b(esc|space|enter|tab|shift|ctrl|alt|pgup|pgdn|PgUp|PgDn)\b`)

func assertKeyLabelsTitleCase(t *testing.T, where, text string) {
	t.Helper()
	if m := badKeyLabels.FindString(text); m != "" {
		t.Errorf("%s 按键名大小写不合规 %q: %q", where, m, text)
	}
}

// TestKeyHintsUseTitleCaseKeyNames 固定界面按键说明统一“首字母大写、其余小写”。
func TestKeyHintsUseTitleCaseKeyNames(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		i18n.Set(lang)
		a, _ := newFakeApp(t)
		// 小技巧覆盖所有轮换提示。
		for _, tip := range tips {
			assertKeyLabelsTitleCase(t, "tip", tip[0])
			assertKeyLabelsTitleCase(t, "tip", tip[1])
		}
		// 各区域/状态下的底部上下文提示。
		panes := []Pane{PaneProjects, PaneBranches, PaneChanges, PaneCommits, PaneFiles, PaneContent, PaneLog, PaneInfo}
		for _, p := range panes {
			a.pane = p
			assertKeyLabelsTitleCase(t, "contextHints", a.contextHints())
		}
		a.busy = true
		assertKeyLabelsTitleCase(t, "contextHints busy", a.contextHints())
		a.busy = false
		a.searchActive = true
		assertKeyLabelsTitleCase(t, "contextHints search", a.contextHints())
		a.searchActive = false
		a.content.retry = "x"
		assertKeyLabelsTitleCase(t, "contextHints retry", a.contextHints())
		a.content.retry = ""
		// 帮助页快捷键列表（键位列与说明列）。
		for _, row := range helpRows() {
			assertKeyLabelsTitleCase(t, "help key", row[0])
			assertKeyLabelsTitleCase(t, "help desc", row[1])
		}
		// 选择菜单与目录选择弹窗的底部提示。
		a.choose("test", []choice{{label: "a"}, {label: "b"}})
		for _, line := range a.modalBoxLines() {
			assertKeyLabelsTitleCase(t, "choice hint", line)
		}
		a.modal = &modal{kind: modalDirPicker, title: "dir", dir: "x", dirs: []string{"a"}, hover: -1}
		for _, line := range a.modalBoxLines() {
			assertKeyLabelsTitleCase(t, "dir picker hint", line)
		}
		// 命令输出与命令面板提示。
		a.modal = nil
		a.overlay = overlayLog
		assertKeyLabelsTitleCase(t, "log hint", a.viewLog())
		a.overlay = overlayNone
	}
	i18n.Set("zh")
}

// TestHelpRowsPgKeysTitleCase 帮助页分页键名称严格为 Pgup/Pgdn。
func TestHelpRowsPgKeysTitleCase(t *testing.T) {
	found := false
	for _, row := range helpRows() {
		if strings.Contains(row[0], "Pgup") {
			found = true
		}
		if strings.Contains(row[0], "PgUp") || strings.Contains(row[0], "PgDn") {
			t.Fatalf("帮助页分页键仍为混合大小写: %q", row[0])
		}
	}
	if !found {
		t.Fatal("帮助页缺少 Pgup 分页键说明")
	}
}
