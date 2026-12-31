package harness

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

type Scripted struct{}

func (Scripted) Complete(_ context.Context, messages []Message, tools []ToolDefinition) (Message, error) {
	if next, ok := repairStep(messages, tools); ok {
		return next, nil
	}
	if slices.ContainsFunc(messages, func(message Message) bool { return message.Role == "developer" }) {
		messages = slices.DeleteFunc(slices.Clone(messages), func(message Message) bool { return message.Role == "developer" })
	}
	if slices.ContainsFunc(messages, func(message Message) bool { return message.SDKContext }) {
		var ordinary []Message
		for _, message := range messages {
			if !message.SDKContext {
				ordinary = append(ordinary, message)
			}
		}
		if len(ordinary) > 0 && ordinary[len(ordinary)-1].Role == "assistant" {
			return Message{Role: "assistant", Content: "directory observed"}, nil
		}
		messages = ordinary
	}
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
