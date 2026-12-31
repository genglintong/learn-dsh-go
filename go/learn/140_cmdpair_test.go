package learn

import (
	"testing"
)

func Test140Pair(t *testing.T) {
	rows := []CommandLog{{"done", "a", "", "past"}, {"run", "a", "goal", ""}, {"run", "b", "goal", ""}, {"done", "b", "", "second"}, {"done", "a", "", "first"}}
	if _, ok := PairCommand(rows[:4], "a"); ok {
		t.Fatal("借用了另一个结果")
	}
	if got, ok := PairCommand(rows, "a"); !ok || got != "first" {
		t.Fatal(got, ok)
	}
	if got, ok := PairCommand(rows, "b"); !ok || got != "second" {
		t.Fatal(got, ok)
	}
	if _, ok := PairCommand(rows, "c"); ok {
		t.Fatal("未知编号")
	}
}
