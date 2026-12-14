//go:build !windows

package update

import (
	"net/http"
	"net/url"
)

// systemProxyFunc 在非 Windows 上由 Go 的标准环境变量代理处理。
func systemProxyFunc() func(*http.Request) (*url.URL, error) { return nil }
