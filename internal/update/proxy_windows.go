//go:build windows

package update

import (
	"net/http"
	"net/url"

	"golang.org/x/sys/windows/registry"
)

// systemProxyFunc 读取当前用户的 WinINET 代理设置。
func systemProxyFunc() func(*http.Request) (*url.URL, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Internet Settings`,
		registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer key.Close()

	enable, _, err := key.GetIntegerValue("ProxyEnable")
	if err != nil || enable == 0 {
		return nil
	}
	server, _, err := key.GetStringValue("ProxyServer")
	if err != nil {
		return nil
	}
	override, _, _ := key.GetStringValue("ProxyOverride")
	return proxyFromWinINET(server, override)
}
