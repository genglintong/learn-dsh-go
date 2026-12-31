package learn

import (
	"testing"
)

func Test273Choice(t *testing.T) {
	now, next := StepChoice("a", "", "b", false)
	if now != "a" || next != "b" {
		t.Fatal("在途步骤不应换模型")
	}
	now, next = StepChoice(now, next, "c", false)
	if now != "a" || next != "c" {
		t.Fatal("只保留最后选择")
	}
	now, next = StepChoice(now, next, "", true)
	if now != "c" || next != "" {
		t.Fatal("下一步必须消费等待值")
	}
	if v, w := StepChoice(now, next, "", true); v != "c" || w != "" {
		t.Fatal("后续步骤保持已接纳的模型")
	}
}
