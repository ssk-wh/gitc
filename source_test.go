package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoRawControlCharsInSource 源码中禁止出现裸 CR 控制字符（\r 必须写成转义）。
// 历史教训：下载进度曾直接内嵌裸 CR 实现同行刷新，后续编辑时被格式化工具
// 当成换行改成了 "\n"，导致进度变成不断新增行。裸控制字符在编辑器/格式化中
// 容易被静默改写，必须通过转义和测试固定行为。
func TestNoRawControlCharsInSource(t *testing.T) {
	skipDir := map[string]bool{
		".git": true, "tmp": true, "dist": true, ".claude": true,
		"node_modules": true, "vendor": true,
	}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != "." && skipDir[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", path, err)
		}
		for i := 0; i+1 < len(b); i++ {
			if b[i] == '\r' && b[i+1] != '\n' {
				line := 1 + bytes.Count(b[:i], []byte("\n"))
				t.Errorf("%s:%d 含裸 CR 控制字符，请改用 \\r 转义", path, line)
				break
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历源码失败: %v", err)
	}
}
