package ui

import (
	"strings"
	"testing"
)

func TestStrWidthTruncatePadRight(t *testing.T) {
	cases := []struct {
		s     string
		width int
	}{
		{"hello", 3},
		{"中文ab", 4},
		{"abcdefgh", 6},
		{"", 4},
		{"abc", 10},
	}
	for _, c := range cases {
		if got := strWidth(c.s); c.s == "" && got != 0 {
			t.Fatalf("strWidth(%q) = %d, want 0", c.s, got)
		}
		got := truncate(c.s, c.width)
		if w := strWidth(got); w > c.width {
			t.Fatalf("truncate(%q, %d) width = %d, want <= %d", c.s, c.width, w, c.width)
		}
		if got := padRight(c.s, c.width); strWidth(got) > c.width || (strWidth(c.s) < c.width && strWidth(got) != c.width) {
			t.Fatalf("padRight(%q, %d) width = %d, want <= %d (and == when input fits)", c.s, c.width, strWidth(got), c.width)
		}
	}
	if truncate("hello", 0) != "" || padRight("hello", 0) != "" {
		t.Fatal("width <= 0 must return empty string")
	}
}

func TestWrapTextAndStripColumnPrefix(t *testing.T) {
	if got := wrapText("abcdefgh", 4); got != "abcd\nefgh" {
		t.Fatalf("wrapText ascii = %q", got)
	}
	if got := wrapText("中文中文", 4); got != "中文\n中文" {
		t.Fatalf("wrapText CJK = %q", got)
	}
	if got := wrapText("a\nb", 10); got != "a\nb" {
		t.Fatalf("wrapText newline = %q", got)
	}
	if got := wrapText("abc", 0); got != "abc" {
		t.Fatalf("wrapText width<=0 = %q", got)
	}

	rest, removed := stripColumnPrefix("abcdef", 2)
	if rest != "cdef" || removed != 2 {
		t.Fatalf("stripColumnPrefix ascii = (%q, %d)", rest, removed)
	}
	rest, removed = stripColumnPrefix("中文abc", 1)
	if rest != "文abc" || removed != 2 {
		t.Fatalf("stripColumnPrefix CJK = (%q, %d)", rest, removed)
	}
	if rest, removed := stripColumnPrefix("", 3); rest != "" || removed != 0 {
		t.Fatalf("stripColumnPrefix empty = (%q, %d)", rest, removed)
	}
}

func TestScrollThumbAndJoinFooter(t *testing.T) {
	if _, _, ok := scrollThumb(0, 5, 5, 10); ok {
		t.Fatal("thumb should be hidden when content fits")
	}
	start, thumb, ok := scrollThumb(0, 10, 5, 10)
	if !ok || start != 0 || thumb != 5 {
		t.Fatalf("scrollThumb top = (%d, %d, %v)", start, thumb, ok)
	}
	start, thumb, ok = scrollThumb(5, 10, 5, 10)
	if !ok || start != 5 || thumb != 5 {
		t.Fatalf("scrollThumb bottom = (%d, %d, %v)", start, thumb, ok)
	}

	line := joinFooter("abc", "xy", 10)
	if strWidth(line) != 10 || !strings.HasPrefix(line, "abc") || !strings.HasSuffix(line, "xy") {
		t.Fatalf("joinFooter = %q (width %d)", line, strWidth(line))
	}
	if got := joinFooter("left", "toolong", 3); got != "too" && strWidth(got) > 3 {
		t.Fatalf("joinFooter narrow = %q", got)
	}
}

func TestFinalizeViewClampsToTerminal(t *testing.T) {
	a := &App{width: 5, height: 2}
	out := a.finalizeView("abcdef\n12\nxyz\nignored")
	lines := strings.Split(out, "\n")
	if len(lines) != 2 {
		t.Fatalf("finalizeView returned %d lines, want 2", len(lines))
	}
	for i, ln := range lines {
		if strWidth(ln) != 5 {
			t.Fatalf("line %d width = %d, want 5 (%q)", i, strWidth(ln), ln)
		}
	}
	if empty := (&App{}).finalizeView("x"); empty != "" {
		t.Fatalf("zero-size finalizeView = %q, want empty", empty)
	}
}
