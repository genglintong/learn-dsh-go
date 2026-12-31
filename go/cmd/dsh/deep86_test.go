//go:build unix

package main

import (
	"context"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDeep86NoRecoveredHandle(t *testing.T) {
	cwd, home := t.TempDir(), t.TempDir()
	var handle atomic.Value
	var checks atomic.Int32
	model := func(_ context.Context, input scriptInput) scriptBlock {
		if input.has("run-command") {
			return scriptCall("run", "bash", map[string]any{"command": "printf price", "description": "check price", "run_in_background": true})
		}
		if b, ok := input.result("run"); ok {
			if b.IsError || len(b.Content) != 1 {
				t.Error("没有启动独立的后台命令")
				return scriptAnswer("end")
			}
			id := regexp.MustCompile("bash-[a-f0-9]{16}").FindString(b.Content[0].Text)
			if id == "" {
				t.Error("启动结果缺少作业编号")
				return scriptAnswer("end")
			}
			handle.Store(id)
			return scriptCall("collect", "job_output", map[string]any{"job_id": id, "wait": true})
		}
		if b, ok := input.result("collect"); ok {
			if b.IsError || len(b.Content) != 1 || !strings.Contains(b.Content[0].Text, "status: completed") {
				t.Error("等待完成没有看到终态")
			} else {
				checks.Add(1)
			}
		}
		if input.has("inspect-old") {
			return scriptCall("inspect", "job_list", map[string]any{})
		}
		if b, ok := input.result("inspect"); ok {
			if b.IsError || len(b.Content) != 1 || b.Content[0].Text != "(no background jobs)" {
				t.Error("重启后列表必须为空")
			} else {
				checks.Add(1)
			}
			return scriptCall("stale", "job_kill", map[string]any{"job_id": handle.Load()})
		}
		if b, ok := input.result("stale"); ok {
			if !b.IsError || len(b.Content) != 1 || !strings.Contains(b.Content[0].Text, "unknown job") {
				t.Error("历史中的编号不能继续控制进程")
			} else {
				checks.Add(1)
			}
		}
		return scriptAnswer("end")
	}
	runIsolatedSDK(t, cwd, home, "jobs", model, func(s localScenario) { s.ask("run-command") })
	if handle.Load() == nil {
		t.Fatal("第一轮必须拿到作业编号")
	}
	runIsolatedSDK(t, cwd, home, "jobs", model, func(s localScenario) {
		s.call("session/resume", map[string]string{"sessionId": "desk"})
		s.ask("inspect-old")
	})
	if checks.Load() != 3 {
		t.Fatalf("实测完成、空列表和旧编号，实际完成 %d 个检查", checks.Load())
	}
}
