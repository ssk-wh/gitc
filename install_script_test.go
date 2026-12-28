package main

import (
	"os"
	"strings"
	"testing"
)

// TestInstallScriptsMatchReleaseAssets 固定一键安装脚本与发布流水线的资产命名一致：
// Release 只发布带版本号的安装包（Linux deb / macOS pkg / Windows 自包含 exe）。
func TestInstallScriptsMatchReleaseAssets(t *testing.T) {
	sh, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	shText := strings.ReplaceAll(string(sh), "\r\n", "\n")
	for _, want := range []string{
		`pkg="gitc-${tag}-linux-${arch}.deb"`,
		`pkg="gitc-${tag}-darwin-${arch}.pkg"`,
		"dpkg-deb -x",
		"pkgutil --expand-full",
		"SHA256SUMS",
		"GITC_VERSION",
		"GITC_MIRROR",
		`MIRROR="${GITC_MIRROR:-}"`,
		`if [ -z "$MIRROR" ]; then`,
		"下载 SHA256SUMS 失败",
		"SHA256 校验失败",
	} {
		if !strings.Contains(shText, want) {
			t.Errorf("install.sh 缺少关键逻辑 %q", want)
		}
	}
	for _, obsolete := range []string{
		`name="gitc-${os}-${arch}"`,
		`$base/$name`,
		"gh-proxy.com",
		`MIRROR:-http`,
	} {
		if strings.Contains(shText, obsolete) {
			t.Errorf("install.sh 仍包含禁止的逻辑 %q", obsolete)
		}
	}
	if strings.Contains(shText, "if download \"$base/SHA256SUMS\"") {
		t.Error("install.sh 仍会在 SHA256SUMS 下载失败时静默跳过校验")
	}

	ps, err := os.ReadFile("install.ps1")
	if err != nil {
		t.Fatal(err)
	}
	psText := strings.ReplaceAll(string(ps), "\r\n", "\n")
	for _, want := range []string{
		`$name = "gitc-$tag-windows-$Arch.exe"`,
		`--dir $BinDir --silent`,
		`--silent`,
		"SHA256SUMS",
		"GITC_VERSION",
		"GITC_MIRROR",
		`$Mirror = if ($env:GITC_MIRROR) { $env:GITC_MIRROR } else { $null }`,
		`if (-not $Mirror) {`,
		"Failed to download SHA256SUMS",
		"SHA256 mismatch",
	} {
		if !strings.Contains(psText, want) {
			t.Errorf("install.ps1 缺少关键逻辑 %q", want)
		}
	}
	for _, forbidden := range []string{
		`"gitc-windows-$Arch.exe"`,
		"gh-proxy.com",
		"SHA256 check skipped",
	} {
		if strings.Contains(psText, forbidden) {
			t.Errorf("install.ps1 仍包含禁止的逻辑 %q", forbidden)
		}
	}
}
