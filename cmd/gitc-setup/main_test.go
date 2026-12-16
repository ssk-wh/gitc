package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestVerifySHA(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "gitc-windows-amd64.exe")
	data := []byte("hello gitc")
	if err := os.WriteFile(file, data, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	good := hex.EncodeToString(sum[:]) + "  gitc-windows-amd64.exe\n"
	sums := filepath.Join(dir, "SHA256SUMS")
	if err := os.WriteFile(sums, []byte(good), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifySHA(sums, "gitc-windows-amd64.exe", file); err != nil {
		t.Fatalf("应校验通过: %v", err)
	}
	if err := os.WriteFile(sums, []byte("deadbeef  gitc-windows-amd64.exe\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifySHA(sums, "gitc-windows-amd64.exe", file); err == nil {
		t.Fatal("哈希不一致应报错")
	}
	if err := verifySHA(sums, "gitc-windows-arm64.exe", file); err == nil {
		t.Fatal("缺少资产应报错")
	}
}

// TestExtractPayload 内置 gzip 压缩的 gitc 二进制应能正确解压还原。
func TestExtractPayload(t *testing.T) {
	orig := []byte("fake gitc binary payload for test")
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(orig); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "gitc.exe")
	if err := extractPayload(buf.Bytes(), dst); err != nil {
		t.Fatalf("extractPayload: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, orig) {
		t.Fatalf("解压内容不一致: got %q want %q", got, orig)
	}
	if err := extractPayload([]byte("not gzip"), dst); err == nil {
		t.Fatal("非法压缩数据应报错")
	}
}
