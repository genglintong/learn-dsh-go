package progress

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"

	"dsh-lesson/internal/wiretext"
)

const TodoKind = "todo-reminder"
const prefix = "<system-reminder>\nAn open task list has remained unchanged while the work continued. Reconcile it with actual progress before proceeding when the list is still useful. Invoke `todo_write` with `todos` set to the entire replacement array: move finished work to `completed` as soon as it finishes, mark work currently underway `in_progress`, and leave later work `pending`. Rebuild the array when its items no longer match the task. If tracking adds no value, clear the recorded list with `todos: []`. Keep this maintenance note out of the response to the user.\n\nCurrent todo list:"
const suffix = "</system-reminder>"
const omitted = "[todo items outside this excerpt omitted; rebuild or clear the list instead of guessing their contents]"
const MinimumChars = len(prefix) + len(omitted) + len(suffix) + 2 // All three constants are ASCII.

type TodoConfig struct {
	Parallel, Remind bool
	Interval, Chars  int
}
type Tasks struct {
	Visible []Item
	Open    []Item
	Since   int
}

// Apply folds the same committed events during live operation and replay.
// A new turn clears the visible panel, not the independent reminder clock.
func (s *Tasks) Apply(kind string, data json.RawMessage) error {
	switch kind {
	case "turn/start":
		s.Visible = nil
	case "todo/write":
		var update struct{ Todos []Item }
		if json.Unmarshal(data, &update) != nil || update.Todos == nil {
			return errors.New("invalid task list")
		}
		for _, item := range update.Todos {
			if !item.known() || item.Content == "" {
				return errors.New("invalid task")
			}
		}
		s.Visible, s.Open, s.Since = update.Todos, nil, 0
		if slices.ContainsFunc(update.Todos, func(t Item) bool { return t.Status != Completed }) {
			s.Open = update.Todos
		}
	case "assistant/message":
		if s.Open != nil {
			s.Since++
		}
	case "user/message":
		if s.Open == nil {
			return nil
		}
		var m struct{ Source struct{ Kind string } }
		if json.Unmarshal(data, &m) != nil {
			return errors.New("invalid message")
		}
		if m.Source.Kind == TodoKind {
			s.Since = 0
		}
	}
	return nil
}

func (s Tasks) Due(config *TodoConfig) string {
	if config == nil || !config.Remind || s.Since < config.Interval || s.Open == nil {
		return ""
	}
	return Excerpt(s.Open, config.Chars)
}

func units(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// Excerpt keeps complete JSON-quoted lines with their original numbers.
// Prefer the first unfinished item, its predecessor, following work, then
// any earlier completed lines which still fit.
func Excerpt(items []Item, maxChars int) string {
	first := slices.IndexFunc(items, func(i Item) bool { return i.Status != Completed })
	if first < 0 {
		return ""
	}
	lines := make([]string, len(items))
	for i, item := range items {
		lines[i] = fmt.Sprintf("%d. [%s] %s", i+1, item.Status, wiretext.JSON(item.Content))
	}
	full := prefix + "\n" + strings.Join(lines, "\n") + "\n" + suffix
	if units(full) <= maxChars {
		return full
	}
	room := maxChars - MinimumChars
	left, right := first, first
	take := func(line string) bool {
		size := units(line) + 1
		if size > room {
			return false
		}
		room -= size
		return true
	}
	if take(lines[first]) {
		right++
		if first > 0 && take(lines[first-1]) {
			left--
		}
		for right < len(lines) && take(lines[right]) {
			right++
		}
		for left > 0 && take(lines[left-1]) {
			left--
		}
	}
	if left == right {
		return prefix + "\n" + omitted + "\n" + suffix
	}
	return prefix + "\n" + strings.Join(lines[left:right], "\n") + "\n" + omitted + "\n" + suffix
}
