package git

import (
	"reflect"
	"testing"
)

func TestSplitArgsQuoting(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{`git commit -m "hello world"`, []string{"git", "commit", "-m", "hello world"}},
		{`git log --grep='a b'`, []string{"git", "log", "--grep=a b"}},
		{`a\ b c`, []string{"a b", "c"}},
		{`'a\b'`, []string{`a\b`}},
		{`abc\`, []string{`abc\`}},
		{`   `, nil},
		{`"unterminated arg`, []string{"unterminated arg"}},
	}
	for _, c := range cases {
		got := SplitArgs(c.in)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("SplitArgs(%q) = %#v, want %#v", c.in, got, c.want)
		}
	}
}

func TestLiteralPathspecs(t *testing.T) {
	if got := literalPathspec("a b.txt"); got != ":(literal)a b.txt" {
		t.Fatalf("literalPathspec = %q", got)
	}
	got := literalPathspecs([]string{"a", "b c"})
	want := []string{":(literal)a", ":(literal)b c"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("literalPathspecs = %v, want %v", got, want)
	}
	if out := literalPathspecs(nil); len(out) != 0 {
		t.Fatalf("literalPathspecs(nil) = %v", out)
	}
}

func TestRemotePathHelpers(t *testing.T) {
	if !isWindowsAbsPath("C:/repo") || !isWindowsAbsPath("c:/repo") {
		t.Fatal("isWindowsAbsPath should accept drive paths with forward slash")
	}
	if isWindowsAbsPath(`C:\repo`) || isWindowsAbsPath("/home/user/repo") || isWindowsAbsPath("relative/path") {
		t.Fatal("isWindowsAbsPath accepted non-canonical path")
	}
	if got := normalizeWindowsPath(`c:\repo\sub/`); got != "C:/repo/sub/" {
		t.Fatalf("normalizeWindowsPath = %q", got)
	}
	if got := toWindowsPath("C:/repo/sub"); got != "C:/repo/sub" {
		t.Fatalf("toWindowsPath = %q", got)
	}
	if got := cmdPath("C:/repo/sub"); got != `C:\repo\sub` {
		t.Fatalf("cmdPath = %q", got)
	}
}

func TestWindowsDriveParsing(t *testing.T) {
	got := parseWindowsDrives("C:\nD:\nc:\nnot-a-drive\n")
	if len(got) != 2 || got[0] != "C:" || got[1] != "D:" {
		t.Fatalf("parseWindowsDrives = %v", got)
	}
	if !isWindowsDriveRoot("C:/") || !isWindowsDriveRoot("D:\\") {
		t.Fatal("isWindowsDriveRoot rejected drive root")
	}
	if isWindowsDriveRoot("C:/repo") {
		t.Fatal("isWindowsDriveRoot accepted nested path")
	}
}
