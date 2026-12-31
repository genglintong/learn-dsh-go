package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
)

type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

type ToolFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type Tool struct {
	// TimeoutMS is a dispatch budget, never part of the model schema.
	TimeoutMS  int
	Definition ToolDefinition
	// Current checks the exact entry offered by a mutable source. It is a
	// read-only predicate, not a lookup of a replacement by public name.
	// A nil predicate is appropriate for static tools.
	Current         func() bool
	Run             func(map[string]any) (string, bool)
	RunContext      func(context.Context, map[string]any) (string, bool)
	RunContent      func(context.Context, map[string]any) ToolOutput
	RunCallContent  func(ctx context.Context, args map[string]any, callID string) ToolOutput
	ConcurrencySafe func(any) bool
}

type ToolDefinition struct {
	Type         string     `json:"type"`
	Function     ToolSchema `json:"function"`
	DeferLoading bool       `json:"-"`
}

type ToolSchema struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type Registry struct {
	nativeErrors bool
	timed        bool
	tools        []Tool
	bindings     *Registry
	statusOnly   bool
}

func NewRegistry(profile string, extensions ...Tool) (Registry, error) {
	return newRegistry(profile, append(catalogTools(), extensions...))
}

func NewSDKRegistry(profile string, extensions ...Tool) (Registry, error) {
	if profile == "" {
		registry, err := newRegistry(profile, extensions)
		registry.nativeErrors = true
		return registry, err
	}
	return NewRegistry(profile, extensions...)
}

func newRegistry(profile string, tools []Tool) (Registry, error) {
	r := Registry{tools: tools}
	switch profile {
	case "", "default":

	case "status-only":
		r.statusOnly = true
	default:
		return Registry{}, Code("invalid_config")
	}
	seen := make(map[string]bool, len(r.tools))
	for _, tool := range r.tools {
		name := tool.Definition.Function.Name
		if seen[name] {
			return Registry{}, Code("duplicate_tool")
		}
		seen[name] = true
	}
	return r, nil
}

func (r Registry) allowed(name string) bool {
	return !r.statusOnly || name == "catalog_status"
}

func (r Registry) WithTool(tool Tool) Registry {
	if r.find(tool.Definition.Function.Name) == nil {
		r.tools = append(append([]Tool(nil), r.tools...), tool)
	}
	return r
}

// WithProgramBindings remembers which names are only available inside a
// program. They must not become direct tools or trigger a direct approval.
func (r Registry) WithProgramBindings(bound Registry) Registry {
	r.bindings = &bound
	return r
}

// Restrict builds a narrower dispatch table as well as a narrower catalog.
// A missing name cannot be invoked directly by a provider.
func (r Registry) Restrict(names []string) Registry {
	tools := make([]Tool, 0, len(r.tools))
	for _, tool := range r.tools {
		if slices.Contains(names, tool.Definition.Function.Name) {
			tools = append(tools, tool)
		}
	}
	r.tools = tools
	return r
}

func (r Registry) InNameOrder() Registry {
	r.tools = slices.Clone(r.tools)
	slices.SortFunc(r.tools, func(a, b Tool) int {
		return strings.Compare(a.Definition.Function.Name, b.Definition.Function.Name)
	})
	return r
}

func (r Registry) Definitions() []ToolDefinition {
	var list []ToolDefinition
	for _, tool := range r.tools {
		if r.allowed(tool.Definition.Function.Name) {
			list = append(list, tool.Definition)
		}
	}
	return list
}

func definition(name, description string, properties map[string]any, required ...string) ToolDefinition {
	if properties == nil {
		properties = map[string]any{}
	}
	parameters := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		parameters["required"] = required
	}
	return ToolDefinition{Type: "function", Function: ToolSchema{name, description, parameters}}
}

func catalogTools() []Tool {
	return []Tool{
		{Definition: definition("catalog_status", "Read the catalog status", nil), ConcurrencySafe: readOnlyTool, Run: func(args map[string]any) (string, bool) {
			return "catalog:ok", len(args) == 0
		}},
		numberTool("catalog_total", "Calculate the total for quantity", "quantity",
			func(q int) string { return fmt.Sprintf("total:%d", q*7) }),
	}
}

func numberTool(name, description, field string, apply func(int) string) Tool {
	return Tool{Definition: definition(name, description, map[string]any{
		field: map[string]any{"type": "integer", "minimum": 1, "maximum": 100},
	}, field), ConcurrencySafe: readOnlyTool, Run: func(args map[string]any) (string, bool) {
		n, ok := args[field].(float64)
		if !ok || len(args) != 1 || n < 1 || n > 100 || math.Trunc(n) != n {
			return "", false
		}
		return apply(int(n)), true
	}}
}

func readOnlyTool(any) bool { return true }

func (r Registry) find(name string) *Tool {
	for i := range r.tools {
		if r.tools[i].Definition.Function.Name == name {
			return &r.tools[i]
		}
	}
	return nil
}

func (t *Tool) current() bool {
	return t != nil && (t.Current == nil || t.Current())
}

func (r Registry) parallel(call ToolCall) (safe bool) {
	tool := r.find(call.Function.Name)
	if tool == nil || tool.ConcurrencySafe == nil || !r.allowed(call.Function.Name) {
		return false
	}
	var args any = map[string]any{}
	if call.Function.Arguments != "" && json.Unmarshal([]byte(call.Function.Arguments), &args) != nil {
		args = call.Function.Arguments
	}
	defer func() {
		if recover() != nil {
			safe = false
		}
	}()
	return tool.current() && tool.ConcurrencySafe(args)
}

