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
	shText := string(sh)
	for _, want := range []string{
		`pkg="gitc-${tag}-linux-${arch}.deb"`,
		`pkg="gitc-${tag}-darwin-${arch}.pkg"`,
		"dpkg-deb -x",
		"pkgutil --expand-full",
		"SHA256SUMS",
		"GITC_VERSION",
		"GITC_MIRROR",
	} {
		if !strings.Contains(shText, want) {
			t.Errorf("install.sh 缺少关键逻辑 %q", want)
		}
	}
	for _, obsolete := range []string{
		`name="gitc-${os}-${arch}"`,
		`$base/$name`,
	} {
		if strings.Contains(shText, obsolete) {
			t.Errorf("install.sh 仍包含旧裸二进制资产逻辑 %q", obsolete)
		}
	}

	ps, err := os.ReadFile("install.ps1")
	if err != nil {
		t.Fatal(err)
	}
	psText := string(ps)
	for _, want := range []string{
		`$name = "gitc-$tag-windows-$Arch.exe"`,
		`--dir $BinDir --silent`,
		`--silent`,
		"SHA256SUMS",
		"GITC_VERSION",
		"GITC_MIRROR",
	} {
		if !strings.Contains(psText, want) {
			t.Errorf("install.ps1 缺少关键逻辑 %q", want)
		}
	}
	if strings.Contains(psText, `"gitc-windows-$Arch.exe"`) {
		t.Error("install.ps1 仍包含旧无版本 Windows 资产名")
	}
}
