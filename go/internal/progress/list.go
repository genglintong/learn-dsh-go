// Package progress separates a turn's visible task list, the durable reminder
// schedule and the short-lived history of repeated direct tool calls.
package progress

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"dsh-lesson/internal/wiretext"
)

const (
	ToolName  = "todo_write"
	Pending   = "pending"
	Active    = "in_progress"
	Completed = "completed"
)

type Item struct {
	Content string `json:"content"`
	Status  string `json:"status"`
}

func (it Item) known() bool {
	return it.Status == Pending || it.Status == Active || it.Status == Completed
}

// Parse first checks every declared property, just like the tool schema.
// Only after the shape is valid can we enforce rules across the whole list.
func Parse(args map[string]any, parallel bool) ([]Item, error) {
	raw, has := args["todos"]
	if !has {
		return nil, fmt.Errorf("missing required property \"todos\"")
	}
	input, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("\"todos\" must be an array")
	}
	items := make([]Item, len(input))
	var violations []string
	add := func(format string, a ...any) { violations = append(violations, fmt.Sprintf(format, a...)) }
	for i, entry := range input {
		path := fmt.Sprintf("todos[%d]", i)
		item, ok := entry.(map[string]any)
		if !ok {
			add("%q must be an object", path)
			continue
		}
		for _, key := range []string{"content", "status"} {
			if _, present := item[key]; !present {
				add("missing required property %q", path+"."+key)
			}
		}
		for _, key := range []string{"content", "status"} {
			v, present := item[key]
			if !present {
				continue
			}
			text, ok := v.(string)
			if !ok {
				add("%q must be a string", path+"."+key)
				continue
			}
			if key == "content" {
				items[i].Content = text
				continue
			}
			items[i].Status = text
			if !items[i].known() {
				add(`"%s.status" must be one of ["pending","in_progress","completed"]`, path)
			}
		}
		var extras []string
		for name := range item {
			if name != "content" && name != "status" {
				extras = append(extras, name)
			}
		}
		slices.SortFunc(extras, compareKeys)
		for _, name := range extras {
			add(`"%s.%s" is not a declared property (additionalProperties: false)`, path, name)
		}
	}
	if len(violations) != 0 {
		return nil, errors.New(strings.Join(violations, "; "))
	}
	return Normalize(items, parallel)
}

// Normalize returns a new snapshot so rejected edits cannot mutate prior history.
func Normalize(items []Item, parallel bool) ([]Item, error) {
	next := make([]Item, len(items))
	seen := make(map[string]bool, len(items))
	active := 0
	for i, it := range items {
		it.Content = strings.TrimFunc(it.Content, func(r rune) bool { return r == '\uFEFF' || r != '\u0085' && unicode.IsSpace(r) })
		if it.Content == "" {
			return nil, fmt.Errorf("todos[%d].content must be a non-empty string", i)
		}
		if seen[it.Content] {
			return nil, fmt.Errorf("todos[%d].content duplicates %s", i, wiretext.JSON(it.Content))
		}
		seen[it.Content] = true
		if !it.known() {
			return nil, fmt.Errorf("invalid task status")
		}
		if it.Status == Active {
			active++
		}
		next[i] = it
	}
	if !parallel && active > 1 {
		return nil, fmt.Errorf("at most one task may be in_progress (got %d)", active)
	}
	return next, nil
}

func Summary(items []Item) string {
	var pending, active, completed int
	for _, it := range items {
		switch it.Status {
		case Pending:
			pending++
		case Active:
			active++
		case Completed:
			completed++
		}
	}
	return fmt.Sprintf("Updated todo list: %d pending, %d in progress, %d completed.", pending, active, completed)
}
