package git

import (
	"errors"
	"fmt"
	"testing"
)

// 只有真正的“不是 git 仓库”才应进入初始化引导。
func TestIsNotRepoError(t *testing.T) {
	nonRepo := &GitError{Args: []string{"rev-parse"}, Output: "fatal: not a git repository (or any of the parent directories): .git\n", Err: errors.New("exit status 128")}
	if !IsNotRepoError(fmt.Errorf("当前目录不是 git 仓库: %w", nonRepo)) {
		t.Fatal("非仓库错误未识别")
	}
	for _, err := range []error{
		errors.New("未找到可用的 git，请先安装 git >= 2.20"),
		errors.New("git 版本过低（2.20.1），需要 >= 2.20"),
		&GitError{Output: "fatal: detected dubious ownership in repository at '/x'", Err: errors.New("exit status 128")},
	} {
		if IsNotRepoError(err) {
			t.Fatalf("误判为非仓库: %v", err)
		}
	}
}
