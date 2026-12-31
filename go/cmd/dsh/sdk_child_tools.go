package main

import (
	"context"
	"fmt"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/agenttree"
)

// Text and argument descriptions follow the fixed DSH tool-subagent profile.
// Only the provider changes. Name reservations, admission and limits are shared.
const sdkChildGuidance = "Your final answer is delivered automatically if your parent is still online. Include the result and relevant evidence in that answer; the parent does not receive your full transcript, tool output, or reasoning. If your last action is a message to your parent, the completion notice omits your final answer; include the result and relevant evidence in that message."

func (opts sdkChildOptions) guidance() string {
	var choices []string
	if opts.spawn {
		choices = append(choices, "`subagent`")
	}
	if opts.fork {
		choices = append(choices, "`subagent_fork`")
	}
	return fmt.Sprintf("Start independent delegations with %s together in one assistant message and continue useful work while they run. The concurrency limit of all the subagents is %d. When only waiting for their results remains, end your turn instead of sleeping or polling; the next result starts a new turn. Collect the subagent results required to complete the task before giving the user a final answer.\n\nBash, formatters, code generators, and scripts can overwrite concurrent edits without conflict detection; coordinate their changes explicitly. The agent integrating the work must review the final diff and run relevant tests.", strings.Join(choices, " or "), opts.limit)
}

func (s *sdkSession) controlIdentity() string {
	if !s.runtime.childOptions.control || !s.timeline.native {
		return ""
	}
	who := "You are the root agent. Your name is \"lead\"."
	tail := ""
	if s.child != nil {
		who = fmt.Sprintf("You are a subagent delegated by agent %s.\nYour name is %s.\nThe root agent of your collaboration tree is \"lead\".", directoryJSON(agenttree.ParentPath(s.child.name)), directoryJSON(s.child.name))
		tail = "\nWhen you finish, use send_message to send a self-contained result to the agent that delegated you. Message any agent as soon as a finding changes what it should do next; sending a message does not end your turn."
	}
	if s.hasBoard() {
		tail = ""
	}
	return who + "\n\nTo message other agents, use send_message({ agent: \"<agent-name>\", message: \"...\" })." + tail + "\nUse list_agents({}) to find your collaborator agents and their names."
}

func (s *sdkSession) childTool(provider string) harness.Tool {
	name, description, prompt := "subagent", "Delegate a self-contained task to a subagent (a separate agent that works in its own context) to offload focused, independent work — research, a scoped implementation, an analysis — so it does not consume this conversation's context. The subagent returns its result, not its intermediate steps.", "The complete, self-contained task for the subagent. It does not share this conversation's context, so include everything it needs."
	if provider == "fork" {
		name, description, prompt = "subagent_fork", "Delegate a task to a subagent that inherits this conversation: a child agent seeded with all completed turns so far (it does not see the current in-flight turn). Use this when the subtask builds on this conversation's context — a follow-up analysis, a review, a continuation — without consuming this conversation's context for the work itself. You receive its result, not its intermediate steps.", "The task for the subagent. It already sees this conversation's completed turns, so build on them freely and state only what is new."
	}
	t := harness.ChildTool(description+" This tool starts an independently managed subagent and immediately returns its name. If you are still online when it finishes, the runtime automatically delivers its completion notice. The notice includes the final answer unless the child sent you a message just before finishing. Use `send_message` to steer it while running or continue its conversation after it finishes.", func(ctx context.Context, task harness.ChildTask) harness.ToolOutput {
		return s.spawnChild(ctx, task, provider)
	})
	t.Definition.Function.Name = name
	params := t.Definition.Function.Parameters
	params["properties"] = map[string]any{
		"description": map[string]string{"type": "string", "description": "A short (3-5 word) description of the delegated task, for display. Use the language of the user's current request."},
		"name":        map[string]string{"type": "string", "description": "Optional short name for the subagent, unique among the subagents you create: lower-case letters, digits, and hyphens, starting with a letter, at most 32 characters; lead is reserved for the root agent. Omitted names default to agent-1, agent-2, and so on."},
		"prompt":      map[string]string{"type": "string", "description": prompt},
	}
	delete(params, "additionalProperties")
	return t
}
