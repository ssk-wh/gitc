package main

import (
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
