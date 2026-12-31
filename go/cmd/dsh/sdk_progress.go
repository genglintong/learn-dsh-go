package main

import (
	"context"
	"os"
	"slices"

	"dsh-lesson/harness"
	"dsh-lesson/internal/progress"
)

type sdkProgress struct {
	tasks  *progress.TodoConfig
	repeat *progress.RepeatConfig
}

func progressLimit(raw any, minValue int) (int, bool) {
	n, ok := catalogInteger(raw)
	return int(n), ok && n >= int64(minValue) && n <= 9007199254740991 && int64(int(n)) == n
}

func (p *sdkProgress) configure(id string, fields map[string]any) bool {
	if id == "tool-todo" {
		parallel, ok := fields["allowParallelInProgress"].(bool)
		if !ok {
			return false
		}
		c := &progress.TodoConfig{Parallel: parallel, Interval: 64, Chars: 16 * 1024}
		for k, v := range fields {
			if k == "allowParallelInProgress" {
				continue
			}
			reminder, ok := v.(map[string]any)
			if k != "reminder" || !ok {
				return false
			}
			for key, raw := range reminder {
				switch key {
				case "enabled":
					c.Remind, ok = raw.(bool)
				case "intervalSteps":
					c.Interval, ok = progressLimit(raw, 1)
				case "maxReminderChars":
					c.Chars, ok = progressLimit(raw, progress.MinimumChars)
				default:
					return false
				}
				if !ok {
					return false
				}
			}
		}
		p.tasks = c
		return true
	}
	c := &progress.RepeatConfig{Thresholds: []int{3, 5, 8}, Preview: 500}
	for key, value := range fields {
		if key == "argumentsPreviewChars" {
			n, ok := progressLimit(value, 1)
			if !ok {
				return false
			}
			c.Preview = n
			continue
		}
		list, ok := value.([]any)
		if !ok {
			return false
		}
		if key == "thresholds" {
			if len(list) == 0 {
				return false
			}
			c.Thresholds = nil
			for _, v := range list {
				n, ok := progressLimit(v, 2)
				if !ok {
					return false
				}
				c.Thresholds = append(c.Thresholds, n)
			}
			slices.Sort(c.Thresholds)
			if len(slices.Compact(c.Thresholds)) != len(list) {
				return false
			}
			continue
		}
		var patterns []string
		for _, v := range list {
			pattern, ok := v.(string)
			if !ok {
				return false
			}
			patterns = append(patterns, pattern)
		}
		switch key {
		case "include":
			c.Include = progress.Patterns(patterns)
		case "exclude":
			c.Exclude = progress.Patterns(patterns)
		case "restartCountAfter":
			c.Restart = progress.Patterns(patterns)
		default:
			return false
		}
	}
	p.repeat = c
	return true
}
func (s *sdkSession) tasksEnabled() bool {
	return s.hasPresetTool("todo_write") && s.runtime.progress.tasks != nil && os.Getenv("DSH_PROFILE") != "status-only"
}
func (s *sdkSession) taskTool() harness.Tool {
	return progress.Tool(s.runtime.progress.tasks.Parallel, func(items []progress.Item) error { return s.event("todo/write", map[string]any{"todos": items}) })
}
func (s *sdkSession) taskMessageLocked(ctx context.Context) (sdkUserMessage, error) {
	if !s.tasksEnabled() || ctx.Err() != nil {
		return sdkUserMessage{}, ctx.Err()
	}
	text := s.tasks.Due(s.runtime.progress.tasks)
	if text == "" {
		return sdkUserMessage{}, nil
	}
	msg, err := directoryMessage(progress.TodoKind, text)
	if err != nil {
		return sdkUserMessage{}, err
	}
	msg.Source["form"] = "snapshot"
	msg.Source["sections"] = []map[string]string{{"name": progress.TodoKind, "text": text}}
	return msg, nil
}
func (s *sdkSession) repetition(call harness.ToolCall, code harness.Code, failed bool) error {
	switch code {
	case "UNKNOWN_TOOL", "unknown_tool", "tool_denied", "invalid_arguments", harness.ToolAbortedBeforeDispatch:
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	note := s.chain.Observe(s.runtime.progress.repeat, call.Function.Name, call.Function.Arguments, failed)
	if note == nil {
		return nil
	}
	msg, err := directoryMessage(progress.RepeatKind, note.Text)
	if err != nil {
		return err
	}
	msg.Source["form"], msg.Source["summary"] = "notice", note.Summary
	return s.queueStepInputLocked(msg)
}
func validTaskNotice(user sdkUserMessage, text string) bool {
	sections, ok := user.Source["sections"].([]any)
	if !ok || len(sections) != 1 {
		return false
	}
	section, ok := sections[0].(map[string]any)
	return user.Source["form"] == "snapshot" && len(user.Content) == 1 && ok && section["name"] == progress.TodoKind && section["text"] == text
}
func validRepetition(user sdkUserMessage) bool {
	summary, ok := user.Source["summary"].(string)
	return len(user.Content) == 1 && user.Source["form"] == "notice" && ok && summary != ""
}
