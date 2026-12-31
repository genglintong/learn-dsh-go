package learn

import (
	"testing"
)

func Test389Diagnostic(t *testing.T) {
	if got := StartupFailure("argv", "flag", true); got != "stdout 选项错误" {
		t.Error(got)
	}
	if got := StartupFailure("boot", "missing", true); got != "stdout + stderr 会话不存在" {
		t.Error(got)
	}
	if got := StartupFailure("boot", "unknown details", false); got != "stderr 无法启动" {
		t.Error(got)
	}
}
