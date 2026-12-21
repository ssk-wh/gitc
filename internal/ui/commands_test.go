package ui

import (
	"strings"
	"testing"
)

func TestIsHexPrefix(t *testing.T) {
	valid := []string{"abcd", "ABCD", "1234", "deadbeef", strings.Repeat("a", 40)}
	for _, s := range valid {
		if !isHexPrefix(s) {
			t.Fatalf("isHexPrefix(%q) = false, want true", s)
		}
	}
	invalid := []string{"", "abc", "123", "123g", "zzzz", strings.Repeat("a", 41), "12 34"}
	for _, s := range invalid {
		if isHexPrefix(s) {
			t.Fatalf("isHexPrefix(%q) = true, want false", s)
		}
	}
}

func TestSameProjectDir(t *testing.T) {
	a := t.TempDir()
	b := t.TempDir()
	if !sameProjectDir(a, a) {
		t.Fatal("same dir should compare equal")
	}
	if sameProjectDir(a, b) {
		t.Fatal("different dirs should not compare equal")
	}
	if !sameProjectDir(a, a+string(filepathSeparatorForTest())) {
		t.Fatal("trailing separator should still compare equal")
	}
}

func filepathSeparatorForTest() rune {
	return '/'
}

func TestRenderPathList(t *testing.T) {
	if got := renderPathList([]string{"a", "b"}, 3); got != "a\nb" {
		t.Fatalf("renderPathList short = %q", got)
	}
	got := renderPathList([]string{"a", "b", "c", "d"}, 2)
	want := "a\nb\n… (+2)"
	if got != want {
		t.Fatalf("renderPathList truncated = %q, want %q", got, want)
	}
}
