package stats

import (
	"testing"
	"time"
)

func TestRecordLoadSummarize(t *testing.T) {
	dir := t.TempDir()
	old := configDir
	configDir = func() (string, error) { return dir, nil }
	defer func() { configDir = old }()

	Record("start", 0, true)
	Record("commit", 150*time.Millisecond, true)
	events := Load()
	if len(events) != 2 {
		t.Fatalf("events = %d, want 2", len(events))
	}
	sum := Summarize(events)
	if sum.Total != 2 || sum.Counts["start"] != 1 || sum.Counts["commit"] != 1 {
		t.Fatalf("summary = %+v", sum)
	}
	if sum.First.IsZero() || sum.Last["commit"].IsZero() {
		t.Fatalf("时间未记录: %+v", sum)
	}
	if events[1].Dur != 150 {
		t.Fatalf("dur = %d, want 150", events[1].Dur)
	}
}

func TestLoadMissingFile(t *testing.T) {
	dir := t.TempDir()
	old := configDir
	configDir = func() (string, error) { return dir, nil }
	defer func() { configDir = old }()

	if events := Load(); len(events) != 0 {
		t.Fatalf("空目录应没有事件: %+v", events)
	}
}
