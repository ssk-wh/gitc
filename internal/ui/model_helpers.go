package ui

import (
	"context"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"

	"github.com/ssk-wh/gitc/internal/sanitize"
)

// maxLogLines 是命令日志保留的最大行数，避免超长输出无限占用内存。
const maxLogLines = 5000

// logResult 追加一组带标题的命令输出，空行作为组间分隔。
func (a *App) logResult(name string, commands []commandEntry, out string, err error) {
	if len(commands) == 0 {
		commands = []commandEntry{{at: time.Now(), line: name}}
	}
	for _, cmd := range commands {
		line := cmd.at.Format("15:04:05") + "  " + sanitize.Secrets(sanitize.Text(cmd.line))
		a.logs = append(a.logs, ""+line)
	}
	if len(a.logs) > maxLogLines {
		a.logs = a.logs[len(a.logs)-maxLogLines:]
	}
	if strings.TrimSpace(out) != "" {
		a.logLine(out)
	}
	if err != nil {
		a.logLine(err.Error())
	}
	a.logs = append(a.logs, "")
	if len(a.logs) > maxLogLines {
		a.logs = a.logs[len(a.logs)-maxLogLines:]
	}
}

// logLine 追加一条命令日志。
func (a *App) logLine(s string) {
	for _, line := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		a.logs = append(a.logs, sanitize.Secrets(sanitize.Text(line)))
	}
	if len(a.logs) > maxLogLines {
		a.logs = a.logs[len(a.logs)-maxLogLines:]
	}
}

// setToast 设置状态栏消息；世代号用于让旧定时器失效。
func (a *App) setToast(s string, isErr bool) {
	a.toast = sanitize.Secrets(sanitize.Line(s))
	a.toastErr = isErr
	a.toastTip = false
	a.toastGen++
	a.toastTTL = 2 * time.Second
	a.toastPersistent = false
}

// setToastFor 显示提示并指定停留时长（连接、超时类提示需要更久）。
func (a *App) setToastFor(s string, isErr bool, ttl time.Duration) {
	a.setToast(s, isErr)
	a.toastTTL = ttl
}

// setPersistentToast 显示常驻通知（如新版本提示），直到下一条普通通知顶替。
func (a *App) setPersistentToast(s string) {
	a.toast = sanitize.Secrets(sanitize.Line(s))
	a.toastErr = false
	a.toastTip = false
	a.toastGen++
	a.toastTTL = 0
	a.toastPersistent = true
}

// textInput 创建单行输入框。
func newTextInput(placeholder string) textinput.Model {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.Focus()
	ti.CharLimit = 200
	ti.Width = 50
	return ti
}

// newTextArea 创建多行输入框。
func newTextArea(placeholder string) textarea.Model {
	ta := textarea.New()
	ta.Placeholder = placeholder
	ta.Focus()
	ta.CharLimit = 8000
	// 去掉默认左侧粗竖线 prompt，滚动条统一绘制在右侧。
	ta.Prompt = ""
	ta.SetWidth(60)
	ta.SetHeight(defaultTextAreaRows)
	return ta
}

// invalidateView 清空过滤/搜索布局缓存。
func (a *App) invalidateView() {
	a.viewCache = nil
	a.graphCache = nil
}

func contextTimeout(ctx context.Context) context.Context { return ctx }
