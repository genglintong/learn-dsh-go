package main

import (
	"errors"
	"strings"
	"testing"
)

func TestDeep389Failure(t *testing.T) {
	for _, msg := range []string{"unknown_session", "session_already_open", "subagent session sample", "unexpected detail", "invalid_config"} {
		got := oneShotFailure(errors.New(msg))
		if strings.Contains(got, "sample") || strings.Contains(got, "detail") || got == "" {
			t.Error("不得把任意错误正文写入机器输出")
		}
		if msg == "unknown_session" && !strings.Contains(got, "does not exist") {
			t.Error("没有恢复提示")
		}
		if msg == "invalid_config" && got != msg {
			t.Error("错误类别被吞掉")
		}
	}
}
