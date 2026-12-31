package learn

import (
	"testing"
)

func Test257Resume(t *testing.T) {
	if EffortAfterResume("low", true, true, "max") != "max" {
		t.Fatal("默认值被写死")
	}
	if EffortAfterResume("low", false, true, "max") != "low" {
		t.Fatal("丢失明确选择")
	}
	if EffortAfterResume("low", false, false, "max") != "max" {
		t.Fatal("旧路线强度串到了新模型")
	}
	if EffortAfterResume("", false, true, "high") != "high" {
		t.Fatal("没有选择时重新求值")
	}
}
