// Package ptc owns one isolated TypeScript environment per active agent.
// There is no implicit access to files, host modules, or a process environment.
package ptc

import (
	"dsh-lesson/harness"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const RuntimePlugin = "ptc-runtime"
const RegistryPlugin = "tool-registry-ptc"

type Config struct {
	Runtime, Registry, NativeDisabled                        bool
	Mode                                                     string
	ScriptPersistent                                         bool
	TimeoutMS, MaxTimeoutMS, MaxOutputBytes, MaxMessageBytes int
	Pending, PerMinute, Parallel, MemoryMB                   int
}

func Default() Config {
	return Config{Mode: "persistent-in-memory", TimeoutMS: 120000, MaxTimeoutMS: 600000, MaxOutputBytes: 64 << 20, MaxMessageBytes: 128 << 20, Pending: 128, PerMinute: 1024, Parallel: 10, MemoryMB: 64}
}

func (c Config) Retains() bool { return c.Mode == "persistent-in-memory" || c.ScriptPersistent }
func (c Config) Valid() bool {
	return c.NativeDisabled == c.Registry && (!c.Registry || c.Runtime) && (!c.ScriptPersistent || c.Mode == "vm-script") && c.TimeoutMS > 0 && c.MaxTimeoutMS > 0 && c.MaxOutputBytes >= 4
}
func (c *Config) Configure(id string, fields map[string]any) bool {
	dest := map[string]*int{}
	if id == RegistryPlugin {
		c.Registry = true
		dest["maxSubCallsPerMinute"] = &c.PerMinute
		dest["maxParallelSubCalls"] = &c.Parallel
	} else if id == RuntimePlugin {
		c.Runtime = true
		dest = map[string]*int{"timeoutMs": &c.TimeoutMS, "maxTimeoutMs": &c.MaxTimeoutMS, "maxOutputBytes": &c.MaxOutputBytes, "maxMessageBytes": &c.MaxMessageBytes, "maxPendingCalls": &c.Pending, "maxOldGenerationSizeMb": &c.MemoryMB}
	} else {
		return false
	}
	for k, v := range fields {
		if id == RuntimePlugin {
			switch k {
			case "executionMode":
				mode, _ := v.(string)
				if mode != "persistent-in-memory" && mode != "per-call" && mode != "vm-script" {
					return false
				}
				c.Mode = mode
				continue
			case "scriptPersistence":
				flag, ok := v.(bool)
				if !ok {
					return false
				}
				c.ScriptPersistent = flag
				continue
			case "replScoped":
				flag, ok := v.(bool)
				if !ok || !flag {
					return false
				}
				continue
			}
		}
		target := dest[k]
		if target == nil {
			return false
		}
		count, err := strconv.Atoi(fmt.Sprint(v))
		if err != nil || count < 1 || count > 1<<30 {
			return false
		}
		*target = count
	}
	if _, given := fields["replScoped"]; given && c.Mode != "persistent-in-memory" {
		return false
	}
	return true
}

func (c Config) Definition() harness.ToolDefinition {
	def := Specs[0].Definition()
	hint := "Statements copy earlier top-level bindings. Captured objects remain shared. Top-level return is not allowed."
	if c.Mode == "per-call" {
		hint = "This is a fresh async function body. Nothing is retained after this call."
	}
	if c.Mode == "vm-script" {
		hint = "Run a script without a top-level return."
	}
	def.Function.Description += " " + hint
	p := def.Function.Parameters["properties"].(map[string]any)
	p["timeoutMs"].(map[string]any)["description"] = fmt.Sprintf("Positive elapsed-time budget in milliseconds, including nested tool and approval waits. Default %d; capped at %d. Zero does not disable the deadline.", min(c.TimeoutMS, c.MaxTimeoutMS), c.MaxTimeoutMS)
	return def
}

// Declarations are generated from the same registry the scheduler will use.
// A schema can name keys like "file-path", so never interpolate an identifier.
func literal(name string) string { raw, _ := json.Marshal(name); return string(raw) }
func key(name string) string {
	if name == "" {
		return literal(name)
	}
	for i, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '$' || i > 0 && c >= '0' && c <= '9') {
			return literal(name)
		}
	}
	return name
}
func shape(schema map[string]any, depth int) string {
	if depth > 8 {
		return "JsonValue"
	}
	if values, ok := schema["enum"].([]string); ok && len(values) > 0 {
		var choices []string
		for _, v := range values {
			choices = append(choices, literal(v))
		}
		return strings.Join(choices, " | ")
	}
	if values, ok := schema["enum"].([]any); ok && len(values) > 0 {
		var choices []string
		for _, v := range values {
			raw, _ := json.Marshal(v)
			choices = append(choices, string(raw))
		}
		return strings.Join(choices, " | ")
	}
	switch schema["type"] {
	case "string", "boolean", "null":
		return fmt.Sprint(schema["type"])
	case "integer", "number":
		return "number"
	case "array":
		child, _ := schema["items"].(map[string]any)
		return "Array<" + shape(child, depth+1) + ">"
	case "object":
		required := map[string]bool{}
		switch names := schema["required"].(type) {
		case []string:
			for _, n := range names {
				required[n] = true
			}
		case []any:
			for _, n := range names {
				required[fmt.Sprint(n)] = true
			}
		}
		props, _ := schema["properties"].(map[string]any)
		var keys []string
		for name := range props {
			keys = append(keys, name)
		}
		sort.Strings(keys)
		var fields []string
		for _, name := range keys {
			k := key(name)
			if !required[name] {
				k += "?"
			}
			p, _ := props[name].(map[string]any)
			fields = append(fields, k+": "+shape(p, depth+1))
		}
		return "{ " + strings.Join(fields, "; ") + " }"
	}
	return "JsonValue"
}

func SDK(defs []harness.ToolDefinition) string {
	var args, out strings.Builder
	for _, def := range defs {
		tool := def.Function
		name := key(tool.Name)
		cleaned := strings.Join(strings.Fields(strings.ReplaceAll(tool.Description, "*/", "* /")), " ")
		anchor := strings.ReplaceAll(cleaned, "`", "'")
		encoded, _ := json.Marshal(tool.Parameters)
		var wire map[string]any
		_ = json.Unmarshal(encoded, &wire)
		fmt.Fprintf(&args, "  /** %s */\n  %s: %s;\n", anchor, name, shape(wire, 0))
		typ := "JsonValue"
		switch tool.Name {
		case "read":
			typ = "{ path: string; offset: number; lines: { number: number; text: string }[]; totalLines: number }"
		case "read_image":
			typ = "Image"
		case "bash", "pwsh":
			typ = "string"
		}
		fmt.Fprintf(&out, "  %s: %s;\n", name, typ)
	}
	return "## Writing code for run_code\n\nCall await tools.name(args). Only inspected values reach the next model step. A ToolCallError includes toolName.\n\n```ts\n" +
		"type JsonValue = string | number | boolean | null | JsonValue[] | { [k: string]: JsonValue };\n" +
		"interface Image { attachmentId: string; width: number; height: number }\ndeclare function inspect(...values: unknown[]): void;\n" +
		"interface ToolArgsMap {\n" + args.String() + "}\n\ninterface ToolOutputMap {\n" + out.String() + "}\n" +
		"type ToolName = keyof ToolOutputMap;\ndeclare class ToolCallError extends Error { readonly toolName: ToolName }\n" +
		"declare const tools: { [K in ToolName]: (args: ToolArgsMap[K]) => Promise<ToolOutputMap[K]> };\n```"
}
