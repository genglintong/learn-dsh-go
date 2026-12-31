package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"dsh-lesson/harness"
	"dsh-lesson/internal/agenttree"
	"dsh-lesson/internal/appspec"
)

// Resolve only against the calling tree. A model-supplied string must never
// be taken as a filename or as permission to open another SDK root.
func (c *sdkChildren) find(address string) *sdkChildEntry {
	for _, member := range c.catalog {
		if member.Name == address || member.ID == address {
			return member
		}
	}
	return nil
}

func (s *sdkSession) lead() *sdkSession {
	if s.child != nil {
		if s.child.root != nil {
			return s.child.root
		}
		return s.child.parent
	}
	return s
}

func subagentFailure(code harness.Code, format string, args ...any) harness.ToolOutput {
	return harness.ToolOutput{Text: "Error: " + fmt.Sprintf(format, args...), Code: code, ErrorName: "SubagentError"}
}

func queryUnavailable() harness.ToolOutput {
	return subagentFailure("SUBAGENT_CONTROL_QUERY_UNAVAILABLE", "listing subagents requires the sessionQuery service (load @deepseek-ai/dsh-session-query)")
}

func (s *sdkSession) controlTools() []harness.Tool {
	tool := func(name, description string, properties map[string]any, required []string, run func(context.Context, map[string]any) harness.ToolOutput) harness.Tool {
		schema := map[string]any{"type": "object", "properties": properties}
		if len(required) != 0 {
			schema["required"] = required
		}
		return harness.Tool{Definition: harness.ToolDefinition{Type: "function", Function: harness.ToolSchema{Name: name, Description: description, Parameters: schema}}, RunContent: run}
	}
	list := harness.Tool{Definition: appspec.Definition("list_agents"), RunContent: func(_ context.Context, args map[string]any) harness.ToolOutput {
		if len(args) != 0 {
			return harness.ToolOutput{Text: "invalid_arguments", Code: "invalid_arguments"}
		}
		if !s.runtime.childOptions.query {
			return queryUnavailable()
		}
		return harness.ToolOutput{Text: s.listAgents()}
	}}
	list.ConcurrencySafe = func(any) bool { return true }
	wait := harness.Tool{Definition: appspec.Definition("wait_agent"), RunContent: s.waitAgent}
	send := harness.Tool{Definition: appspec.Definition("send_message"), RunContent: s.sendMessage}
	tools := []harness.Tool{list, wait, send}
	if s.runtime.childOptions.interrupt {
		tools = append(tools, tool("interrupt_agent", "Ask a child to stop its current work. The request returns before it stops. A local child can be continued with send_message.", map[string]any{
			"agent": map[string]string{"type": "string", "description": "A child of the caller."},
		}, []string{"agent"}, s.interruptAgent))
	}
	return tools
}

// Read status without holding a child lock while acquiring the parent lock.
// Capacity measures activations. A row measures whether its turn is running.
func (s *sdkSession) listAgents() string {
	root := s.lead()
	root.mu.Lock()
	defer root.mu.Unlock()
	state := func(running bool) string {
		if running {
			return "running"
		}
		return "inactive"
	}
	var text strings.Builder
	fmt.Fprintf(&text, "Subagent capacity: running=%d, limit=%d\nlead [%s] — root agent", root.children.active, root.runtime.childOptions.limit, state(root.idle != nil))
	for _, member := range root.orderedMembersLocked() {
		if member.issue != "" {
			fmt.Fprintf(&text, "\n%s [%s]", member.Name, member.issue)
			continue
		}
		if member.Mode != "continuable" {
			continue
		}
		busy := false
		if child := member.live; child != nil {
			child.mu.Lock()
			busy = child.idle != nil
			child.mu.Unlock()
		}
		fmt.Fprintf(&text, "\n%s [%s]", member.Name, state(busy))
		if member.Label != "" {
			fmt.Fprintf(&text, " — %s", member.Label)
		}
	}
	return text.String()
}

// Check and subscribe under the same mutex as appendStepInputLocked. Never
// hold it during select: the goroutine delivering a child result needs it.
func (s *sdkSession) waitAgent(ctx context.Context, args map[string]any) harness.ToolOutput {
	timeout := int64(30000)
	if raw, has := args["timeout_ms"]; has {
		ms, valid := catalogInteger(raw)
		if !valid || ms < 10000 || ms > 3600000 {
			return harness.ToolOutput{Code: "WAIT_INVALID_TIMEOUT", ErrorName: "AgentWaitError", Text: "Error: timeout_ms must be an integer from 10000 through 3600000"}
		}
		timeout = ms
	} else if len(args) != 0 {
		return harness.ToolOutput{Text: "invalid_arguments", Code: "invalid_arguments"}
	}
	ready := harness.ToolOutput{Text: `{"timedOut":false}`}
	s.mu.Lock()
	if len(s.directory.notices) > 0 {
		s.mu.Unlock()
		return ready
	}
	if s.stepReady == nil {
		s.stepReady = make(chan struct{})
	}
	wake := s.stepReady
	s.mu.Unlock()
	timer := time.NewTimer(time.Duration(timeout) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-wake:
		return ready
	case <-timer.C:
		return harness.ToolOutput{Text: `{"timedOut":true}`}
	case <-ctx.Done():
		return harness.ToolOutput{Code: harness.ToolAborted, ErrorName: "AbortError", Text: "Error: tool call aborted"}
	}
}

// An interrupt is an idempotent request against the live execution only. It
// neither opens a generation nor removes the name or pending follow-ups.
func (s *sdkSession) interruptAgent(ctx context.Context, args map[string]any) harness.ToolOutput {
	address, ok := args["agent"].(string)
	if !ok || len(args) != 1 {
		return harness.ToolOutput{Text: "invalid_arguments", Code: "invalid_arguments"}
	}
	root := s.lead()
	root.mu.Lock()
	defer root.mu.Unlock()
	if ctx.Err() != nil {
		return harness.ToolOutput{Text: "Error: tool call aborted", Code: harness.ToolAborted}
	}
	id := address
	var child *sdkSession
	if address == "lead" {
		id = root.id
	} else if !root.runtime.childOptions.query {
		return queryUnavailable()
	} else if member := root.children.find(address); member != nil {
		child, id = member.live, member.ID
	} else if strings.Contains(address, "/") {
		return subagentFailure("AGENT_NAME_NOT_FOUND", "agent name %q was not found in this subagent tree; use list_agents to see the names", address)
	}
	if id == s.id {
		return subagentFailure("UNAUTHORIZED", "agent %q cannot interrupt itself", id)
	}
	if child != nil {
		if !agenttree.Descendant(s.agentPath(), child.agentPath()) {
			return subagentFailure("UNAUTHORIZED", "subagent %q is not a live descendant of agent %q", id, s.id)
		}
		child.mu.Lock()
		if child.turnCancel != nil {
			child.turnCancel()
		}
		child.mu.Unlock()
	}
	return harness.ToolOutput{Text: "interrupt requested for agent " + address}
}
