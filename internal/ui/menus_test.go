package ui

import (
	"reflect"
	"testing"
)

func TestChoiceLabel(t *testing.T) {
	if got := choiceLabel(choice{label: "删除"}); got != "删除" {
		t.Fatalf("plain label = %q", got)
	}
	if got := choiceLabel(choice{label: "删除", submenu: true}); got != "删除…" {
		t.Fatalf("submenu label = %q", got)
	}
	if got := choiceLabel(choice{label: "删除…", submenu: true}); got != "删除…" {
		t.Fatalf("existing ellipsis changed: %q", got)
	}
	if got := choiceLabel(choice{label: "delete...", submenu: true}); got != "delete..." {
		t.Fatalf("ascii ellipsis changed: %q", got)
	}
}

func TestParseTagInputEdgeCases(t *testing.T) {
	cases := []struct {
		in   string
		name string
		msg  string
	}{
		{"v1.0", "v1.0", ""},
		{"v1.0\nrelease notes", "v1.0", "release notes"},
		{"  v1.0  \r\n  line1  \r\n  line2 ", "v1.0", "line1  \n  line2"},
		{"v1.0: hotfix", "v1.0", "hotfix"},
		{"v1.0:", "v1.0", ""},
	}
	for _, c := range cases {
		name, msg := parseTagInput(c.in)
		if name != c.name || msg != c.msg {
			t.Errorf("parseTagInput(%q) = (%q, %q), want (%q, %q)", c.in, name, msg, c.name, c.msg)
		}
	}
}

func TestDiscardPathsDedupesOrigPath(t *testing.T) {
	files := []fileEntry{
		{path: "new.txt", origPath: "old.txt"},
		{path: "same.txt", origPath: "same.txt"},
		{path: "plain.txt"},
	}
	got := discardPaths(files)
	want := []string{"new.txt", "old.txt", "same.txt", "plain.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("discardPaths = %v, want %v", got, want)
	}
}

func TestIndexByte(t *testing.T) {
	if got := indexByte("a:b:c", ':'); got != 1 {
		t.Fatalf("indexByte = %d, want 1", got)
	}
	if got := indexByte("abc", ':'); got != -1 {
		t.Fatalf("indexByte missing = %d, want -1", got)
	}
	if got := indexByte("", ':'); got != -1 {
		t.Fatalf("indexByte empty = %d, want -1", got)
	}
}
