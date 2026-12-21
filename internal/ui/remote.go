package ui

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
)

const remoteTimeout = 25 * time.Second

// remoteHostOf 返回远程项目规范中的主机部分。
func remoteHostOf(spec string) string {
	host, _, ok := git.ParseRemoteSpec(spec)
	if !ok {
		return ""
	}
	return host
}

// —— 连接与认证 ——

// remoteConnectMsg 是 SSH 连接探测结果。
type remoteConnectMsg struct {
	host         string
	start        string // 期望打开的远程起始目录（空表示 home）
	password     string
	home         string
	shell        git.RemoteShell
	needPassword bool
	err          error
}

// addRemoteProjectPrompt 只要求输入 user@host（也接受 user@host:/path）。
func (a *App) addRemoteProjectPrompt() tea.Cmd {
	a.prompt(i18n.S("添加远程项目（user@host）", "add remote project (user@host)"), "user@10.0.0.8", "", func(a *App, v string) tea.Cmd {
		return a.startRemoteConnect(v)
	})
	return nil
}

// startRemoteConnect 校验地址并发起 SSH 探测。
func (a *App) startRemoteConnect(v string) tea.Cmd {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	host, start := v, ""
	if git.IsRemoteSpec(v) {
		host, start, _ = git.ParseRemoteSpec(v)
	} else {
		if strings.ContainsAny(v, " /\\:") {
			a.setToast(i18n.S("请输入 user@host（例如 git@10.0.0.8）", "enter user@host (e.g. git@10.0.0.8)"), true)
			return nil
		}
		if i := strings.Index(v, "@"); i <= 0 || i == len(v)-1 {
			a.setToast(i18n.S("请输入 user@host（例如 git@10.0.0.8）", "enter user@host (e.g. git@10.0.0.8)"), true)
			return nil
		}
	}
	a.setToastFor(i18n.S("正在连接 "+host+" …", "connecting: "+host+"…"), false, 20*time.Second)
	tick := a.bgStart("connect:"+host, "ssh "+host)
	return tea.Batch(remoteProbeCmd(host, start, ""), tick)
}

// remoteProbeCmd 先尝试免密登录，失败时由调用方再询问密码。
func remoteProbeCmd(host, start, password string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), remoteTimeout)
		defer cancel()
		sh, err := git.DetectRemote(ctx, host, password)
		if err != nil {
			return remoteConnectMsg{
				host: host, start: start, password: password,
				needPassword: password == "" && git.RemoteNeedsPassword(err),
				err:          err,
			}
		}
		home, err := git.RemoteHome(ctx, host, password, sh)
		if err != nil || home == "" {
			if sh.Windows {
				home = "C:/"
			} else {
				home = "/"
			}
		}
		return remoteConnectMsg{host: host, start: start, password: password, home: home, shell: sh}
	}
}

// remoteErrorText 提取 ssh 失败的有用信息（优先输出行，而不是 exit status）。
func remoteErrorText(err error) string {
	var re *git.RemoteError
	if errors.As(err, &re) {
		if out := strings.TrimSpace(re.Output); out != "" {
			return firstLine(out)
		}
	}
	return firstLine(err.Error())
}

// handleRemoteConnect 处理探测结果：打开目录浏览或弹出密码框。
func (a *App) handleRemoteConnect(m remoteConnectMsg) tea.Cmd {
	a.bgDone("connect:" + m.host)
	if m.err != nil {
		if errors.Is(m.err, git.ErrRemoteGitMissing) {
			a.setToastFor(i18n.S("远端未找到 git，请安装 Git for Windows 或把 git 加入 PATH", "git not found on the remote; install Git for Windows or add git to PATH"), true, 12*time.Second)
			return nil
		}
		if m.needPassword {
			a.remotePasswordPrompt(m.host, m.start, "")
			return nil
		}
		if m.password != "" {
			a.setToastFor(i18n.S("认证失败：", "authentication failed: ")+remoteErrorText(m.err), true, 10*time.Second)
			a.remotePasswordPrompt(m.host, m.start, i18n.S("密码错误或认证失败，请重试", "wrong password or authentication failed, retry"))
			return nil
		}
		a.setToastFor(i18n.S("连接远程主机失败：", "remote connect failed: ")+remoteErrorText(m.err), true, 12*time.Second)
		return nil
	}
	if m.password != "" {
		a.setRemotePassword(m.host, m.password)
	}
	a.setRemoteShell(m.host, m.shell)
	start := m.start
	if start == "" {
		start = m.home
	}
	a.setToast(i18n.S("已连接 "+m.host+"，请选择远程仓库目录", "connected to "+m.host+"; choose a remote repository directory"), false)
	return a.openRemoteDirBrowser(m.host, m.password, start)
}

// remotePasswordPrompt 弹出密码输入框（输入内容不回显）。
func (a *App) remotePasswordPrompt(host, start, notice string) {
	ti := newTextInput(i18n.S("SSH 密码", "SSH password"))
	ti.EchoMode = textinput.EchoPassword
	ti.EchoCharacter = '•'
	a.modalHover = 0
	a.modal = &modal{
		kind:  modalInput,
		title: i18n.S("SSH 登录 "+host, "SSH login "+host),
		body:  notice,
		input: ti,
		onSubmit: func(a *App, v string) tea.Cmd {
			if v == "" {
				return nil
			}
			a.setToastFor(i18n.S("正在认证 "+host+" …", "authenticating: "+host), false, 20*time.Second)
			tick := a.bgStart("connect:"+host, "ssh "+host)
			return tea.Batch(remoteProbeCmd(host, start, v), tick)
		},
	}
}