type toolOutcome struct {
	text   string
	code   Code
	detail *ToolOutput
	err    error
}

// SDKToolGate can settle a registered, decoded call before its body starts.
type SDKToolGate func(context.Context, ToolCall, map[string]any) (*ToolOutput, error)

// SDKToolReviewer sees projected text. Its replacement never inherits metadata
// from a tool that may already have changed the world.
type SDKToolReviewer func(context.Context, ToolCall, string) (SDKToolReview, error)

type SDKToolReview struct {
	Replacement *ToolOutput
	Context     []string // One user message with one text block per hint.
}

// ToolPage describes an optional recovery file. A projection may be
// replaced by PostToolUse, so a producer cannot write the file eagerly.
type ToolPage struct {
	Name        string
	Full        func() string
	WithLocator func(path, hint string) string
}

// ToolOutput carries typed content and optional result metadata for SDK tools.
type ToolOutput struct {
	Page            *ToolPage      `json:"-"`
	Meta            map[string]any // Optional SDK presentation only. Never add it to model messages.
	Activation      *Activation
	Text            string
	Blocks          []UserBlock
	Path            string
	Code            Code
	ErrorName       string
	OmitErrorReason bool
	IsError         bool // A tool can fail without a structured error code.
	ConcludeTurn    bool
	// These transient values belong to the caller, never the wire or replay metadata.
	ProgramValue map[string]any `json:"-"`
	Structured   map[string]any `json:"-"`
}

func failedTool(code Code) toolOutcome { return toolOutcome{text: string(code), code: code} }

func (r Registry) unknown(name string, callable ...string) toolOutcome {
	if r.nativeErrors {
		out := &ToolOutput{Code: "UNKNOWN_TOOL", ErrorName: "ToolNotFoundError", OmitErrorReason: true, Text: `Error: unknown tool "` + name + `"`}
		if len(callable) != 0 {
			out.Text += "; tools you can call directly: " + strings.Join(callable, ", ")
		}
		return toolOutcome{text: out.Text, code: out.Code, detail: out}
	}
	return failedTool("unknown_tool")
}

// Only a registered program binding is refused before policy. An arbitrary
// missing name does not reveal the contents of either registry.
func (r Registry) rejectBinding(name string) (toolOutcome, bool) {
	if r.bindings == nil || !r.bindings.find(name).current() {
		return toolOutcome{}, false
	}
	var direct []string
	for i := range r.tools {
		entry := &r.tools[i]
		if entry.current() && r.allowed(entry.Definition.Function.Name) {
			direct = append(direct, entry.Definition.Function.Name)
		}
	}
	return r.unknown(name, direct...), true
}

func (r Registry) prepare(call ToolCall, before SDKToolGate) (func(context.Context) toolOutcome, toolOutcome) {
	name := call.Function.Name
	tool := r.find(name)
	if !tool.current() {
		if refusal, blocked := r.rejectBinding(name); blocked {
			return nil, refusal
		}
		if !r.nativeErrors || before == nil {
			return nil, r.unknown(name)
		}
		// The SDK lets ordinary unknown names reach policy. A policy can
		// refuse them, but can never supply a definition absent at capture.
		tool = nil
	}
	if !r.allowed(call.Function.Name) {
		return nil, failedTool("tool_denied")
	}
	var args map[string]any
	if json.Unmarshal([]byte(call.Function.Arguments), &args) != nil || args == nil {
		return nil, failedTool("invalid_arguments")
	}
	return func(ctx context.Context) toolOutcome {
		if before != nil {
			out, err := before(ctx, call, args)
			if err != nil {
				return toolOutcome{err: err}
			}
			if out != nil {
				return toolOutcome{text: out.Text, code: out.Code, detail: out}
			}
			if ctx.Err() != nil {
				return abortedBeforeDispatch
			}
		}
		if tool == nil {
			return r.unknown(name)
		}
		run := func(ctx context.Context) toolOutcome {
			// Approval may have yielded to another task. The old offer may
			// no longer be registered even though its name still exists.
			if !tool.current() {
				return r.unknown(name)
			}
			if tool.RunCallContent != nil || tool.RunContent != nil {
				var out ToolOutput
				if tool.RunCallContent != nil {
					out = tool.RunCallContent(ctx, args, call.ID)
				} else {
					out = tool.RunContent(ctx, args)
				}
				return toolOutcome{text: out.Text, code: out.Code, detail: &out}
			}
			var text string
			var valid bool
			if tool.RunContext != nil {
				text, valid = tool.RunContext(ctx, args)
			} else if tool.Run != nil {
				text, valid = tool.Run(args)
			}
			if !valid {
				return failedTool("invalid_arguments")
			}
			return toolOutcome{text: text}
		}
		if r.timed {
			return runWithDeadline(ctx, tool.TimeoutMS, run)
		}
		return run(ctx)
	}, toolOutcome{}
}

func (r Registry) Dispatch(call ToolCall) (string, Code) {
	run, result := r.prepare(call, nil)
	if run != nil {
		result = run(context.Background())
	}
	return result.text, result.code
}
