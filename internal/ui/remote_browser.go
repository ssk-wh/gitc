package ui

import (
	"context"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
)

// —— 远程目录浏览 ——

// remoteDirMsg 是一次远程目录列表请求的结果。
type remoteDirMsg struct {
	gen      int
	host     string
	password string
	dir      string
	dirs     []string
	err      error
}

// remotePickMsg 是选择目录后的仓库校验结果。
type remotePickMsg struct {
	gen      int
	host     string
	password string
	dir      string
	root     string
	err      error
}

// openRemoteDirBrowser 打开远程目录浏览器并加载首个目录。
func (a *App) openRemoteDirBrowser(host, password, dir string) tea.Cmd {
	if dir == "" {
		dir = "/"
	}
	a.remoteGen++
	gen := a.remoteGen
	sh := a.remoteShellFor(host)
	a.modalHover = 0
	a.modal = &modal{
		kind:       modalRemoteDir,
		title:      i18n.S("选择远程目录 "+host, "choose remote directory "+host),
		host:       host,
		password:   password,
		dir:        dir,
		hover:      -1,
		hoverDrive: -1,
		remoteGen:  gen,
		remoteLoad: true,
		isWindows:  sh.Windows,
	}
	cmds := []tea.Cmd{a.loadRemoteDirCmd(gen, host, password, dir)}
	if sh.Windows {
		cmds = append(cmds, a.loadRemoteDrivesCmd(gen, host, password))
		// 后台建立常驻会话，后续切换目录无需重新握手。
		if a.sessionFor(host) == nil {
			cmds = append(cmds, a.startRemoteSessionCmd(gen, host, password))
		}
	}
	if tick := a.bgStart("list:"+strconv.Itoa(gen), "ssh "+host+" ls "+dir); tick != nil {
		cmds = append(cmds, tick)
	}
	return tea.Batch(cmds...)
}

// remoteDrivesMsg 是 Windows 盘符列表。
type remoteDrivesMsg struct {
	gen    int
	drives []string
}

// loadRemoteDrivesCmd 异步读取 Windows 远端盘符。
func (a *App) loadRemoteDrivesCmd(gen int, host, password string) tea.Cmd {
	return func() tea.Msg {
		if sess := a.sessionFor(host); sess != nil {
			if drives, err := sess.Drives(); err == nil {
				return remoteDrivesMsg{gen: gen, drives: drives}
			}
			a.dropSession(host, sess)
		}
		ctx, cancel := context.WithTimeout(context.Background(), remoteTimeout)
		defer cancel()
		drives, _ := git.RemoteDrives(ctx, host, password, a.remoteShellFor(host))
		return remoteDrivesMsg{gen: gen, drives: drives}
	}
}

// handleRemoteDrivesMsg 把盘符标签写入弹窗。
func (a *App) handleRemoteDrivesMsg(m remoteDrivesMsg) {
	cur := a.modal
	if cur == nil || cur.kind != modalRemoteDir || cur.remoteGen != m.gen || a.remoteGen != m.gen {
		return
	}
	cur.drives = m.drives
}

// remoteSessionMsg 是常驻会话的建立结果（失败时静默回退到单次 ssh）。
type remoteSessionMsg struct {
	gen  int
	host string
	sess *git.RemoteSession
	err  error
}

// startRemoteSessionCmd 为 Windows 远端建立常驻 PowerShell 会话；未知类型时先探测。
func (a *App) startRemoteSessionCmd(gen int, host, password string) tea.Cmd {
	return func() tea.Msg {
		sh, known := a.remoteShellKnown(host)
		if !known {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			var err error
			sh, err = git.DetectRemote(ctx, host, password)
			cancel()
			if err != nil {
				return remoteSessionMsg{gen: gen, host: host, err: err}
			}
			a.setRemoteShell(host, sh)
		}
		if !sh.Windows {
			return remoteSessionMsg{gen: gen, host: host}
		}
		sess, err := git.OpenRemoteSession(host, password, sh)
		return remoteSessionMsg{gen: gen, host: host, sess: sess, err: err}
	}
}

// ensureSessionCmd 在需要时为远程项目建立常驻会话（已有或 POSIX 返回 nil）。
func (a *App) ensureSessionCmd(host string) tea.Cmd {
	if host == "" || a.sessionFor(host) != nil {
		return nil
	}
	if sh, known := a.remoteShellKnown(host); known && !sh.Windows {
		return nil
	}
	return a.startRemoteSessionCmd(0, host, a.remotePassword(host))
}

