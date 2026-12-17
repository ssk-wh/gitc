// Package workspace 读写项目根目录下的 .gitc-workspace 文件。
package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// File 是 workspace 文件内容。
type File struct {
	Version  int      `json:"version"`
	Projects []string `json:"projects"`
	// LastProject 是上次选中的项目区行路径（项目节点或 worktree 行）。
	LastProject string `json:"last_project,omitempty"`
	// LastWorktree 非空时表示上次选中的是 worktree 行（值为 worktree 路径）。
	LastWorktree string `json:"last_worktree,omitempty"`
	// LastBranch 是上次选中的左侧分支区条目 key（如 b:main、r:origin/main）。
	LastBranch string `json:"last_branch,omitempty"`
}

// Name 是 workspace 文件名。
const Name = ".gitc-workspace"

// Path 返回仓库根目录下的 workspace 文件路径。
func Path(root string) string { return filepath.Join(root, Name) }

// Load 读取 workspace；文件不存在时返回零值。
func Load(root string) (File, error) {
	var f File
	b, err := os.ReadFile(Path(root))
	if err != nil {
		if os.IsNotExist(err) {
			return f, nil
		}
		return f, err
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return File{}, err
	}
	return f, nil
}

// Save 写入 workspace 文件（仅项目列表，清空选中状态）。
func Save(root string, projects []string) error {
	return Write(root, File{Version: 1, Projects: projects})
}

// Write 写入完整的 workspace 文件内容。
func Write(root string, f File) error {
	if f.Version == 0 {
		f.Version = 1
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(Path(root), append(b, '\n'), 0o644); err != nil {
		return err
	}
	excludeWorkspace(root)
	return nil
}

// excludeWorkspace 把 workspace 文件名写入仓库公共 .git/info/exclude，避免它出现在 git status 中。
// 链接 worktree 的 .git 是文件（gitdir: ...），需要沿 commondir 找到主仓库的公共 git 目录。
func excludeWorkspace(root string) {
	gitDir := resolveCommonGitDir(root)
	if gitDir == "" {
		return
	}
	infoDir := filepath.Join(gitDir, "info")
	if err := os.MkdirAll(infoDir, 0o755); err != nil {
		return
	}
	exclude := filepath.Join(infoDir, "exclude")
	if data, err := os.ReadFile(exclude); err == nil && strings.Contains(string(data), "/"+Name) {
		return
	}
	f, err := os.OpenFile(exclude, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString("\n# gitc workspace\n/" + Name + "\n")
}

// resolveCommonGitDir 返回 root 所属仓库的公共 git 目录；
// 普通仓库为 .git 目录，链接 worktree 解析 .git 文件的 gitdir 与 commondir。
func resolveCommonGitDir(root string) string {
	gitPath := filepath.Join(root, ".git")
	st, err := os.Stat(gitPath)
	if err != nil {
		return ""
	}
	if st.IsDir() {
		return gitPath
	}
	data, err := os.ReadFile(gitPath)
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(string(data))
	if !strings.HasPrefix(line, "gitdir:") {
		return ""
	}
	gd := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
	if gd == "" {
		return ""
	}
	if !filepath.IsAbs(gd) {
		gd = filepath.Join(root, gd)
	}
	gd = filepath.Clean(gd)
	if cb, err := os.ReadFile(filepath.Join(gd, "commondir")); err == nil {
		cd := strings.TrimSpace(string(cb))
		if cd != "" {
			if !filepath.IsAbs(cd) {
				cd = filepath.Join(gd, cd)
			}
			return filepath.Clean(cd)
		}
	}
	return gd
}
