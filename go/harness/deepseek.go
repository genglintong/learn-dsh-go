package harness

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

type DeepSeek struct {
	endpoint        string
	model           string
	key             string
	client          *http.Client
	disableThinking bool
}

func NewDeepSeek(base, model, key string) (*DeepSeek, error) {
	if base == "" {
		base = "https://api.deepseek.com"
	}
	return newChat(base, model, key, true)
}

// NewChatCompletions uses only common request fields. In particular it lets
// the gateway choose its reasoning mode. Never guess an endpoint for a key.
func NewChatCompletions(base, model, key string) (*DeepSeek, error) {
	return newChat(base, model, key, false)
}

func newChat(base, model, key string, disableThinking bool) (*DeepSeek, error) {
	parsed, err := url.Parse(base)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" ||
		parsed.ForceQuery || strings.Contains(base, "#") || strings.TrimSpace(model) == "" || strings.TrimSpace(key) == "" {
		return nil, Code("invalid_config")
	}
	host := parsed.Hostname()
	local := host == "127.0.0.1" || host == "localhost" || host == "::1"
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && local) {
		return nil, Code("invalid_config")
	}
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	return &DeepSeek{strings.TrimRight(parsed.String(), "/") + "/chat/completions", model, key, client, disableThinking}, nil
}

func (d *DeepSeek) Complete(ctx context.Context, messages []Message, tools []ToolDefinition) (Message, error) {
	wireMessages := slices.Clone(messages)
	for i := range wireMessages {
		// Chat Completions represents tool failures only as result text.
		wireMessages[i].IsError = false
		wireMessages[i].Blocks = nil
		wireMessages[i].ReplayModel = ""
		wireMessages[i].SDKContext = false
		wireMessages[i].UserBlocks = nil
		wireMessages[i].UserContent = nil
		wireMessages[i].ToolContent = nil
	}
	payload := struct {
		Model    string            `json:"model"`
		Messages []Message         `json:"messages"`
		Tools    []ToolDefinition  `json:"tools,omitempty"`
		Stream   bool              `json:"stream"`
		Thinking map[string]string `json:"thinking,omitempty"`
	}{Model: d.model, Messages: wireMessages, Tools: tools, Stream: true}
	if d.disableThinking {
		payload.Thinking = map[string]string{"type": "disabled"}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Message{}, Code("invalid_model_request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.endpoint, bytes.NewReader(body))
	if err != nil {
		return Message{}, Code("invalid_config")
	}
	req.Header.Set("Authorization", "Bearer "+d.key)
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
	return readAssistant(resp.Body)
}

type callFragment struct {
	Index *int `json:"index"`
	ToolCall
}

type completionFrame struct {
	Error   json.RawMessage `json:"error"`
	Choices []struct {
		Index  *int   `json:"index"`
		Finish string `json:"finish_reason"`
		Delta  struct {
			Content string         `json:"content"`
			Calls   []callFragment `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
}

func readAssistant(body io.Reader) (Message, error) {
	scanner := bufio.NewScanner(io.LimitReader(body, 8<<20))
	scanner.Buffer(make([]byte, 4096), 1<<20)
	calls := map[int]ToolCall{}
	var content strings.Builder
	var data []string
	sawChoice := false
	for scanner.Scan() {
		line := scanner.Text()
		if !utf8.ValidString(line) {
			break
		}
		if line != "" {
			if field, value, _ := strings.Cut(line, ":"); field == "data" {
				data = append(data, strings.TrimPrefix(value, " "))
			}
			continue
		}
		if len(data) == 0 {
			continue
		}
		frame := strings.Join(data, "\n")
		data = data[:0]
		if frame == "[DONE]" {
			if !sawChoice {
				break
			}
			answer := Message{Role: "assistant", Content: content.String()}
			indices := make([]int, 0, len(calls))
			for index := range calls {
				indices = append(indices, index)
			}
			sort.Ints(indices)
			for _, index := range indices {
				answer.ToolCalls = append(answer.ToolCalls, calls[index])
			}
			return answer, nil
		}
		var chunk completionFrame
		if err := json.Unmarshal([]byte(frame), &chunk); err != nil ||
			(len(chunk.Error) > 0 && string(chunk.Error) != "null") {
			break
		}
		for _, choice := range chunk.Choices {
			if choice.Index == nil || *choice.Index != 0 {
				continue
			}
			if choice.Finish != "" && choice.Finish != "stop" && choice.Finish != "tool_calls" {
				return Message{}, Code("provider_stream")
			}
			sawChoice = true
			content.WriteString(choice.Delta.Content)
			for _, fragment := range choice.Delta.Calls {
				if fragment.Index == nil || *fragment.Index < 0 || *fragment.Index >= 128 {
					return Message{}, Code("provider_stream")
				}
				call := calls[*fragment.Index]
				if fragment.ID != "" {
					call.ID += fragment.ID
				}
				if fragment.Type != "" {
					if fragment.Type != "function" {
						return Message{}, Code("provider_stream")
					}
					call.Type = fragment.Type
				}
				call.Function.Name += fragment.Function.Name
				call.Function.Arguments += fragment.Function.Arguments
				calls[*fragment.Index] = call
			}
		}
	}
	return Message{}, Code("provider_stream")
}
