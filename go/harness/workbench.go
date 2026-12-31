package harness

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// Workbench is a single exercise's in-memory filesystem. Names are never
// resolved against the host. Give each independent run its own instance.
type Workbench struct {
	mu    sync.Mutex
	files map[string]string
}

const maxFileBytes = 64 << 10

var workName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,79}$`)

func NewWorkbench() *Workbench {
	return &Workbench{files: map[string]string{"price.go": "package price\n\nfunc Total(q int) int { return q + 7 }\n"}}
}

func (w *Workbench) Source(name string) (string, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	text, ok := w.files[name]
	return text, ok
}

func (w *Workbench) Tools() []Tool {
	str := map[string]any{"type": "string"}
	number := map[string]any{"type": "integer", "minimum": 1}
	makeTool := func(name, description string, fields map[string]any, required ...string) Tool {
		fields["file_path"] = map[string]any{"type": "string", "pattern": workName.String()}
		def := definition(name, description, fields, append([]string{"file_path"}, required...)...)
		return Tool{Definition: def, RunContent: func(_ context.Context, args map[string]any) ToolOutput {
			path, ok := args["file_path"].(string)
			if !ok || !workName.MatchString(path) {
				return workError("invalid_arguments")
			}
			for key := range args {
				if _, ok := fields[key]; !ok {
					return workError("invalid_arguments")
				}
			}
			w.mu.Lock()
			defer w.mu.Unlock()
			switch name {
			case "read":
				return w.read(path, args)
			case "write":
				return w.write(path, args)
			default:
				return w.edit(path, args)
			}
		}}
	}
	return []Tool{
		makeTool("read", "Read numbered lines from an in-memory file", map[string]any{"offset": number, "limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 2000}}),
		makeTool("write", "Create or replace an in-memory file", map[string]any{"content": str}, "content"),
		makeTool("edit", "Replace a unique literal in an in-memory file", map[string]any{"old_string": str, "new_string": str, "replace_all": map[string]any{"type": "boolean"}}, "old_string", "new_string"),
	}
}

func workError(code Code) ToolOutput { return ToolOutput{Text: string(code), Code: code} }
func fileView(name, body string) ToolOutput {
	return ToolOutput{Text: "<path>" + name + "</path>\n<type>file</type>\n<content>\n" + body + "\n</content>"}
}

func (w *Workbench) read(path string, args map[string]any) ToolOutput {
	positive := func(field string, fallback, max int) int {
		v, exists := args[field]
		if !exists {
			return fallback
		}
		n, ok := v.(float64)
		if !ok || n < 1 || n > float64(max) || float64(int(n)) != n {
			return 0
		}
		return int(n)
	}
	offset, limit := positive("offset", 1, maxFileBytes+1), positive("limit", 2000, 2000)
	if offset == 0 || limit == 0 {
		return workError("invalid_arguments")
	}
	text, exists := w.files[path]
	if !exists {
		return workError("file_not_found")
	}
	var lines []string
	if text != "" {
		lines = strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	}
	if offset > max(1, len(lines)) {
		return workError("offset_out_of_range")
	}
	end := min(len(lines), offset-1+limit)
	var out strings.Builder
	for i := offset - 1; i < end; i++ {
		fmt.Fprintf(&out, "%d: %s\n", i+1, strings.TrimSuffix(lines[i], "\r"))
	}
	if out.Len() > 0 {
		out.WriteByte('\n')
	}
	if end < len(lines) {
		fmt.Fprintf(&out, "(Showing lines %d-%d of %d. Use offset=%d to continue.)", offset, end, len(lines), end+1)
	} else {
		fmt.Fprintf(&out, "(End of file - total %d lines)", len(lines))
	}
	return fileView(path, out.String())
}

func (w *Workbench) write(path string, args map[string]any) ToolOutput {
	content, ok := args["content"].(string)
	if !ok {
		return workError("invalid_arguments")
	}
	if len(content) > maxFileBytes {
		return workError("file_too_large")
	}
	verb := "Created"
	if _, found := w.files[path]; found {
		verb = "Updated"
	} else if len(w.files) >= 32 {
		return workError("file_limit")
	}
	w.files[path] = strings.ReplaceAll(content, "\r\n", "\n")
	return fileView(path, verb+" file")
}

func (w *Workbench) edit(path string, args map[string]any) ToolOutput {
	old, _ := args["old_string"].(string)
	next, ok := args["new_string"].(string)
	all, valid := args["replace_all"].(bool)
	_, present := args["replace_all"]
	if old == "" || !ok || old == next || present && !valid {
		return workError("invalid_arguments")
	}
	text, found := w.files[path]
	if !found {
		return workError("file_not_found")
	}
	old = strings.ReplaceAll(old, "\r\n", "\n")
	next = strings.ReplaceAll(next, "\r\n", "\n")
	count := strings.Count(text, old)
	if count == 0 {
		return workError("no_match")
	}
	if count > 1 && !all {
		return workError("ambiguous_match")
	}
	if len(next) > len(old) && len(next)-len(old) > (maxFileBytes-len(text))/count {
		return workError("file_too_large")
	}
	w.files[path] = strings.ReplaceAll(text, old, next)
	if all {
		return ToolOutput{Text: "The file " + path + " has been updated. All occurrences were successfully replaced."}
	}
	return ToolOutput{Text: "The file " + path + " has been updated successfully."}
}

// repairStep is a deterministic model fixture. Only the observed tool response
// can advance the plan. Re-reading the source does not prove that tests pass.
func repairStep(messages []Message, tools []ToolDefinition) (Message, bool) {
	i := len(messages) - 1
	for i >= 0 && messages[i].Role != "user" {
		i--
	}
	if i < 0 || messages[i].Content != "fix total" || !slices.ContainsFunc(tools, func(t ToolDefinition) bool { return t.Function.Name == "edit" }) {
		return Message{}, false
	}
	last := messages[len(messages)-1]
	read := func(id string) Message { return assistantCalls(toolCall(id, "read", `{"file_path":"price.go"}`)) }
	if last.Role == "user" {
		return read("inspect"), true
	}
	if last.Role == "tool" && !last.IsError {
		switch last.ToolCallID {
		case "inspect":
			if strings.Contains(last.Content, "return q + 7") {
				return assistantCalls(toolCall("patch", "edit", `{"file_path":"price.go","old_string":"return q + 7","new_string":"return q * 7"}`)), true
			}
		case "patch":
			return read("verify"), true
		case "verify":
			if strings.Contains(last.Content, "return q * 7") {
				return Message{Role: "assistant", Content: "verified: return q * 7"}, true
			}
		}
	}
	return Message{Role: "assistant", Content: "repair incomplete"}, true
}
