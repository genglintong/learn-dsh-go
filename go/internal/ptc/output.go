package ptc

import (
	"dsh-lesson/harness"
	"fmt"
	"strings"
)

// A chunk can name only an image already returned through this owner's tools.
type chunk struct {
	Text  string `json:"text,omitempty"`
	Image string `json:"image,omitempty"`
}
type ledger struct {
	left      int
	entries   int
	blocks    []harness.UserBlock
	text      strings.Builder
	truncated bool
}

func (l *ledger) flush() {
	if l.text.Len() == 0 {
		return
	}
	s := l.text.String()
	l.blocks = append(l.blocks, harness.UserBlock{Type: "text", Text: &s})
	l.text.Reset()
}
func (l *ledger) add(part chunk, images map[string]*harness.ImageRef) {
	if l.truncated {
		return
	}
	if l.entries > 0 {
		l.left--
	}
	l.entries++
	if part.Image != "" {
		image := images[part.Image]
		if image == nil {
			l.truncated = true
			return
		}
		block := harness.UserBlock{Type: "image", Attachment: image}
		l.left -= size(block)
		if l.left < 0 {
			l.truncated = true
			return
		}
		l.flush()
		l.blocks = append(l.blocks, block)
		return
	}
	// JSON string escaping counts against the budget, including both quotes.
	l.left -= 2
	for _, r := range part.Text {
		cost := 1
		switch r {
		case '"', '\\', '\n', '\r', '\t', '\f', '\b':
			cost = 2
		default:
			switch {
			case r < 32:
				cost = 6
			case r >= 0x10000:
				cost = 4
			case r >= 0x800:
				cost = 3
			case r >= 128:
				cost = 2
			}
		}
		if l.left < cost {
			l.truncated = true
			return
		}
		l.left -= cost
		l.text.WriteRune(r)
	}
}
func fail(kind, message string) harness.ToolOutput {
	return harness.ToolOutput{Code: "CODE_RUN_FAILED", ErrorName: "CodeRunFailedError", Text: fmt.Sprintf("Error: code run failed (%s): %s", kind, message)}
}

const limited = "Program completed. Output was truncated; read current state for missing information without repeating completed actions."

func (l *ledger) result(kind, message string) harness.ToolOutput {
	if kind != "" {
		if l.text.Len() > 0 {
			message += "\nCaptured output:\n" + l.text.String()
		}
		if l.truncated {
			message += "\nOutput was truncated."
		}
		return fail(kind, message)
	}
	l.flush()
	if l.truncated {
		hint := limited
		l.blocks = append(l.blocks, harness.UserBlock{Type: "text", Text: &hint})
	}
	if len(l.blocks) == 0 {
		return harness.ToolOutput{Text: "(run_code completed with no output)"}
	}
	var summary strings.Builder
	for _, b := range l.blocks {
		if b.Text != nil {
			summary.WriteString(*b.Text)
		}
	}
	return harness.ToolOutput{Text: summary.String(), Blocks: l.blocks}
}
