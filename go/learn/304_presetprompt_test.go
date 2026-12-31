package learn

import (
	"testing"
)

func Test304Names(t *testing.T) {
	if PresetDelegates([]string{"spawn", "read"}) != "" {
		t.Fatal("提供方名称不授予调用权限")
	}
	if PresetDelegates([]string{"subagent_fork"}) != "subagent_fork" {
		t.Fatal("只展示现有委派方式")
	}
	if PresetDelegates([]string{"subagent_fork", "subagent"}) != "subagent 或 subagent_fork" {
		t.Fatal("次序稳定")
	}
}
