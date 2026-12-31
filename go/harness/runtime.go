package harness

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

type Code string

func (code Code) Error() string { return string(code) }

type Message struct {
	Role       string           `json:"role"`
	Content    string           `json:"content"`
	ToolCalls  []ToolCall       `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
	IsError    bool             `json:"is_error,omitempty"`
	Blocks     []AssistantBlock `json:"assistant_blocks,omitempty"`
}

// AssistantBlock retains native provider ordering, while the loop still reads
// text and tool calls through their existing projections.
type AssistantBlock struct {
	Type   string `json:"type"`
	Text   string `json:"text,omitempty"`
	CallID string `json:"call_id,omitempty"`
}

type Event struct {
	Seq    int    `json:"seq"`
	Type   string `json:"type"`
	Round  int    `json:"round,omitempty"`
	Tool   string `json:"tool,omitempty"`
	CallID string `json:"callId,omitempty"`
	Text   string `json:"text,omitempty"`
	Code   Code   `json:"code,omitempty"`
}

type Result struct {
	Text   string  `json:"text"`
	Events []Event `json:"events"`
}

type Model interface {
	Complete(context.Context, []Message, []ToolDefinition) (Message, error)
}

type Scripted struct{}

func (Scripted) Complete(_ context.Context, messages []Message, _ []ToolDefinition) (Message, error) {
	last := messages[len(messages)-1]
	if last.Role == "user" && last.Content == "recall" {
		for i := len(messages) - 2; i >= 0; i-- {
			if memory, found := strings.CutPrefix(messages[i].Content, "remember "); messages[i].Role == "user" && found {
				return Message{Role: "assistant", Content: "recall: " + memory}, nil
			}
		}
		return Message{Role: "assistant", Content: "recall: (empty)"}, nil
	}
	if last.Role == "tool" {
		i := len(messages) - 1
		for i >= 0 && messages[i].Role == "tool" {
			i--
		}
		if i > 0 && messages[i-1].Content == "loop" {
			return assistantCalls(toolCall("call-1", "catalog_status", "{}")), nil
		}
		parts := make([]string, 0, len(messages)-i-1)
		for _, result := range messages[i+1:] {
			parts = append(parts, result.Content)
		}
		return Message{Role: "assistant", Content: strings.Join(parts, " | ")}, nil
	}
	action, argument, hasArgument := strings.Cut(last.Content, " ")
	switch {
	case action == "status" && !hasArgument, action == "loop" && !hasArgument:
		return assistantCalls(toolCall("call-1", "catalog_status", "{}")), nil
	case action == "missing-tool" && !hasArgument:
		return assistantCalls(toolCall("call-1", "missing", "{}")), nil
	case (action == "total" || action == "report" || action == "label") && hasArgument:
		var quantity any
		if parsed, err := strconv.Atoi(argument); err == nil {
			quantity = parsed
		}
		if action == "label" {
			params, _ := json.Marshal(map[string]any{"id": quantity})
			return assistantCalls(toolCall("call-1", "catalog_label", string(params))), nil
		}
		params, _ := json.Marshal(map[string]any{"quantity": quantity})
		if action == "report" {
			return assistantCalls(toolCall("call-1", "catalog_status", "{}"), toolCall("call-2", "catalog_total", string(params))), nil
		}
		return assistantCalls(toolCall("call-1", "catalog_total", string(params))), nil
	default:
		return Message{Role: "assistant", Content: "echo: " + last.Content}, nil
	}
}

func toolCall(id, name, arguments string) ToolCall {
	return ToolCall{ID: id, Type: "function", Function: ToolFunction{Name: name, Arguments: arguments}}
}

func assistantCalls(calls ...ToolCall) Message {
	return Message{Role: "assistant", ToolCalls: calls}
}

func MaxRounds(value string) (int, error) {
	if value == "" {
		return 4, nil
	}
	if strings.Trim(value, "0123456789") != "" {
		return 0, Code("invalid_config")
	}
	rounds, err := strconv.Atoi(value)
	if err != nil || rounds < 1 || rounds > 20 {
		return 0, Code("invalid_config")
	}
	return rounds, nil
}

type Draft struct {
	Result
	Messages []Message
}

type Observer func(Event) error

func Run(ctx context.Context, model Model, registry Registry, history []Message, prompt string, maxRounds int) (Draft, error) {
	return runObserved(ctx, model, registry, history, prompt, maxRounds, nil)
}

func runObserved(ctx context.Context, model Model, registry Registry, history []Message, prompt string, maxRounds int, observe Observer) (Draft, error) {
	if strings.TrimSpace(prompt) == "" {
		return Draft{}, Code("invalid_prompt")
	}
	messages := append(append([]Message(nil), history...), Message{Role: "user", Content: prompt})
	var events []Event
	emit := func(event Event) error {
		event.Seq = len(events) + 1
		if observe != nil {
			if err := observe(event); err != nil {
				return err
			}
		}
		events = append(events, event)
		return nil
	}
	if err := emit(Event{Type: "turn.started"}); err != nil {
		return Draft{}, err
	}
	for round := 1; round <= maxRounds; round++ {
		if err := emit(Event{Type: "model.request", Round: round}); err != nil {
			return Draft{}, err
		}
		answer, err := model.Complete(ctx, messages, registry.Definitions())
		if err != nil {
			return Draft{}, err
		}
		messages = append(messages, answer)
		if len(answer.ToolCalls) == 0 {
			if err := emit(Event{Type: "turn.completed"}); err != nil {
				return Draft{}, err
			}
			return Draft{Result{Text: answer.Content, Events: events}, messages[len(history):]}, nil
		}
		if round == maxRounds {
			break
		}
		if !validCalls(answer.ToolCalls) {
			return Draft{}, Code("invalid_model_response")
		}
		for _, call := range answer.ToolCalls {
			event := Event{Type: "tool.request", Round: round, Tool: call.Function.Name, CallID: call.ID}
			if err := emit(event); err != nil {
				return Draft{}, err
			}
			text, code := registry.Dispatch(call)
			event.Type, event.Text, event.Code = "tool.result", text, code
			if err := emit(event); err != nil {
				return Draft{}, err
			}
			messages = append(messages, Message{Role: "tool", Content: text, ToolCallID: call.ID, IsError: code != ""})
		}
	}
	return Draft{}, Code("round_limit")
}

func validCalls(calls []ToolCall) bool {
	seen := make(map[string]bool, len(calls))
	for _, call := range calls {
		if call.ID == "" || call.Function.Name == "" || call.Type != "function" || seen[call.ID] {
			return false
		}
		seen[call.ID] = true
	}
	return true
}
