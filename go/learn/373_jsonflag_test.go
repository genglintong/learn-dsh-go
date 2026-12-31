package learn

import (
	"testing"
)

func Test373Channel(t *testing.T) {
	if !WantsJSON([]string{"--bad", "--json"}) {
		t.Error("解析失败也需要机器错误")
	}
	if WantsJSON([]string{"--session-id", "--json"}) || WantsJSON([]string{"--", "--json"}) {
		t.Error("把正文或值当开关")
	}
	if !WantsJSON([]string{"--session-id=s", "--json"}) {
		t.Error("连写选项不会再吃一个值")
	}
}
