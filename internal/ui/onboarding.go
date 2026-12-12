package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/i18n"
)

// Onboarding 在非 Git 仓库目录启动时显示的最小引导界面。
type Onboarding struct {
	dir    string
	reason string
	sel    int
	err    string
	done   bool
	onInit func(string) error
}

// NewOnboarding 创建引导界面；onInit 负责在当前目录执行 git init。
func NewOnboarding(dir string, onInit func(string) error) Onboarding {
	return Onboarding{dir: dir, onInit: onInit}
}

// SetReason 设置非仓库的具体原因（如位于父级仓库的子目录）。
func (m *Onboarding) SetReason(s string) { m.reason = s }

// Done 表示用户已经在当前目录初始化了仓库。
func (m Onboarding) Done() bool { return m.done }

func (m Onboarding) Init() tea.Cmd { return nil }

func (m Onboarding) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch k.String() {
	case "q", "esc", "ctrl+c":
		return m, tea.Quit
	case "up", "k":
		if m.sel > 0 {
			m.sel--
		}
	case "down", "j":
		if m.sel < 1 {
			m.sel++
		}
	case "enter":
		if m.sel == 0 {
			if m.onInit != nil {
				if err := m.onInit(m.dir); err != nil {
					m.err = err.Error()
					return m, nil
				}
			}
			m.done = true
			return m, tea.Quit
		}
		return m, tea.Quit
	}
	return m, nil
}

func (m Onboarding) View() string {
	var b strings.Builder
	b.WriteString(styleAccent.Render("▐") + styleTitle.Render(" gitc ") + styleAccent.Render("▌"))
	b.WriteString("\n\n")
	b.WriteString(styleTitle.Render(i18n.S("当前目录不是 Git 仓库", "not a Git repository")))
	b.WriteString("\n")
	b.WriteString(styleDim.Render(m.dir))
	b.WriteString("\n")
	if m.reason != "" {
		b.WriteString(styleBad.Render(m.reason))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	opts := []string{
		i18n.S("在当前目录初始化仓库（git init）", "initialize a repository here (git init)"),
		i18n.S("退出", "quit"),
	}
	for i, o := range opts {
		marker := "  "
		st := styleDim
		if i == m.sel {
			marker = "› "
			st = styleAccent
		}
		b.WriteString(st.Render(marker + o))
		b.WriteString("\n")
	}
	if m.err != "" {
		b.WriteString("\n" + styleBad.Render(m.err))
	}
	b.WriteString("\n")
	b.WriteString(styleDim.Render(i18n.S("↑↓ 选择  ⏎ 确认  Esc 退出", "↑↓ select  ⏎ confirm  esc quit")))
	return b.String()
}
