package main

import (
	"context"
	"dsh-lesson/harness"
	"dsh-lesson/internal/ptc"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Only a real sub-dispatch has a program parent. A model-supplied id is opaque.
type programParent struct{}

func (s *sdkSession) programsEnabled() bool {
	return s.hasPresetTool("run_code") && s.runtime.program.Registry && os.Getenv("DSH_PROFILE") != "status-only"
}

func (s *sdkSession) toolRegistry(users ...sdkUserMessage) harness.Registry {
	return s.publicRegistry(s.boundRegistry(users...))
}

func (s *sdkSession) publicRegistry(bound harness.Registry) harness.Registry {
	bound = s.limitTools(bound)
	if !s.programsEnabled() {
		return bound
	}
	// Freeze a single view for this step. No dynamic lookup in a later step's
	// wider registry, and no recursive binding for run_code itself.
	tool := s.program.Tool(s.runtime.program, bound.Definitions(), func(ctx context.Context, scope *ptc.Scope, batch []ptc.Call) ([]ptc.Reply, error) {
		return s.runBindings(ctx, bound, scope, batch)
	})
	registry, _ := harness.NewSDKRegistry("", tool)
	return registry.WithProgramBindings(bound)
}

func (s *sdkSession) runBindings(ctx context.Context, registry harness.Registry, scope *ptc.Scope, batch []ptc.Call) ([]ptc.Reply, error) {
	rootID := scope.RootID
	ctx = context.WithValue(ctx, programParent{}, rootID)
	calls, byID, err := programCalls(rootID, batch)
	if err != nil {
		return nil, err
	}
	data := func(call harness.ToolCall) map[string]any {
		return map[string]any{"rootCallId": rootID, "parentCallId": rootID, "subCallId": call.ID, "name": call.Function.Name, "arguments": byID[call.ID].Args}
	}
	s.mu.Lock()
	turn := s.turn
	s.mu.Unlock()
	start := func(call harness.ToolCall) error { return s.event("tool/ptc-dispatch-start", data(call)) }
	var replies []ptc.Reply
	commit := func(call harness.ToolCall, result harness.ToolOutput) error {
		if ctx.Err() == nil && s.runtime.approval.bashLocal && len(s.runtime.approval.hooks[postToolUse]) != 0 {
			review, err := s.afterTool(ctx, turn, call, result.Text)
			if err != nil {
				return err
			}
			if review.Replacement != nil {
				result = *review.Replacement
			}
			if len(review.Context) != 0 {
				if err := s.enqueueHookContext(review.Context); err != nil {
					return err
				}
			}
		}
		row := data(call)
		reply := programReply(row, byID[call.ID].ID, call.Function.Name, result)
		if err := s.event("tool/ptc-dispatch", row); err != nil {
			return err
		}
		if reply.Error == "" && result.ConcludeTurn && result.Structured != nil && scope.Pending == nil {
			scope.Pending = result.Structured
		}
		replies = append(replies, reply)
		return nil
	}
	var gate harness.SDKToolGate
	if s.runtime.approval.bashLocal && len(s.runtime.approval.hooks[preToolUse]) != 0 {
		gate = func(ctx context.Context, call harness.ToolCall, args map[string]any) (*harness.ToolOutput, error) {
			return s.beforeTool(ctx, turn, call, args)
		}
	}
	err = registry.RunSubcalls(ctx, calls, s.runtime.program.Parallel, start, commit, s.structuredGate(gate, func() bool { return scope.Pending != nil }))
	return replies, err
}

// Detach the durable argument snapshot from both the producer and the tool.
func programCalls(rootID string, batch []ptc.Call) ([]harness.ToolCall, map[string]ptc.Call, error) {
	calls := make([]harness.ToolCall, len(batch))
	byID := make(map[string]ptc.Call, len(batch))
	for i, b := range batch {
		raw, err := json.Marshal(b.Args)
		if err != nil {
			return nil, nil, err
		}
		id := fmt.Sprintf("%s:ptc:%d", rootID, b.ID)
		calls[i] = harness.ToolCall{ID: id, Type: "function", Function: harness.ToolFunction{Name: b.Name, Arguments: string(raw)}}
		if b.ID <= 0 || b.Name == "" || byID[id].ID != 0 {
			return nil, nil, fmt.Errorf("invalid nested call")
		}
		var copy any
		if err := json.Unmarshal(raw, &copy); err != nil {
			return nil, nil, err
		}
		b.Args = copy
		byID[id] = b
	}

	return calls, byID, nil
}

// Metadata used to inspect a result can differ from the program value.
func programReply(row map[string]any, id int, tool string, result harness.ToolOutput) ptc.Reply {
	failed := result.Code != "" || result.IsError
	row["isError"] = failed
	content := result.Blocks
	if len(content) == 0 {
		content = []harness.UserBlock{{Type: "text", Text: &result.Text}}
	}
	row["content"] = content
	if result.Meta != nil {
		row["meta"] = result.Meta
	} else if result.Path != "" {
		row["meta"] = map[string]any{"path": result.Path}
	}
	reply := ptc.Reply{ID: id}
	switch {
	case failed:
		name := result.ErrorName
		if name == "" {
			name = "ToolExecutionError"
		}
		if result.Code != "" {
			row["error"] = map[string]any{"name": name, "code": result.Code}
		}
		reply.Error = strings.TrimPrefix(result.Text, "Error: ")
		if reply.Error == "" {
			reply.Error = "tool execution failed"
		}
	case tool == "read_image":
		for _, block := range content {
			if block.Type == "image" && block.Attachment != nil {
				ref := block.Attachment
				reply.Attachment = ref
				reply.Image = ref.ID
				reply.Value = map[string]any{"attachmentId": ref.ID, "height": ref.Height, "width": ref.Width}
				break
			}
		}
		if reply.Image == "" {
			reply.Error = "Image-producing tools must return exactly one image"
		}
	case result.ProgramValue != nil:
		reply.Value, reply.Display = result.ProgramValue, result.Text
	case result.Meta != nil && tool != "bash" && tool != "pwsh":
		value := result.Meta
		if tool == "read" {
			value = map[string]any{"path": result.Meta["path"], "offset": result.Meta["offset"], "lines": result.Meta["lines"], "totalLines": result.Meta["totalLines"]}
		}
		reply.Value, reply.Display = value, result.Text
	default:
		reply.Value = result.Text
	}

	return reply
}
