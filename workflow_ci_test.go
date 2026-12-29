package main

import (
	"os"
	"strings"
	"testing"
)

// TestWorkflowMacOSRunnerFixed 固定 CI 的 macOS runner，避免 macos-latest 镜像迁移期间无 runner 长时间排队被取消。
func TestWorkflowMacOSRunnerFixed(t *testing.T) {
	files := []string{".github/workflows/test.yml", ".github/workflows/release.yml"}
	sawTestMacOS15 := false
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
			trimmed := strings.TrimSpace(line)
			if (strings.HasPrefix(trimmed, "os:") || strings.HasPrefix(trimmed, "runs-on:")) &&
				strings.Contains(trimmed, "macos-latest") {
				t.Errorf("%s:%d 不应使用 macos-latest：%s", file, i+1, trimmed)
			}
			if file == ".github/workflows/test.yml" && strings.Contains(trimmed, "macos-15") {
				sawTestMacOS15 = true
			}
		}
	}
	if !sawTestMacOS15 {
		t.Fatal(".github/workflows/test.yml 的 macOS 测试矩阵应固定为 macos-15")
	}
}
