package ui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/sanitize"
)

func (a *App) retryFileView() tea.Cmd {
	switch a.content.retry {
	case "content":
		f := a.content.entry
		if f.path == "" {
			if selected := a.selectedFile(); selected != nil {
				f = *selected
			}
		}
		if f.path != "" {
			return a.loadFileContent(f, a.content.working)
		}
	case "files":
		sha := strings.TrimPrefix(a.filesOwner, "c:")
		for i := range a.commits {
			if a.commits[i].Hash == sha {
				return a.loadCommitFiles(&a.commits[i])
			}
		}
	}
	return nil
}

// commandMsg 是一条已执行命令记录。
type commandMsg struct {
	at   time.Time
	line string
	opID int
}

// LogCommand 供 git 层回调：记录命令到右下角命令历史（线程安全）。
func (a *App) LogCommand(line string) {
	line = sanitize.Secrets(sanitize.Line(line))
	select {
	case a.msgs <- commandMsg{at: time.Now(), line: line, opID: int(a.activeOp.Load())}:
	default:
	}
}
