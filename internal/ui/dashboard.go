package ui

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// dashboardRow 是多仓库概览中的一行。
type dashboardRow struct {
	name   string
	path   string
	branch string
	ahead  int
	behind int
	dirty  int
	err    string
}

// dashboardMsg 是多仓库概览的异步结果。
type dashboardMsg struct {
	rows []dashboardRow
	err  error
}

// openDashboard 异步汇总所有项目的分支、ahead/behind 与改动数。
func (a *App) openDashboard() tea.Cmd {
	projects := append([]projectEntry(nil), a.projects...)
	openRepo := a.openRepo
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		rows := make([]dashboardRow, 0, len(projects))
		for _, p := range projects {
			row := dashboardRow{name: p.Name, path: p.Path}
			svc, err := openRepo(p.Path)
			if err != nil {
				row.err = "open failed"
				rows = append(rows, row)
				continue
			}
			st, err := svc.Status(ctx, false)
			if err != nil {
				row.err = "status failed"
				rows = append(rows, row)
				continue
			}
			row.branch = st.Branch
			row.ahead, row.behind = st.Ahead, st.Behind
			row.dirty = st.Total()
			rows = append(rows, row)
		}
		return dashboardMsg{rows: rows}
	}
}
