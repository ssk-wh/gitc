package ui

import (
	"path/filepath"

	"github.com/ssk-wh/gitc/internal/git"
)

// bgLabel 返回最近开始的后台任务命令。
func (a *App) bgLabel() string {
	label := ""
	for _, l := range a.bgTasks {
		label = l
	}
	return label
}

// remotePassword 读取内存中的 SSH 密码。
func (a *App) remotePassword(host string) string {
	a.remoteMu.RLock()
	defer a.remoteMu.RUnlock()
	return a.remotePass[host]
}

// setRemotePassword 记录内存中的 SSH 密码。
func (a *App) setRemotePassword(host, pw string) {
	if host == "" || pw == "" {
		return
	}
	a.remoteMu.Lock()
	a.remotePass[host] = pw
	a.remoteMu.Unlock()
}

// setRemoteShell 记录已探测的远端 shell（零值表示 POSIX，也记录表示已探测）。
func (a *App) setRemoteShell(host string, sh git.RemoteShell) {
	if host == "" {
		return
	}
	a.remoteMu.Lock()
	if a.remoteShells == nil {
		a.remoteShells = map[string]git.RemoteShell{}
	}
	a.remoteShells[host] = sh
	a.remoteMu.Unlock()
}

// remoteShellFor 读取已探测的远端 shell（未知时返回零值，由 Repo 自行探测）。
func (a *App) remoteShellFor(host string) git.RemoteShell {
	a.remoteMu.RLock()
	defer a.remoteMu.RUnlock()
	return a.remoteShells[host]
}

// remoteShellKnown 判断是否已经探测过该主机。
func (a *App) remoteShellKnown(host string) (git.RemoteShell, bool) {
	a.remoteMu.RLock()
	defer a.remoteMu.RUnlock()
	sh, ok := a.remoteShells[host]
	return sh, ok
}

// sessionFor 返回可用的常驻会话。
func (a *App) sessionFor(host string) *git.RemoteSession {
	a.sessMu.Lock()
	defer a.sessMu.Unlock()
	return a.sessions[host]
}

// setSession 记录常驻会话（替换旧会话时关闭旧的）。
func (a *App) setSession(host string, sess *git.RemoteSession) {
	a.sessMu.Lock()
	old := a.sessions[host]
	a.sessions[host] = sess
	a.sessMu.Unlock()
	if old != nil && old != sess {
		old.Close()
	}
}

// dropSession 关闭并移除指定会话。
func (a *App) dropSession(host string, sess *git.RemoteSession) {
	a.sessMu.Lock()
	cur := a.sessions[host]
	if cur == sess {
		delete(a.sessions, host)
	}
	a.sessMu.Unlock()
	if sess != nil {
		sess.Close()
	}
}

// CloseSessions 关闭全部常驻会话（程序退出时调用）。
func (a *App) CloseSessions() {
	a.sessMu.Lock()
	list := make([]*git.RemoteSession, 0, len(a.sessions))
	for _, s := range a.sessions {
		list = append(list, s)
	}
	a.sessions = map[string]*git.RemoteSession{}
	a.sessMu.Unlock()
	for _, s := range list {
		s.Close()
	}
}

// serviceRoot 返回服务对应的项目标识：本地为绝对路径，远程为 ssh 规范。
func serviceRoot(svc git.Service) string {
	if r, ok := svc.(*git.Repo); ok {
		if spec := r.RemoteSpec(); spec != "" {
			return spec
		}
	}
	return cleanProjectPath(svc.RootPath())
}

// projectName 返回项目展示名：远程为 host:目录名。
func projectName(p string) string {
	if label, ok := git.RemoteLabel(p); ok {
		return label
	}
	return filepath.Base(p)
}
