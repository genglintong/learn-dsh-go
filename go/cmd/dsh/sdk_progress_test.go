package main

import (
	"dsh-lesson/internal/progress"
	"slices"
	"testing"
)

func TestProgressOptions(t *testing.T) {
	type config = map[string]any
	const todo = "tool-todo"
	const repeat = "repeat-tool-reminder"
	var p sdkProgress
	if !p.configure(todo, config{"allowParallelInProgress": true}) || !p.tasks.Parallel || p.tasks.Remind || p.tasks.Interval != 64 || p.tasks.Chars != 16384 {
		t.Fatal("task defaults")
	}
	if !p.configure(repeat, config{}) || !slices.Equal(p.repeat.Thresholds, []int{3, 5, 8}) || p.repeat.Preview != 500 {
		t.Fatal("repeat defaults")
	}
	if !p.configure(todo, config{"allowParallelInProgress": false, "reminder": config{"maxReminderChars": progress.MinimumChars, "enabled": true, "intervalSteps": 1}}) {
		t.Fatal("minimum reminder")
	}
	if !p.configure(repeat, config{"thresholds": []any{5, 2}, "exclude": []any{"job_*"}, "argumentsPreviewChars": 1}) || !slices.Equal(p.repeat.Thresholds, []int{2, 5}) {
		t.Fatal("sorted thresholds")
	}
	for _, bad := range []config{{}, {"allowParallelInProgress": nil}, {"allowParallelInProgress": 1}, {"allowParallelInProgress": true, "reminder": true}} {
		if p.configure(todo, bad) {
			t.Fatalf("accepted invalid task options %v", bad)
		}
	}
	for _, bad := range []config{{"intervalSteps": 0}, {"intervalSteps": 1.5}, {"maxReminderChars": progress.MinimumChars - 1}, {"unknown": true}} {
		if p.configure(todo, config{"allowParallelInProgress": true, "reminder": bad}) {
			t.Fatalf("accepted invalid reminder options %v", bad)
		}
	}
	for _, bad := range []config{{"thresholds": []any{}}, {"thresholds": []any{2, 3, 2}}, {"thresholds": []any{1}}, {"thresholds": []any{2.5}}, {"include": "x"}, {"exclude": []any{1}}, {"argumentsPreviewChars": 0}, {"missing": []any{}}} {
		if p.configure(repeat, bad) {
			t.Fatalf("accepted invalid thresholds %v", bad)
		}
	}
}