// loadRemoteDirCmd 异步列出远程目录的子目录；优先复用常驻会话。
func (a *App) loadRemoteDirCmd(gen int, host, password, dir string) tea.Cmd {
	return func() tea.Msg {
		if sess := a.sessionFor(host); sess != nil {
			if dirs, err := sess.ListDirs(dir); err == nil {
				return remoteDirMsg{gen: gen, host: host, password: password, dir: dir, dirs: dirs}
			}
			a.dropSession(host, sess)
		}
		ctx, cancel := context.WithTimeout(context.Background(), remoteTimeout)
		defer cancel()
		dirs, err := git.RemoteListDirs(ctx, host, password, dir, a.remoteShellFor(host))
		return remoteDirMsg{gen: gen, host: host, password: password, dir: dir, dirs: dirs, err: err}
	}
}

// handleRemoteDirMsg 把目录列表写入弹窗。
func (a *App) handleRemoteDirMsg(m remoteDirMsg) {
	a.bgDone("list:" + strconv.Itoa(m.gen))
	cur := a.modal
	if cur == nil || cur.kind != modalRemoteDir || cur.remoteGen != m.gen || a.remoteGen != m.gen {
		return
	}
	cur.remoteLoad = false
	cur.dir = m.dir
	if m.err != nil {
		cur.err = i18n.S("读取目录失败：", "list directory failed: ") + firstLine(m.err.Error())
		return
	}
	cur.err = ""
	cur.dirs = m.dirs
	cur.sel, cur.listOff, cur.hover = 0, 0, -1
}

// handleRemotePickMsg 校验所选目录确实是 git 仓库后加入项目列表并切换过去。
func (a *App) handleRemotePickMsg(m remotePickMsg) tea.Cmd {
	a.bgDone("pick:" + strconv.Itoa(m.gen))
	if m.gen != a.remoteGen {
		return nil
	}
	cur := a.modal
	if m.err != nil {
		if cur != nil && cur.kind == modalRemoteDir {
			cur.err = i18n.S("该目录不是 git 仓库，请继续选择", "not a git repository; pick another directory")
		} else {
			a.setToast(i18n.S("远程目录不是 git 仓库", "remote directory is not a git repository"), true)
		}
		return nil
	}
	root := strings.TrimSpace(m.root)
	if root == "" {
		root = m.dir
	}
	spec := m.host + ":" + root
	if m.password != "" {
		a.setRemotePassword(m.host, m.password)
	}
	a.modal = nil
	cmd := a.addRemoteProject(spec)
	if idx := a.projectIndex(spec); idx >= 0 {
		return tea.Batch(cmd, a.switchProject(idx))
	}
	return cmd
}

// remotePick 异步校验当前目录并加入项目。
func (a *App) remotePick(dir string) tea.Cmd {
	m := a.modal
	if m == nil || m.kind != modalRemoteDir || m.remoteLoad {
		return nil
	}
	a.setToast(i18n.S("正在检查 "+dir+" …", "checking: "+dir), false)
	gen, host, password := m.remoteGen, m.host, m.password
	tick := a.bgStart("pick:"+strconv.Itoa(gen), "ssh "+host+" git -C "+dir+" rev-parse")
	return tea.Batch(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), remoteTimeout)
		defer cancel()
		root, err := git.RemoteGitRoot(ctx, host, password, dir, a.remoteShellFor(host))
		return remotePickMsg{gen: gen, host: host, password: password, dir: dir, root: root, err: err}
	}, tick)
}

// remoteEnterDir 进入子目录并重新加载。
func (a *App) remoteEnterDir(dir string) tea.Cmd {
	m := a.modal
	if m == nil || m.kind != modalRemoteDir || m.remoteLoad {
		return nil
	}
	m.dir = dir
	m.dirs = nil
	m.sel, m.listOff, m.hover = 0, 0, -1
	m.err = ""
	m.remoteLoad = true
	tick := a.bgStart("list:"+strconv.Itoa(m.remoteGen), "ssh "+m.host+" ls "+dir)
	return tea.Batch(a.loadRemoteDirCmd(m.remoteGen, m.host, m.password, dir), tick)
}
