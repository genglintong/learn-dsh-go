package learn

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// HTTPModel speaks a small Chat Completions subset. The client owns authentication.
type HTTPModel struct {
	ModelID string
	Client  *http.Client
	URL     string
	Policy  Policy
	Decode  func(io.Reader) (Message, error)
}

type function struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}
type wireCall struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Function function `json:"function"`
}
type wireMessage struct {
	Role    string     `json:"role"`
	Content string     `json:"content"`
	Calls   []wireCall `json:"tool_calls,omitempty"`
	ReplyTo string     `json:"tool_call_id,omitempty"`
}

func encode(in []Message) []wireMessage {
	out := make([]wireMessage, len(in))
	for i, m := range in {
		out[i] = wireMessage{Role: m.Role, Content: m.Text, ReplyTo: m.ReplyTo}
		for _, call := range m.Calls {
			out[i].Calls = append(out[i].Calls, wireCall{call.ID, "function", function{call.Name, string(call.Args)}})
		}
	}
	return out
}

func (m HTTPModel) Complete(ctx context.Context, in []Message) (Message, error) {
	var tools []map[string]any
	for _, name := range m.Policy.Visible() {
		props := map[string]any{}
		params := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
		if name == "catalog_total" {
			props["quantity"] = map[string]any{"type": "integer", "minimum": 1, "maximum": 100}
			params["required"] = []string{"quantity"}
		}
		tools = append(tools, map[string]any{"type": "function", "function": map[string]any{"name": name, "parameters": params}})
	}
	id := m.ModelID
	if id == "" {
		id = "demo"
	}
	payload := map[string]any{"model": id, "messages": encode(in), "stream": true}
	if len(tools) > 0 {
		payload["tools"] = tools
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Message{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.URL, bytes.NewReader(body))
	if err != nil {
		return Message{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.Client.Do(req)
	if err != nil {
		return Message{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Message{}, errors.New("provider_http")
	}
	return m.Decode(resp.Body)
}
