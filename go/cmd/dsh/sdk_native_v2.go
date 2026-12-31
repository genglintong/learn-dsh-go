package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"dsh-lesson/harness"
)

// V2 roots currently use the released conversation, tool, and title records
// that the SDK can replay. Other V2 payloads require their own conversion.
func supportsNativeV2(kind string) bool {
	switch kind {
	case "agent/inbox/spliced", "turn/start", "turn/end", "step/start", "step/end",
		"user/message", "assistant/message", "assistant/attempt", "tool/call", "tool/result",
		"llm/retry", "llm/retry-started", "request/header", "request/context", "session/end-seed",
		"session/title", "session/title-llm-request":
		return true
	}
	return false
}

type nativeV2PromptMigration struct {
	id       string
	rows     []sdkEventRow
	step     sdkStepBoundary
	head     int
	prompt   string
	original map[string]bool
	emitted  map[string]bool
	mapping  []int
}

func (migration *nativeV2PromptMigration) observeMessages(event sdkEvent, data nativeV3Object) error {
	var messages []json.RawMessage
	switch event.Type {
	case "user/message":
		messages = []json.RawMessage{event.Data}
	case "assistant/message", "tool/result":
		messages = []json.RawMessage{data["message"]}
	case "agent/inbox/spliced", "session/title-llm-request":
		key := "inserted"
		if event.Type == "session/title-llm-request" {
			key = "messages"
		}
		if json.Unmarshal(data[key], &messages) != nil || messages == nil {
			return harness.Code("session_corrupt")
		}
	}
	for _, value := range messages {
		var message struct{ ID string }
		if json.Unmarshal(value, &message) != nil || message.ID == "" {
			return harness.Code("session_corrupt")
		}
		if migration.emitted[message.ID] {
			return harness.Code("session_format_unsupported")
		}
		migration.original[message.ID] = true
	}
	return nil
}

func (migration *nativeV2PromptMigration) emitSystem(anchor sdkEvent, prompt string) error {
	if migration.step.Turn == 0 {
		return harness.Code("session_format_unsupported")
	}
	identity := sdkJSONString([]any{"session-format-v2-to-v3", migration.id, anchor.Seq - 1, anchor.Type})
	id := fmt.Sprintf("v2-to-v3-system-%x", sha256.Sum256([]byte(identity)))
	if migration.original[id] || migration.emitted[id] {
		return harness.Code("session_format_unsupported")
	}
	migration.emitted[id] = true
	blocks := []sdkBlock{}
	if prompt != "" {
		blocks = append(blocks, sdkBlock{Type: "text", Text: &prompt})
	}
	data, err := json.Marshal(struct {
		sdkStepBoundary
		Message map[string]any `json:"message"`
	}{migration.step, map[string]any{"id": id, "role": "system", "content": blocks,
		"source": map[string]string{"kind": "plugin", "plugin": "@deepseek-ai/dsh-system-prompt"}}})
	if err != nil {
		return harness.Code("session_corrupt")
	}
	event := sdkEvent{Seq: len(migration.rows) + 1, Time: anchor.Time, Type: "system/message", Data: data, SurfaceOp: "append"}
	if migration.head != 0 {
		event.SurfaceOp = map[string]any{"op": "replace", "startSeq": float64(migration.head), "endSeq": float64(migration.head)}
		event.SourceEventSeqs = []int{migration.head}
	}
	migration.rows = append(migration.rows, sdkEventRow{Event: event})
	migration.head, migration.prompt = event.Seq, prompt
	return nil
}

func migrateNativeV2Prompts(rows []sdkEventRow, id string) ([]sdkEventRow, error) {
	migration := nativeV2PromptMigration{id: id, mapping: []int{0}, original: map[string]bool{}, emitted: map[string]bool{}}
	bad := harness.Code("session_corrupt")
	for _, row := range rows {
		for _, source := range row.events() {
			if source.Seq != len(migration.mapping) {
				return nil, bad
			}
			var data nativeV3Object
			if json.Unmarshal(source.Data, &data) != nil || data == nil {
				return nil, bad
			}
			if err := migration.observeMessages(source, data); err != nil {
				return nil, err
			}
			if source.SurfaceOp != nil && migration.head == 0 {
				return nil, harness.Code("session_format_unsupported")
			}
			if source.Type == "request/header" {
				var header nativeV3Object
				if json.Unmarshal(data["header"], &header) != nil || header == nil {
					return nil, bad
				}
				prompt := nativeV3String(header["system"])
				if prompt != migration.prompt {
					if err := migration.emitSystem(source, prompt); err != nil {
						return nil, err
					}
				}
				delete(header, "system")
				var tools []json.RawMessage
				if json.Unmarshal(header["tools"], &tools) == nil && tools != nil && len(tools) == 0 {
					delete(header, "tools")
				}
				var defaults nativeV3Object
				if json.Unmarshal(header["adapterDefaults"], &defaults) == nil && defaults != nil && len(defaults) == 0 {
					delete(header, "adapterDefaults")
				}
				data["header"], _ = json.Marshal(header)
				source.Data, _ = json.Marshal(data)
			}
			seq := len(migration.rows) + 1
			event, err := remapSDKEvent(source, seq, func(reference any) (int, error) {
				n, ok := reference.(float64)
				if !ok || n < 1 || n >= float64(len(migration.mapping)) || n != float64(int(n)) {
					return 0, bad
				}
				return migration.mapping[int(n)], nil
			})
			if err != nil {
				return nil, err
			}
			migration.mapping = append(migration.mapping, seq)
			migration.rows = append(migration.rows, sdkEventRow{Event: event})
			switch source.Type {
			case "step/start":
				if json.Unmarshal(source.Data, &migration.step) != nil || migration.step.Turn < 1 || migration.step.Step < 1 {
					return nil, bad
				}
				if migration.head == 0 {
					if err := migration.emitSystem(source, ""); err != nil {
						return nil, err
					}
				}
			case "step/end", "turn/end":
				migration.step = sdkStepBoundary{}
			}
		}
	}
	return migration.rows, nil
}
