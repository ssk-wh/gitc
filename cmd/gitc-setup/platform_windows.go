//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// defaultInstallDir 返回 %LOCALAPPDATA%\gitc\bin（与 install.ps1 一致）。
func defaultInstallDir() string {
	if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
		return filepath.Join(dir, "gitc", "bin")
	}
	if home := os.Getenv("USERPROFILE"); home != "" {
		return filepath.Join(home, "AppData", "Local", "gitc", "bin")
	}
	return ""
}

// ensureUserPath 把目录加入用户 PATH（仅当尚未包含）。
func ensureUserPath(dir string) (bool, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer key.Close()
	cur, _, err := key.GetStringValue("Path")
	if err != nil && err != registry.ErrNotExist {
		return false, err
	}
	if pathContains(cur, dir) {
		return false, nil
	}
	newPath := strings.TrimRight(cur, ";")
	if newPath != "" {
		newPath += ";"
	}
	newPath += dir
	if err := key.SetStringValue("Path", newPath); err != nil {
		return false, err
	}
	broadcastEnvChange()
	return true, nil
}

func pathContains(path, dir string) bool {
	for _, p := range strings.Split(path, ";") {
		if strings.EqualFold(strings.TrimRight(strings.TrimSpace(p), `\`), strings.TrimRight(dir, `\`)) {
			return true
		}
	}
	return false
}

// broadcastEnvChange 通知资源管理器环境变量已更新，新终端可立即生效。
func broadcastEnvChange() {
	const (
		hwndBroadcast   = 0xffff
		wmSettingChange = 0x001a
		smtoAbortIfHung = 0x0002
	)
	user32 := windows.NewLazySystemDLL("user32.dll")
	proc := user32.NewProc("SendMessageTimeoutW")
	env, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	_, _, _ = proc.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(env)), smtoAbortIfHung, 5000, 0)
}
