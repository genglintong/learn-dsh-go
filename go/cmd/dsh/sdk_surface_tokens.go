package main

import (
	"bytes"
	"encoding/json"
	"strings"

	"dsh-lesson/harness"
)

func canPriceSurfaceEvent(eventType string) bool {
	switch eventType {
	case "user/message", "assistant/message", "system/message", "developer/message", "tool/result":
		return true
	}
	return false
}

// sdkSurfaceMessageTokens prices the original event, before request routing or image offload.
func sdkSurfaceMessageTokens(event sdkEvent) (int, error) {
	corrupt := harness.Code("session_corrupt")
	raw := event.Data
	if event.Type != "user/message" {
		var wrapper struct {
			Message json.RawMessage `json:"message"`
		}
		if json.Unmarshal(raw, &wrapper) != nil {
			return 0, corrupt
		}
		raw = wrapper.Message
	}
	var message struct {
		Role    string            `json:"role"`
		Content []json.RawMessage `json:"content"`
	}
	if json.Unmarshal(raw, &message) != nil || message.Content == nil {
		return 0, corrupt
	}
	if len(message.Content) == 0 && (event.Type == "assistant/message" || event.Type == "developer/message" || event.Type == "system/message") {
		return 0, nil
	}
	system := message.Role == "system"
	tokens := 4
	characters := 0
	for _, raw := range message.Content {
		var block sdkPricedBlock
		if len(raw) == 0 || raw[0] != '{' || json.Unmarshal(raw, &block) != nil {
			return 0, corrupt
		}
		if system {
			var size int
			if block.Type == "text" {
				text, ok := surfaceBlockString(block.Text)
				if !ok {
					return 0, corrupt
				}
				size = utf16Length(trimSystemText(text))
			} else {
				length, err := sdkStructuralJSONLength(raw, false)
				if err != nil {
					return 0, err
				}
				size = length
			}
			if size > 0 {
				if characters > 0 {
					characters += 2
				}
				characters += size
			}
			continue
		}
		price, err := block.tokens(raw)
		if err != nil {
			return 0, err
		}
		tokens += price
	}
	if system {
		if characters == 0 {
			return 0, nil
		}
		return 4 + (characters+3)/4, nil
	}
	return tokens, nil
}

type sdkPricedBlock struct {
	Type      string          `json:"type"`
	Text      json.RawMessage `json:"text"`
	Name      json.RawMessage `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func (block sdkPricedBlock) tokens(raw json.RawMessage) (int, error) {
	corrupt := harness.Code("session_corrupt")
	switch block.Type {
	case "text", "reasoning":
		text, ok := surfaceBlockString(block.Text)
		if !ok {
			return 0, corrupt
		}
		return 4 + textTokens(text), nil
	case "tool-call":
		name, nameOK := surfaceBlockString(block.Name)
		arguments, argumentsOK := surfaceBlockString(block.Arguments)
		if !nameOK || !argumentsOK {
			return 0, corrupt
		}
		return 4 + textTokens(name) + textTokens(arguments), nil
	default:
		length, err := sdkStructuralJSONLength(raw, block.Type == "image")
		return 4 + (length+3)/4, err
	}
}

func surfaceBlockString(raw json.RawMessage) (string, bool) {
	var value *string
	if json.Unmarshal(raw, &value) != nil || value == nil {
		return "", false
	}
	return *value, true
}

func sdkStructuralJSONLength(raw json.RawMessage, stripOffloaded bool) (int, error) {
	var value map[string]any
	if json.Unmarshal(raw, &value) != nil || value == nil {
		return 0, harness.Code("session_corrupt")
	}
	if stripOffloaded {
		delete(value, "offloaded")
	}
	return sdkJSONStringLength(value)
}

func sdkJSONStringLength(value any) (int, error) {
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(value) != nil {
		return 0, harness.Code("session_corrupt")
	}
	text := encoded.String()
	length := utf16Length(text) - 1 // Encoder adds a newline.
	// JSON.stringify writes both separators literally. Skip an escaped backslash's
	// second byte so a literal substring such as "\\u2028" keeps its full price.
	for i := 0; i < len(text)-1; i++ {
		if text[i] == '\\' {
			if strings.HasPrefix(text[i:], `\u2028`) || strings.HasPrefix(text[i:], `\u2029`) {
				length -= 5
			}
			i++
		}
	}
	return length, nil
}
