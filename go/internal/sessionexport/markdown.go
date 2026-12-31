// Package sessionexport renders a logical V4 snapshot or streams its archive.
package sessionexport

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"dsh-lesson/internal/sessionquery"
)

type Object = sessionquery.Object

func obj(v any) Object     { m, _ := v.(Object); return m }
func list(v any) []any     { s, _ := v.([]any); return s }
func text(v any) string    { s, _ := v.(string); return s }
func space(r rune) bool    { return r == 0xfeff || r != 0x85 && unicode.IsSpace(r) }
func trim(s string) string { return strings.TrimFunc(s, space) }
func lf(s string) string   { return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n") }

type entry struct {
	kind, body, name, args, reason string
	hasCall, hasResult, failed     bool
}
type turn struct {
	rows  []*entry
	calls map[string]*entry
}

func collectTurns(events []Object) []*turn {
	var turns []*turn
	var current *turn
	active := func() *turn {
		if current == nil {
			current = &turn{calls: map[string]*entry{}}
			turns = append(turns, current)
		}
		return current
	}
	for _, e := range events {
		d := obj(e["data"])
		m := obj(d["message"])
		appended := e["surfaceOp"] == "append"
		switch e["type"] {
		case "turn/start", "turn/end":
			current = nil
		case "user/message":
			if !appended || obj(d["source"])["kind"] != "user" {
				continue
			}
			body, _ := visible(d["content"])
			if body != "" {
				t := active()
				t.rows = append(t.rows, &entry{kind: "user", body: body})
			}
		case "assistant/message":
			if !appended {
				continue
			}
			body, called := visible(m["content"])
			if body = trimLines(body); body != "" {
				t := active()
				t.rows = append(t.rows, &entry{kind: "assistant", body: body, hasCall: called})
			}
		case "tool/call":
			t := active()
			call := &entry{kind: "tool", name: text(d["name"]), args: text(d["arguments"])}
			t.calls[text(d["callId"])] = call
			t.rows = append(t.rows, call)
		case "tool/result":
			if !appended {
				continue
			}
			t := active()
			id := text(m["toolCallId"])
			call := t.calls[id]
			if call == nil {
				call = &entry{kind: "tool", name: "unknown"}
				t.calls[id] = call
				t.rows = append(t.rows, call)
			}
			call.hasResult = true
			call.failed = m["isError"] == true
			call.reason = text(obj(d["error"])["reason"])
			call.body, _ = visible(m["content"])
		}
	}
	return turns
}

func visible(content any) (string, bool) {
	parts := []string{}
	var called bool
	for _, raw := range list(content) {
		b := obj(raw)
		switch b["type"] {
		case "text":
			if s := text(b["text"]); s != "" {
				parts = append(parts, s)
			}
		case "image", "file":
			ref := obj(b["attachment"])
			name := strings.Join(strings.FieldsFunc(text(ref["name"]), space), " ")
			name = strings.ReplaceAll(name, "]", `\]`)
			if name == "" {
				name = "attachment"
			}
			if b["type"] == "image" {
				parts = append(parts, fmt.Sprintf("[Image: %s (%v×%v, %v bytes)]", name, ref["width"], ref["height"], ref["bytes"]))
			} else {
				parts = append(parts, fmt.Sprintf("[File: %s (%v bytes)]", name, ref["bytes"]))
			}
		case "tool-call":
			called = true
		}
	}
	return strings.Join(parts, "\n\n"), called
}

func quote(body string) string {
	lines := strings.Split(strings.TrimRight(lf(body), "\n"), "\n")
	for i, line := range lines {
		if line == "" {
			lines[i] = ">"
		} else {
			lines[i] = "> " + line
		}
	}
	return strings.Join(lines, "\n")
}
func trimLines(body string) string {
	lines := strings.Split(lf(body), "\n")
	for len(lines) > 0 && trim(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && trim(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

func fenced(body, lang string, strip bool) string {
	if strip {
		body = strings.TrimRight(body, "\n")
	}
	size, run := 3, 0
	for _, c := range body {
		if c == '`' {
			run++
			size = max(size, run+1)
		} else {
			run = 0
		}
	}
	mark := strings.Repeat("`", size)
	return mark + lang + "\n" + body + "\n" + mark
}

var wrapper = regexp.MustCompile("(?i)<(/?(?:details|summary))([\\s/>\\x{00a0}\\x{feff}\\p{Zs}\\x0b\\x{2028}\\x{2029}])")

func escape(s string) string { return wrapper.ReplaceAllString(s, "&lt;$1$2") }

// Protect details/summary only outside code. A final reply stays ordinary Markdown.
func protect(body string, insideDetails bool) string {
	lines := strings.Split(body, "\n")
	marker := ""
	for i, line := range lines {
		raw := strings.TrimLeft(line, " ")
		if len(line)-len(raw) > 3 || strings.HasPrefix(line, "\t") {
			continue
		}
		if marker != "" {
			tail := strings.TrimRightFunc(raw, space)
			if strings.HasPrefix(tail, marker) && strings.Trim(tail, marker[:1]) == "" {
				marker = ""
			}
			continue
		}
		if strings.HasPrefix(raw, "```") || strings.HasPrefix(raw, "~~~") {
			rest := strings.TrimLeft(raw, raw[:1])
			if raw[0] == '~' || !strings.Contains(rest, "`") {
				marker = raw[:len(raw)-len(rest)]
				continue
			}
		}
		if insideDetails {
			lines[i] = escape(line)
		}
	}
	if marker != "" {
		lines = append(lines, marker)
	}
	return strings.Join(lines, "\n")
}
func (e *entry) render() string {
	if e.kind == "assistant" {
		return "**Assistant**\n\n" + protect(e.body, true)
	}
	args := "(no arguments)"
	if e.args != "" {
		args = fenced(pretty(e.args), "json", true)
	}
	heading := "**Result**"
	if e.failed {
		heading = "**Result (error)**"
	}
	body := "(no result recorded)"
	if e.hasResult {
		body = "(no output)"
		if e.body != "" {
			body = fenced(e.body, "", true)
		}
		if e.reason != "" {
			prefix := "Error: " + escape(e.reason)
			if e.body == "" {
				body = prefix
			} else {
				body = prefix + "\n\n" + body
			}
		}
	}
	return strings.Join([]string{"**Tool: `" + escape(e.name) + "`**", args, heading, body}, "\n\n")
}
func Markdown(events []Object, path string) string {
	var title string
	for _, event := range events {
		if event["type"] == "session/title" {
			title = trim(strings.ReplaceAll(lf(text(obj(event["data"])["title"])), "\n", " "))
		}
	}
	if title == "" {
		title = "Untitled Session"
	}
	sections := []string{"# " + title}
	if path != "" {
		sections = append(sections, "Session file:\n\n"+fenced(path, "text", false))
	}
	for _, turn := range collectTurns(events) {
		var pending []string
		flush := func() {
			if len(pending) == 0 {
				return
			}
			summary := fmt.Sprintf("%d previous messages", len(pending))
			if len(pending) == 1 {
				summary = "1 previous message"
			}
			sections = append(sections, "<details><summary>"+summary+"</summary>\n\n"+strings.Join(pending, "\n\n")+"\n\n</details>")
			pending = nil
		}
		for i, part := range turn.rows {
			switch {
			case part.kind == "user":
				flush()
				sections = append(sections, quote(part.body))
			case i == len(turn.rows)-1 && part.kind == "assistant" && !part.hasCall:
				flush()
				sections = append(sections, protect(part.body, false))
			default:
				pending = append(pending, part.render())
			}
		}
		flush()
	}
	return strings.TrimRightFunc(strings.Join(sections, "\n\n"), space) + "\n"
}
