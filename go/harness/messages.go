package harness

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

type messagesDeepSeek struct {
	endpoint string
	model    string
	key      string
	client   *http.Client
}

// NewMessagesDeepSeek connects the course models to DeepSeek's Messages API.
func NewMessagesDeepSeek(base, model, key string) (Model, error) {
	if base == "" {
		base = "https://api.deepseek.com/anthropic"
	}
	parsed, err := url.Parse(base)
	key = strings.TrimSpace(key)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" ||
		parsed.ForceQuery || strings.Contains(base, "#") || strings.TrimSpace(model) == "" || key == "" ||
		strings.IndexFunc(key, func(r rune) bool { return r <= ' ' || r == 127 }) >= 0 {
		return nil, Code("invalid_config")
	}
	host := parsed.Hostname()
	local := host == "127.0.0.1" || host == "localhost" || host == "::1"
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && local) {
		return nil, Code("invalid_config")
	}
	endpoint := strings.TrimRight(parsed.String(), "/")
	if !strings.HasSuffix(strings.TrimRight(parsed.EscapedPath(), "/"), "/v1") {
		endpoint += "/v1"
	}
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	return &messagesDeepSeek{endpoint + "/messages", model, key, client}, nil
}

type messagesPayload struct {
	Model     string                `json:"model"`
	Messages  []messagesPayloadTurn `json:"messages"`
	Tools     []messagesTool        `json:"tools,omitempty"`
	Stream    bool                  `json:"stream"`
	MaxTokens int                   `json:"max_tokens"`
	Thinking  map[string]string     `json:"thinking"`
}

type messagesTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
}

type messagesPayloadTurn struct {
	Role    string                 `json:"role"`
	Content []messagesPayloadBlock `json:"content"`
}

type messagesPayloadBlock struct {
	Type      string                  `json:"type"`
	Text      *string                 `json:"text,omitempty"`
	ID        string                  `json:"id,omitempty"`
	Name      string                  `json:"name,omitempty"`
	Input     json.RawMessage         `json:"input,omitempty"`
	ToolUseID string                  `json:"tool_use_id,omitempty"`
	Content   *[]messagesPayloadBlock `json:"content,omitempty"`
	IsError   bool                    `json:"is_error,omitempty"`
}

