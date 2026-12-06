// Package stats 在本地记录匿名的产品漏斗事件。
// 只写本机配置文件目录，不联网、不含仓库路径/分支名/提交内容。
package stats

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Event 是一个本地漏斗事件。
type Event struct {
	At   time.Time `json:"at"`
	Name string    `json:"name"`
	Dur  int64     `json:"dur_ms,omitempty"`
	OK   bool      `json:"ok"`
}

const maxLines = 5000

// configDir 可在测试中替换。
var configDir = os.UserConfigDir

// Path 返回本地事件文件路径。
func Path() string {
	dir, err := configDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "gitc", "stats.jsonl")
}

// Record 追加一个事件；任何失败都静默，统计不能影响主流程。
func Record(name string, dur time.Duration, ok bool) {
	p := Path()
	if p == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	b, err := json.Marshal(Event{At: time.Now(), Name: name, Dur: dur.Milliseconds(), OK: ok})
	if err != nil {
		return
	}
	_, _ = f.Write(append(b, '\n'))
}

// Load 读取全部事件（最多 maxLines 条）。
func Load() []Event {
	p := Path()
	if p == "" {
		return nil
	}
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var e Event
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.Name != "" {
			out = append(out, e)
		}
	}
	if len(out) > maxLines {
		out = out[len(out)-maxLines:]
	}
	return out
}

// Summary 返回按事件名统计的次数与最近时间。
type Summary struct {
	Counts map[string]int
	Last   map[string]time.Time
	First  time.Time
	Total  int
}

// Summarize 统计事件。
func Summarize(events []Event) Summary {
	s := Summary{Counts: map[string]int{}, Last: map[string]time.Time{}}
	for _, e := range events {
		s.Counts[e.Name]++
		s.Last[e.Name] = e.At
		if s.First.IsZero() || e.At.Before(s.First) {
			s.First = e.At
		}
	}
	s.Total = len(events)
	return s
}

// Names 返回排序后的事件名。
func (s Summary) Names() []string {
	names := make([]string, 0, len(s.Counts))
	for n := range s.Counts {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
