package workflow

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/toolinput"
)

// Schema validation belongs to the host. A workflow can request a type,
// but it cannot declare an invalid reply successful.
type Schema = map[string]any

func fits(kind string, v any) bool {
	switch kind {
	case "null":
		return v == nil
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "string":
		_, ok := v.(string)
		return ok
	case "number", "integer":
		n, ok := v.(float64)
		return ok && !math.IsInf(n, 0) && !math.IsNaN(n) && (kind == "number" || math.Trunc(n) == n)
	case "boolean":
		_, ok := v.(bool)
		return ok
	}
	return false
}

func Supported(schema any) bool {
	s, ok := schema.(Schema)
	return ok && s["type"] == "object" && supported(s, 0)
}

func supported(value any, depth int) bool {
	s, ok := value.(Schema)
	if !ok || depth > 128 {
		return false
	}
	_, typed := s["type"]
	kind, _ := s["type"].(string)
	_, union := s["oneOf"]
	if union {
		if _, has := s["type"]; has {
			return false
		}
	} else if typed && !slices.Contains([]string{"object", "array", "string", "number", "integer", "boolean", "null"}, kind) {
		return false
	}
	for k, v := range s {
		switch k {
		case "type", "default", "examples":
		case "title", "description":
			if _, ok := v.(string); !ok {
				return false
			}
		case "oneOf":
			list, ok := v.([]any)
			if !ok || len(list) < 2 {
				return false
			}
			for _, child := range list {
				if !supported(child, depth+1) {
					return false
				}
			}
		case "properties":
			props, ok := v.(Schema)
			if !ok || kind != "object" {
				return false
			}
			for _, child := range props {
				if !supported(child, depth+1) {
					return false
				}
			}
		case "required":
			list, ok := v.([]any)
			if !ok || kind != "object" {
				return false
			}
			props, _ := s["properties"].(Schema)
			for _, item := range list {
				name, ok := item.(string)
				if !ok || props[name] == nil {
					return false
				}
			}
		case "additionalProperties":
			if _, ok := v.(bool); !ok || kind != "object" {
				return false
			}
		case "items":
			if kind != "array" || !supported(v, depth+1) {
				return false
			}
		case "enum", "const":
			if kind == "array" || kind == "object" || union || !typed {
				return false
			}
			if k == "enum" {
				list, ok := v.([]any)
				if !ok || len(list) == 0 {
					return false
				}
				for _, item := range list {
					if !fits(kind, item) {
						return false
					}
				}
				if exact, ok := s["const"]; ok && (!fits(kind, exact) || !slices.Contains(list, exact)) {
					return false
				}
			} else if !fits(kind, v) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// Check is used with a prevalidated schema. oneOf needs exactly one match.
func Check(s Schema, v any, path string) string {
	if branches, ok := s["oneOf"].([]any); ok {
		count := 0
		for _, branch := range branches {
			if Check(branch.(Schema), v, path) == "" {
				count++
			}
		}
		if count != 1 {
			return fmt.Sprintf("%q must match exactly one oneOf branch (matched %d)", path, count)
		}
		return ""
	}
	if _, typed := s["type"]; !typed {
		return ""
	} // An annotation-only child accepts all JSON values.
	kind, _ := s["type"].(string)
	if !fits(kind, v) {
		article := "a"
		if kind == "object" || kind == "integer" || kind == "array" {
			article = "an"
		}
		if kind == "null" {
			return fmt.Sprintf("%q must be null", path)
		}
		return fmt.Sprintf("%q must be %s %s", path, article, kind)
	}
	if allowed, ok := s["enum"].([]any); ok && !slices.Contains(allowed, v) {
		return fmt.Sprintf("%q is not an allowed value", path)
	}
	if expected, ok := s["const"]; ok && v != expected {
		return fmt.Sprintf("%q has the wrong fixed value", path)
	}
	switch kind {
	case "object":
		props, _ := s["properties"].(Schema)
		obj := v.(Schema)
		prefix := path
		if path != "" {
			prefix += "."
		}
		required, _ := s["required"].([]any)
		var issues []string
		for _, field := range required {
			name := field.(string)
			if _, ok := obj[name]; !ok {
				issues = append(issues, fmt.Sprintf("missing required property %q", prefix+name))
			}
		}
		for name, item := range obj {
			if child, ok := props[name].(Schema); ok {
				if msg := Check(child, item, prefix+name); msg != "" {
					issues = append(issues, msg)
				}
			} else if s["additionalProperties"] == false {
				issues = append(issues, fmt.Sprintf("%q is not a declared property (additionalProperties: false)", prefix+name))
			}
		}
		return strings.Join(issues, "; ")
	case "array":
		if child, ok := s["items"].(Schema); ok {
			for i, item := range v.([]any) {
				if m := Check(child, item, fmt.Sprintf("%s[%d]", path, i)); m != "" {
					return m
				}
			}
		}
	}
	return ""
}

func Capture(schema Schema) harness.Tool {
	return harness.Tool{Definition: harness.ToolDefinition{Type: "function", Function: harness.ToolSchema{Name: "structured_output", Description: StructuredText, Parameters: schema}}, RunContent: func(_ context.Context, in map[string]any) harness.ToolOutput {
		if why := Check(schema, in, ""); why != "" {
			return toolinput.Invalid(why)
		}
		return harness.ToolOutput{Text: "Structured output recorded.", ConcludeTurn: true, Structured: in, ProgramValue: Schema{"recorded": true}}
	}}
}
