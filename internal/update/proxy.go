package update

import (
	"net/http"
	"net/url"
	"strings"
	"time"
)

// NewHTTPClient 创建更新/安装器用的 HTTP 客户端。
// Windows 上补上系统代理（Go 默认不读取 WinINET 设置，而 PowerShell/浏览器会）。
func NewHTTPClient(timeout time.Duration) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if pf := systemProxyFunc(); pf != nil {
		tr.Proxy = pf
	}
	return &http.Client{Timeout: timeout, Transport: tr}
}

// proxyFromWinINET 解析注册表里的 ProxyServer / ProxyOverride。
// server 可以是 "host:port"，也可以是 "http=host:port;https=host:port"。
func proxyFromWinINET(server, override string) func(*http.Request) (*url.URL, error) {
	if strings.TrimSpace(server) == "" {
		return nil
	}
	byScheme := map[string]string{}
	hasScheme := strings.Contains(server, "=")
	if hasScheme {
		for _, part := range strings.Split(server, ";") {
			kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
			if len(kv) == 2 {
				byScheme[strings.ToLower(strings.TrimSpace(kv[0]))] = strings.TrimSpace(kv[1])
			}
		}
	}
	bypass := strings.Split(override, ";")
	return func(req *http.Request) (*url.URL, error) {
		host := req.URL.Hostname()
		if proxyBypassed(host, bypass) {
			return nil, nil
		}
		raw := server
		if hasScheme {
			raw = byScheme[strings.ToLower(req.URL.Scheme)]
			if raw == "" {
				raw = byScheme["http"]
			}
		}
		if raw == "" {
			return nil, nil
		}
		if !strings.Contains(raw, "://") {
			raw = "http://" + raw
		}
		return url.Parse(raw)
	}
}

// proxyBypassed 判断主机是否命中 ProxyOverride 规则（支持 <local> 与 * 通配）。
func proxyBypassed(host string, rules []string) bool {
	host = strings.ToLower(host)
	for _, rule := range rules {
		rule = strings.ToLower(strings.TrimSpace(rule))
		if rule == "" {
			continue
		}
		if rule == "<local>" {
			if !strings.Contains(host, ".") {
				return true
			}
			continue
		}
		if rule == "*" {
			return true
		}
		if strings.HasPrefix(rule, "*.") {
			if strings.HasSuffix(host, rule[1:]) {
				return true
			}
			continue
		}
		if host == rule || strings.HasSuffix(host, "."+rule) {
			return true
		}
	}
	return false
}
