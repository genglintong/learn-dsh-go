package main

import (
	"encoding/json"

	"dsh-lesson/harness"
)

type nativeV3Object = map[string]json.RawMessage

func nativeV3String(value json.RawMessage) string {
	var text string
	_ = json.Unmarshal(value, &text)
	return text
}

func migrateV3Message(message json.RawMessage, toolResult bool) (json.RawMessage, error) {
	bad := harness.Code("session_corrupt")
	var fields, source nativeV3Object
	if json.Unmarshal(message, &fields) != nil || fields == nil ||
		json.Unmarshal(fields["source"], &source) != nil || source == nil {
		return nil, bad
	}
	role := nativeV3String(fields["role"])
	if nativeV3String(source["kind"]) == "plugin" {
		var plugin *string
		if json.Unmarshal(source["plugin"], &plugin) != nil || plugin == nil {
			return nil, bad
		}
		kind := nativeV3Producer(*plugin, role)
		source["kind"], _ = json.Marshal(kind)
		delete(source, "plugin")
		fields["source"], _ = json.Marshal(source)
	}
	if toolResult && role == "user" {
		lifted, err := liftNativeV3ToolResult(fields, source)
		if err != nil {
			return nil, err
		}
		fields = lifted
	}
	if err := migrateV3Content(fields); err != nil {
		return nil, err
	}
	return json.Marshal(fields)
}

func migrateV3Content(message nativeV3Object) error {
	bad := harness.Code("session_corrupt")
	var content []json.RawMessage
	if json.Unmarshal(message["content"], &content) != nil || content == nil {
		return bad
	}
	for i, original := range content {
		var block nativeV3Object
		if json.Unmarshal(original, &block) != nil || block == nil {
			return bad
		}
		var kind *string
		if json.Unmarshal(block["type"], &kind) != nil || kind == nil {
			return bad
		}
		switch *kind {
		case "text", "reasoning", "image", "file", "tool-call", "tool-result":
			continue
		}
		block["type"], _ = json.Marshal("plugin:" + *kind)
		content[i], _ = json.Marshal(block)
	}
	message["content"], _ = json.Marshal(content)
	return nil
}

func nativeV3Producer(plugin, role string) string {
	switch plugin {
	case "compact":
		return "compact-checkpoint"
	case "tools-code-mode", "tools-ptc":
		return "ptc-mode"
	case "dsh-compaction-basic":
		return "compact-basic"
	case "@deepseek-ai/dsh-system-prompt":
		if role == "system" {
			return "system-prompt"
		}
		return "runtime-context"
	case "agent-instructions", "session-reference", "team-message", "goal", "skill-invocation", "skill-catalog",
		"coordinator", "subagent-report", "subagent-settled", "webhook", "agent-message", "model-selection",
		"plan-mode", "time-context", "tmux-context", "user-approval", "repeat-tool-reminder", "tool-cordis",
		"cordis-host-runner", "tool-goal", "tool-jobs", "hooks-codex", "hooks-claude-code", "schedule", "dsh-session-title-llm":
		return plugin
	default:
		return "plugin:" + plugin
	}
}

func liftNativeV3ToolResult(message, source nativeV3Object) (nativeV3Object, error) {
	bad := harness.Code("session_corrupt")
	callID := nativeV3String(source["callId"])
	var blocks []nativeV3Object
	if nativeV3String(message["id"]) == "" || nativeV3String(source["kind"]) != "tool" || callID == "" ||
		json.Unmarshal(message["content"], &blocks) != nil || len(blocks) != 1 {
		return nil, bad
	}
	wrapper := blocks[0]
	if nativeV3String(wrapper["type"]) != "tool-result" || nativeV3String(wrapper["toolCallId"]) != callID {
		return nil, bad
	}
	var content []json.RawMessage
	if json.Unmarshal(wrapper["content"], &content) != nil || content == nil {
		return nil, bad
	}
	for _, block := range content {
		var fields nativeV3Object
		if json.Unmarshal(block, &fields) == nil && nativeV3String(fields["type"]) == "tool-result" {
			return nil, harness.Code("session_format_unsupported")
		}
	}
	lifted := nativeV3Object{"role": json.RawMessage(`"tool"`), "source": message["source"], "id": message["id"],
		"toolCallId": source["callId"], "content": wrapper["content"]}
	if flag, ok := wrapper["isError"]; ok {
		if string(flag) != "true" && string(flag) != "false" {
			return nil, bad
		}
		lifted["isError"] = flag
	}
	for key, value := range message {
		switch key {
		case "id", "role", "source", "content":
		default:
			lifted["plugin:message:"+key] = value
		}
	}
	for key, value := range wrapper {
		switch key {
		case "type", "toolCallId", "content", "isError":
		default:
			lifted["plugin:result:"+key] = value
		}
	}
	return lifted, nil
}

func migrateV3MessageData(event sdkEvent) (json.RawMessage, error) {
	switch event.Type {
	case "user/message":
		return migrateV3Message(event.Data, false)
	case "system/message", "assistant/message", "tool/result", "agent/inbox/spliced", "session/title-llm-request", "request/header":
	default:
		return event.Data, nil
	}
	var data nativeV3Object
	if json.Unmarshal(event.Data, &data) != nil || data == nil {
		return nil, harness.Code("session_corrupt")
	}
	switch event.Type {
	case "system/message", "assistant/message", "tool/result":
		message, err := migrateV3Message(data["message"], event.Type == "tool/result")
		if err != nil {
			return nil, err
		}
		data["message"] = message
	case "agent/inbox/spliced", "session/title-llm-request":
		key := "inserted"
		if event.Type == "session/title-llm-request" {
			key = "messages"
		}
		var messages []json.RawMessage
		if json.Unmarshal(data[key], &messages) != nil || messages == nil {
			return nil, harness.Code("session_corrupt")
		}
		for i, message := range messages {
			next, err := migrateV3Message(message, false)
			if err != nil {
				return nil, err
			}
			messages[i] = next
		}
		data[key], _ = json.Marshal(messages)
	case "request/header":
		var header struct {
			Tools []json.RawMessage `json:"tools"`
		}
		if json.Unmarshal(data["header"], &header) == nil {
			for _, definition := range header.Tools {
				var tool nativeV3Object
				_ = json.Unmarshal(definition, &tool)
				if _, present := tool["deferLoading"]; present {
					return nil, harness.Code("session_format_unsupported")
				}
			}
		}
		return event.Data, nil
	}
	return json.Marshal(data)
}
