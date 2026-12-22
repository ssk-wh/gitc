package update

import (
	"errors"
	"fmt"
)

// mirrorHintError 标记由网络/查询失败引起的错误；命令层仅对这类错误提示 GITC_MIRROR。
type mirrorHintError struct{ err error }

func (e *mirrorHintError) Error() string { return e.err.Error() }
func (e *mirrorHintError) Unwrap() error { return e.err }

func withMirrorHint(err error) error { return &mirrorHintError{err: err} }

// ShouldHintMirror 判断更新失败是否应提示用户设置 GITC_MIRROR。
func ShouldHintMirror(err error) bool {
	var m *mirrorHintError
	return errors.As(err, &m)
}

// httpStatusError 记录 HTTP 状态码，便于区分发布尚未就绪（404）与网络故障。
type httpStatusError struct{ code int }

func (e *httpStatusError) Error() string { return fmt.Sprintf("HTTP %d", e.code) }