func (d *messagesDeepSeek) Complete(ctx context.Context, messages []Message, tools []ToolDefinition) (Message, error) {
	history, err := messagesHistory(messages)
	if err != nil {
		return Message{}, err
	}
	payload := messagesPayload{
		Model: d.model, Messages: history, Stream: true, MaxTokens: 4096,
		Thinking: map[string]string{"type": "disabled"},
	}
	for _, tool := range tools {
		payload.Tools = append(payload.Tools, messagesTool{tool.Function.Name, tool.Function.Description, tool.Function.Parameters})
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Message{}, Code("invalid_model_request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.endpoint, bytes.NewReader(body))
	if err != nil {
		return Message{}, Code("invalid_config")
	}
	req.Header.Set("X-API-Key", d.key)
	req.Header.Set("Anthropic-Version", "2023-06-01")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	resp, err := d.client.Do(req)
	if err != nil {
		return Message{}, Code("provider_transport")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Message{}, Code("provider_http")
	}
	result, err := readMessagesAssistant(resp.Body)
	if ctx.Err() != nil {
		return Message{}, Code("provider_transport")
	}
	return result, err
}

func messagesHistory(messages []Message) ([]messagesPayloadTurn, error) {
	history := make([]messagesPayloadTurn, 0, len(messages))
	for _, message := range messages {
		role := message.Role
		content := make([]messagesPayloadBlock, 0, 1+len(message.ToolCalls))
		if message.Content != "" {
			text := message.Content
			content = append(content, messagesPayloadBlock{Type: "text", Text: &text})
		}
		switch role {
		case "assistant":
			var err error
			content, err = assistantWireBlocks(message, content)
			if err != nil {
				return nil, err
			}
		case "tool":
			role = "user"
			result := content
			content = []messagesPayloadBlock{{
				Type: "tool_result", ToolUseID: message.ToolCallID, Content: &result, IsError: message.IsError,
			}}
		case "user":
		default:
			return nil, Code("invalid_model_request")
		}
		if len(content) == 0 {
			continue
		}
		if last := len(history) - 1; last >= 0 && history[last].Role == role {
			history[last].Content = append(history[last].Content, content...)
		} else {
			history = append(history, messagesPayloadTurn{Role: role, Content: content})
		}
	}
	pending := map[string]bool{}
	for i, message := range history {
		if message.Role == "assistant" {
			for _, block := range message.Content {
				if block.Type != "tool_use" {
					continue
				}
				if block.ID == "" || block.Name == "" || pending[block.ID] {
					return nil, Code("invalid_model_request")
				}
				pending[block.ID] = true
			}
			continue
		}
		var results, other []messagesPayloadBlock
		for _, block := range message.Content {
			if block.Type != "tool_result" {
				other = append(other, block)
				continue
			}
			if !pending[block.ToolUseID] {
				return nil, Code("invalid_model_request")
			}
			results = append(results, block)
			delete(pending, block.ToolUseID)
		}
		if len(pending) != 0 {
			return nil, Code("invalid_model_request")
		}
		if len(results) > 0 {
			history[i].Content = append(results, other...)
		}
	}
	if len(pending) != 0 {
		return nil, Code("invalid_model_request")
	}
	return history, nil
}

func assistantWireBlocks(message Message, fallback []messagesPayloadBlock) ([]messagesPayloadBlock, error) {
	blocks := make([]messagesPayloadBlock, 0, len(message.ToolCalls))
	for _, call := range message.ToolCalls {
		input := json.RawMessage(call.Function.Arguments)
		if !isJSONObject(input) {
			// Chat Completions history can contain arguments rejected by the tool.
			input = json.RawMessage("{}")
		}
		blocks = append(blocks, messagesPayloadBlock{Type: "tool_use", ID: call.ID, Name: call.Function.Name, Input: input})
	}
	if len(message.Blocks) == 0 {
		return append(fallback, blocks...), nil
	}
	byID := make(map[string]messagesPayloadBlock, len(blocks))
	for _, block := range blocks {
		byID[block.ID] = block
	}
	ordered := make([]messagesPayloadBlock, 0, len(message.Blocks))
	for _, block := range message.Blocks {
		switch block.Type {
		case "text":
			text := block.Text
			ordered = append(ordered, messagesPayloadBlock{Type: "text", Text: &text})
		case "tool_use":
			value, ok := byID[block.CallID]
			if !ok {
				return nil, Code("invalid_model_request")
			}
			ordered = append(ordered, value)
			delete(byID, block.CallID)
		default:
			return nil, Code("invalid_model_request")
		}
	}
	if len(byID) != 0 {
		return nil, Code("invalid_model_request")
	}
	return ordered, nil
}

func isJSONObject(data []byte) bool {
	data = bytes.TrimSpace(data)
	return len(data) > 0 && data[0] == '{' && json.Valid(data)
}

type messagesFrame struct {
	Type    string `json:"type"`
	Index   *int   `json:"index"`
	Message *struct {
		Usage json.RawMessage `json:"usage"`
	} `json:"message"`
	ContentBlock *struct {
		Type  string          `json:"type"`
		Text  *string         `json:"text"`
		ID    string          `json:"id"`
		Name  string          `json:"name"`
		Input json.RawMessage `json:"input"`
	} `json:"content_block"`
	Delta *struct {
		Type        string  `json:"type"`
		Text        *string `json:"text"`
		PartialJSON *string `json:"partial_json"`
		StopReason  string  `json:"stop_reason"`
	} `json:"delta"`
}

type messagesResponseBlock struct {
	closed bool
	text   strings.Builder
	input  strings.Builder
	call   ToolCall
}

type messagesResponse struct {
	started    bool
	stopReason string
	blocks     []*messagesResponseBlock
	byIndex    map[int]*messagesResponseBlock
}

func readMessagesAssistant(body io.Reader) (Message, error) {
	scanner := bufio.NewScanner(io.LimitReader(body, 8<<20))
	scanner.Buffer(make([]byte, 4096), 1<<20)
	response := messagesResponse{byIndex: map[int]*messagesResponseBlock{}}
	var eventName string
	var data []string
	firstLine := true
	for scanner.Scan() {
		line := scanner.Text()
		if !utf8.ValidString(line) {
			break
		}
		if firstLine {
			line = strings.TrimPrefix(line, "\ufeff")
			firstLine = false
		}
		if line != "" {
			field, value, _ := strings.Cut(line, ":")
			value = strings.TrimPrefix(value, " ")
			switch field {
			case "event":
				eventName = value
			case "data":
				data = append(data, value)
			}
			continue
		}
		if len(data) > 0 {
			var frame messagesFrame
			if err := json.Unmarshal([]byte(strings.Join(data, "\n")), &frame); err != nil ||
				frame.Type == "" || (eventName != "" && frame.Type != eventName) || !response.accept(frame) {
				break
			}
			if frame.Type == "message_stop" {
				return response.assistant()
			}
		}
		eventName, data = "", data[:0]
	}
	return Message{}, Code("provider_stream")
}

func (response *messagesResponse) accept(frame messagesFrame) bool {
	switch frame.Type {
	case "error":
		return false
	case "message_start":
		if response.started || frame.Message == nil || !isJSONObject(frame.Message.Usage) {
			return false
		}
		response.started = true
	case "content_block_start":
		return response.startBlock(frame)
	case "content_block_delta", "content_block_stop":
		return response.updateBlock(frame)
	case "message_delta":
		if !response.started || frame.Delta == nil {
			return false
		}
		switch frame.Delta.StopReason {
		case "end_turn", "stop_sequence", "tool_use":
			response.stopReason = frame.Delta.StopReason
		case "":
		default:
			return false
		}
	}
	return true
}

func (response *messagesResponse) startBlock(frame messagesFrame) bool {
	if !response.started || response.stopReason != "" || frame.Index == nil || *frame.Index < 0 ||
		response.byIndex[*frame.Index] != nil || frame.ContentBlock == nil {
		return false
	}
	native := frame.ContentBlock
	block := &messagesResponseBlock{}
	switch native.Type {
	case "text":
		if native.Text == nil {
			return false
		}
		block.text.WriteString(*native.Text)
	case "tool_use":
		if native.ID == "" || native.Name == "" || !isJSONObject(native.Input) {
			return false
		}
		block.call = toolCall(native.ID, native.Name, string(native.Input))
	default:
		return false
	}
	response.byIndex[*frame.Index] = block
	response.blocks = append(response.blocks, block)
	return true
}

func (response *messagesResponse) updateBlock(frame messagesFrame) bool {
	if frame.Index == nil || response.byIndex[*frame.Index] == nil {
		return false
	}
	block := response.byIndex[*frame.Index]
	if block.closed {
		return false
	}
	if frame.Type == "content_block_stop" {
		block.closed = true
		return true
	}
	if frame.Delta == nil {
		return false
	}
	delta := frame.Delta
	switch {
	case block.call.ID == "" && delta.Type == "text_delta" && delta.Text != nil:
		block.text.WriteString(*delta.Text)
	case block.call.ID != "" && delta.Type == "input_json_delta" && delta.PartialJSON != nil:
		block.input.WriteString(*delta.PartialJSON)
	default:
		return false
	}
	return true
}

func (response *messagesResponse) assistant() (Message, error) {
	if response.stopReason == "" || len(response.blocks) == 0 {
		return Message{}, Code("provider_stream")
	}
	answer := Message{Role: "assistant"}
	var text strings.Builder
	for _, block := range response.blocks {
		if !block.closed {
			return Message{}, Code("provider_stream")
		}
		if block.call.ID == "" {
			value := block.text.String()
			text.WriteString(value)
			answer.Blocks = append(answer.Blocks, AssistantBlock{Type: "text", Text: value})
			continue
		}
		call := block.call
		if block.input.Len() > 0 {
			call.Function.Arguments = block.input.String()
		}
		if !isJSONObject([]byte(call.Function.Arguments)) {
			return Message{}, Code("provider_stream")
		}
		answer.ToolCalls = append(answer.ToolCalls, call)
		answer.Blocks = append(answer.Blocks, AssistantBlock{Type: "tool_use", CallID: call.ID})
	}
	answer.Content = text.String()
	return answer, nil
}
