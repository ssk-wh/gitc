package update

import (
	"net/http"
	"net/url"
	"testing"
)

func proxyURL(t *testing.T, pf func(*http.Request) (*url.URL, error), raw string) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, raw, nil)
	if pf == nil {
		return ""
	}
	u, err := pf(req)
	if err != nil {
		t.Fatalf("proxy func: %v", err)
	}
	if u == nil {
		return ""
	}
	return u.String()
}

func TestProxyFromWinINET(t *testing.T) {
	pf := proxyFromWinINET("127.0.0.1:7890", "<local>;*.corp.example")
	if got := proxyURL(t, pf, "https://github.com/x"); got != "http://127.0.0.1:7890" {
		t.Fatalf("默认代理 = %q", got)
	}
	if got := proxyURL(t, pf, "http://localhost/x"); got != "" {
		t.Fatalf("localhost 应绕过代理: %q", got)
	}
	if got := proxyURL(t, pf, "https://a.corp.example/x"); got != "" {
		t.Fatalf("*.corp.example 应绕过代理: %q", got)
	}

	pf = proxyFromWinINET("http=10.0.0.1:80;https=10.0.0.2:443", "")
	if got := proxyURL(t, pf, "https://api.github.com/x"); got != "http://10.0.0.2:443" {
		t.Fatalf("https 代理 = %q", got)
	}
	if got := proxyURL(t, pf, "http://github.com/x"); got != "http://10.0.0.1:80" {
		t.Fatalf("http 代理 = %q", got)
	}

	if proxyFromWinINET("", "") != nil {
		t.Fatal("空代理应返回 nil")
	}
}

func TestNewHTTPClientUsesProxy(t *testing.T) {
	c := newHTTPClient(0)
	if c == nil || c.Transport == nil {
		t.Fatal("HTTP 客户端未创建")
	}
}
