package ui

import (
	"context"
	"errors"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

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

// remoteParent 返回远程目录的上级（支持 POSIX 与 C:/ 盘符路径）。
func remoteParent(dir string) string {
	d := strings.TrimRight(dir, "/")
	if isWindowsDriveRootPath(d) {
		return d + "/"
	}
	p := path.Dir(dir)
	if p == "" || p == "." {
		return "/"
	}
	if isWindowsDriveRootPath(p) {
		return p + "/"
	}
	return p
}

// isWindowsDriveRootPath 判断 C: 形式。
func isWindowsDriveRootPath(p string) bool {
	return len(p) == 2 && p[1] == ':' &&
		(p[0] >= 'a' && p[0] <= 'z' || p[0] >= 'A' && p[0] <= 'Z')
}

// remoteChild 拼接远程子路径（盘符条目 D: 直接跳到 D:/）。
func remoteChild(dir, name string) string {
	if isWindowsDriveRootPath(name) {
		return strings.ToUpper(name) + "/"
	}
	return path.Join(dir, name)
}

// remoteDirActivate 处理回车/点击当前高亮行。
func (a *App) remoteDirActivate() tea.Cmd {
	m := a.modal
	if m == nil || m.kind != modalRemoteDir || m.remoteLoad {
		return nil
	}
	switch {
	case m.sel <= 0:
		return a.remotePick(m.dir)
	case m.sel == 1:
		if parent := remoteParent(m.dir); parent != m.dir {
			return a.remoteEnterDir(parent)
		}
	case m.sel-2 < len(m.dirs):
		return a.remoteEnterDir(remoteChild(m.dir, m.dirs[m.sel-2]))
	}
	return nil
}

// handleRemoteDirKey 处理目录浏览弹窗的键盘操作。
func (a *App) handleRemoteDirKey(k tea.KeyMsg) tea.Cmd {
	m := a.modal
	if m == nil || m.kind != modalRemoteDir {
		return nil
	}
	entries := 2 + len(m.dirs)
	switch k.String() {
	case "esc", "q":
		a.modal = nil
	case "up":
		if m.sel > 0 {
			m.sel--
		}
	case "down":
		if m.sel < entries-1 {
			m.sel++
		}
	case "pgup":
		m.sel -= 8
		if m.sel < 0 {
			m.sel = 0
		}
	case "pgdown":
		m.sel += 8
		if m.sel >= entries {
			m.sel = entries - 1
		}
	case "left", "backspace":
		if parent := remoteParent(m.dir); parent != m.dir {
			return a.remoteEnterDir(parent)
		}
	case "tab", "shift+tab":
		if m.isWindows && len(m.drives) > 0 {
			cur := strings.ToUpper(m.dir[:1])
			idx := 0
			for i, d := range m.drives {
				if d == cur+":" {
					idx = i
				}
			}
			if k.String() == "shift+tab" {
				idx = (idx - 1 + len(m.drives)) % len(m.drives)
			} else {
				idx = (idx + 1) % len(m.drives)
			}
			return a.remoteEnterDir(m.drives[idx] + "/")
		}
	case "s":
		return a.remotePick(m.dir)
	case "enter", " ":
		return a.remoteDirActivate()
	}
	return nil
}

// remoteDirRows 返回目录列表可见行数（渲染与命中检测共用）。
func (a *App) remoteDirRows() int {
	rows := a.height - 14
	if a.modal != nil && a.modal.kind == modalRemoteDir && a.modal.isWindows {
		rows-- // 盘符标签占一行
	}
	if rows < 5 {
		rows = 5
	}
	if rows > 14 {
		rows = 14
	}
	return rows
}

// remoteDirFirstLine 返回目录列表首行在弹窗中的行号（含边框与上下内边距）。
func remoteDirFirstLine(m *modal) int {
	// Windows：边框+内边距+标题+空行+盘符标签+空行
	// POSIX：  边框+内边距+标题+空行+当前路径+空行
	return 6
}

// remoteDriveTabAt 把鼠标坐标映射到盘符标签；命中返回标签下标。
func (a *App) remoteDriveTabAt(x, y int) (int, bool) {
	m := a.modal
	if m == nil || m.kind != modalRemoteDir || !m.isWindows || len(m.drives) == 0 {
		return 0, false
	}
	lines := a.modalBoxLines()
	if len(lines) == 0 {
		return 0, false
	}
	boxW := 0
	for _, l := range lines {
		if w := strWidth(l); w > boxW {
			boxW = w
		}
	}
	x0 := (a.width - boxW) / 2
	y0 := (a.height - len(lines)) / 2
	if y-y0 != 4 || x < x0 || x >= x0+boxW {
		return 0, false
	}
	plain := ansi.Strip(lines[4])
	col := x - x0
	for i, d := range m.drives {
		start, ok := displayColumn(plain, d)
		if ok && col >= start && col < start+strWidth(d) {
			return i, true
		}
	}
	return 0, false
}

// remoteDirRowAt 把鼠标坐标映射到目录列表行；命中返回条目下标。
func (a *App) remoteDirRowAt(x, y int) (int, bool) {
	m := a.modal
	if m == nil || m.kind != modalRemoteDir || m.remoteLoad {
		return 0, false
	}
	lines := a.modalBoxLines()
	if len(lines) == 0 {
		return 0, false
	}
	boxW := 0
	for _, l := range lines {
		if w := strWidth(l); w > boxW {
			boxW = w
		}
	}
	x0 := (a.width - boxW) / 2
	y0 := (a.height - len(lines)) / 2
	rel := y - y0
	if x < x0 || x >= x0+boxW {
		return 0, false
	}
	// 边框(1) + 标题(1) + 空行(1) + 路径(1) + [盘符标签(1)] + 空行(1) = 列表首行。
	first := remoteDirFirstLine(m)
	rows := a.remoteDirRows()
	if rel < first || rel >= first+rows {
		return 0, false
	}
	idx := m.listOff + rel - first
	if idx < 0 || idx >= 2+len(m.dirs) {
		return 0, false
	}
	return idx, true
}
