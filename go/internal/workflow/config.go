// Package workflow runs a fresh JavaScript orchestration in a dedicated heap.
// Actual child agents and durable events are owned by the caller.
package workflow

import (
	"fmt"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"dsh-lesson/harness"
	"dsh-lesson/internal/toolinput"
)

type Config struct {
	Installed, Enabled, Background                       bool
	Name, Provider                                       string
	MaxResultChars, MaxTotal, MaxItems, Parallel, SyncMS int
}

func Default() Config {
	return Config{Name: "workflow", Provider: "spawn", Background: true, MaxResultChars: 50000, MaxTotal: 1000, MaxItems: 4096, SyncMS: 5000}
}
func (c Config) Slots() int {
	if c.Parallel == 0 {
		return min(16, max(1, runtime.GOMAXPROCS(0)-2))
	}
	return c.Parallel
}

var toolName = regexp.MustCompile("^[a-zA-Z0-9_-]{1,64}$")

func (c *Config) Configure(id string, fields map[string]any) bool {
	opts := map[string]*int{}
	switch id {
	case "workflow-ptc":
		c.Installed = true
		opts = map[string]*int{"maxTotalAgents": &c.MaxTotal, "maxItemsPerCall": &c.MaxItems, "maxConcurrentAgents": &c.Parallel, "syncTimeoutMs": &c.SyncMS}
	case "tool-workflow":
		c.Enabled = true
		opts["maxResultChars"] = &c.MaxResultChars
	default:
		return false
	}
	for k, v := range fields {
		if id == "workflow-ptc" && k == "provider" {
			v, ok := v.(string)
			if !ok {
				return false
			}
			c.Provider = v
			continue
		}
		if id == "tool-workflow" {
			switch k {
			case "enableRunInBackground":
				flag, ok := v.(bool)
				if !ok {
					return false
				}
				c.Background = flag
				continue
			case "toolName":
				name, ok := v.(string)
				if !ok || !toolName.MatchString(name) {
					return false
				}
				c.Name = name
				continue
			}
		}
		ptr := opts[k]
		n, err := strconv.Atoi(fmt.Sprint(v))
		if err != nil || ptr == nil || n < 0 || n == 0 && k != "maxConcurrentAgents" || n > 2147483647 {
			return false
		}
		*ptr = n
	}
	return true
}

type Input struct {
	Name, Script string
	Args         map[string]any
	Background   bool
}

func Failure(code, message string) harness.ToolOutput {
	return harness.ToolOutput{Code: harness.Code(code), ErrorName: "WorkflowError", OmitErrorReason: true, Text: "Error: " + message}
}

func metadata(m map[string]any) (string, string) {
	var errs []string
	name, _ := m["name"].(string)
	check := func(node map[string]any, prefix string, names, required []string) {
		for k := range node {
			if !slices.Contains(names, k) {
				msg := prefix + k + " is not a recognized field"
				if prefix == "meta." {
					msg += " (name/description/whenToUse/phases)"
				}
				errs = append(errs, msg)
			}
		}
		for _, key := range required {
			v, _ := node[key].(string)
			if v == "" {
				errs = append(errs, prefix+key+" must be a non-empty string")
			}
		}
	}
	check(m, "meta.", []string{"name", "description", "whenToUse", "phases"}, []string{"name", "description"})
	if phases, ok := m["phases"].([]any); ok {
		for i, value := range phases {
			node, _ := value.(map[string]any)
			check(node, fmt.Sprintf("meta.phases[%d].", i), []string{"title", "detail", "provider", "model"}, []string{"title"})
		}
	}
	return name, strings.Join(errs, "; ")
}
func inputIssues(values map[string]any) string {
	var issues []string
	field := func(m map[string]any, k, pre, kind string, required bool) {
		v, given := m[k]
		name := pre + k
		if !given {
			if required {
				issues = append(issues, fmt.Sprintf("missing required property %q", name))
			}
			return
		}
		valid := false
		switch kind {
		case "a string":
			_, valid = v.(string)
		case "a boolean":
			_, valid = v.(bool)
		case "an array":
			_, valid = v.([]any)
		case "an object":
			_, valid = v.(map[string]any)
		}
		if !valid {
			issues = append(issues, fmt.Sprintf("%q must be %s", name, kind))
		}
	}
	field(values, "script", "", "a string", true)
	field(values, "meta", "", "an object", true)
	if m, ok := values["meta"].(map[string]any); ok {
		for _, k := range []string{"name", "description", "whenToUse"} {
			field(m, k, "meta.", "a string", k != "whenToUse")
		}
		field(m, "phases", "meta.", "an array", false)
		if phases, ok := m["phases"].([]any); ok {
			for i, v := range phases {
				key := fmt.Sprintf("meta.phases[%d]", i)
				phase, ok := v.(map[string]any)
				if !ok {
					issues = append(issues, fmt.Sprintf("%q must be an object", key))
					continue
				}
				for _, k := range []string{"title", "detail", "provider", "model"} {
					field(phase, k, key+".", "a string", k == "title")
				}
			}
		}
	}
	field(values, "args", "", "an object", false)
	field(values, "run_in_background", "", "a boolean", false)
	return strings.Join(issues, "; ")
}
func (c Config) Decode(values map[string]any) (Input, harness.ToolOutput) {
	if err := inputIssues(values); err != "" {
		return Input{}, toolinput.Invalid(err)
	}
	if values["run_in_background"] == true && !c.Background {
		return Input{}, toolinput.Invalid("run_in_background is disabled for this tool")
	}
	m := values["meta"].(map[string]any)
	name, err := metadata(m)
	if err != "" {
		return Input{}, Failure("META_INVALID", "invalid meta: "+err)
	}
	args, _ := values["args"].(map[string]any)
	return Input{name, values["script"].(string), args, values["run_in_background"] == true}, harness.ToolOutput{}
}

func clip(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	units := utf16.Encode([]rune(text))
	if len(units) <= limit {
		return text
	}
	return string(utf16.Decode(units[:limit])) + fmt.Sprintf("\n… [truncated: %d more characters]", len(units)-limit)
}
func Count(n int) string {
	if n == 1 {
		return "1 agent"
	}
	return fmt.Sprintf("%d agents", n)
}
func Render(name string, n int, rendered string, maxChars int) string {
	return "workflow \"" + name + "\" completed (" + Count(n) + ").\nReturn value:\n" + clip(rendered, maxChars)
}
func ValidSection(name string) bool {
	return strings.HasPrefix(name, "tool:") && toolName.MatchString(strings.TrimPrefix(name, "tool:"))
}
