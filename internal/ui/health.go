package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
)

// openHealthCheck 汇总仓库健康问题（冲突、未推送、大文件、无上游分支）并以菜单展示。
func (a *App) openHealthCheck() {
	root := a.svc.RootPath()
	var choices []choice

	// 冲突文件（algo 结果可能同时出现在 staged/unstaged，按路径去重）。
	conflicts := make([]string, 0, 4)
	seen := map[string]bool{}
	for _, list := range [][]git.FileChange{a.status.Staged, a.status.Unstaged} {
		for _, f := range list {
			if f.Unmerged && !seen[f.Path] {
				seen[f.Path] = true
				conflicts = append(conflicts, f.Path)
			}
		}
	}
	if len(conflicts) > 0 {
		label := fmt.Sprintf(i18n.S("冲突文件：%d 个", "%d conflicted files"), len(conflicts))
		desc := truncate(strings.Join(conflicts, ", "), 60)
		choices = append(choices, choice{submenu: true, label: label, desc: desc, action: func(a *App) tea.Cmd {
			return a.openConflictPanel()
		}})
	}

	// 未推送提交。
	if a.status.Ahead > 0 {
		label := fmt.Sprintf(i18n.S("未推送提交：%d 个", "%d unpushed commits"), a.status.Ahead)
		choices = append(choices, choice{label: label, desc: i18n.S("回车推送", "press Enter to push"), action: func(a *App) tea.Cmd {
			return a.push()
		}})
	}

	// 未跟踪大文件（> 1MB，最多 5 个）。
	type bigFile struct {
		path string
		size int64
	}
	var bigs []bigFile
	for _, f := range a.status.Untracked {
		if isRemoteProject(root) {
			break // 远程文件不在本机，无法 stat
		}
		p := filepath.Join(root, f.Path)
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Size() > 1<<20 {
			bigs = append(bigs, bigFile{f.Path, st.Size()})
		}
	}
	sort.Slice(bigs, func(i, j int) bool { return bigs[i].size > bigs[j].size })
	if len(bigs) > 5 {
		bigs = bigs[:5]
	}
	if len(bigs) > 0 {
		label := fmt.Sprintf(i18n.S("未跟踪大文件：%d 个", "%d large untracked files"), len(bigs))
		desc := i18n.S("考虑加入 .gitignore", "consider adding to .gitignore")
		choices = append(choices, choice{label: label, desc: desc, action: func(a *App) tea.Cmd {
			a.setToast(i18n.S("可在文件区丢弃，或加入 .gitignore", "discard in the file pane or add to .gitignore"), false)
			return nil
		}})
	}

	// 无上游的本地分支。
	var noUpstream []string
	for _, r := range a.refs {
		if r.Kind == git.RefLocal && r.Upstream == "" {
			noUpstream = append(noUpstream, r.Name)
		}
	}
	if len(noUpstream) > 0 {
		label := fmt.Sprintf(i18n.S("无上游的本地分支：%d 个", "%d branches without upstream"), len(noUpstream))
		choices = append(choices, choice{label: label, desc: truncate(strings.Join(noUpstream, ", "), 60), action: func(a *App) tea.Cmd {
			a.setToast(i18n.S("在分支区按 b 打开菜单可设置上游", "press b on a branch to set upstream"), false)
			return nil
		}})
	}

	if len(choices) == 0 {
		choices = append(choices, choice{label: i18n.S("仓库状态良好，没有发现问题", "repository looks healthy")})
	}
	a.choose(i18n.S("仓库健康检查", "repository health"), choices)
}

// openHealthCheckCmd 供命令面板使用。
func (a *App) openHealthCheckCmd() tea.Cmd {
	a.openHealthCheck()
	return nil
}
