package acp

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestDeep433Handshake(t *testing.T) {
	for _, images := range []bool{false, true} {
		var out bytes.Buffer
		input := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":99}}`
		if err := Serve(context.Background(), strings.NewReader(input), &out, Host{Config: Config{Images: images}}); err != nil {
			t.Fatal(err)
		}
		var answer struct {
			Result struct {
				ProtocolVersion   int
				AgentCapabilities struct {
					PromptCapabilities  map[string]bool
					SessionCapabilities map[string]Fields
					McpCapabilities     map[string]bool
				}
			}
		}
		if err := json.Unmarshal(out.Bytes(), &answer); err != nil {
			t.Fatal(err)
		}
		a := answer.Result.AgentCapabilities
		if answer.Result.ProtocolVersion != 1 || len(a.PromptCapabilities) != 3 || a.PromptCapabilities["image"] != images || a.PromptCapabilities["audio"] || a.PromptCapabilities["embeddedContext"] || !a.McpCapabilities["http"] {
			t.Fatalf("握手声明不符 %+v", answer.Result)
		}
		for _, key := range []string{"close", "list", "resume"} {
			if a.SessionCapabilities[key] == nil {
				t.Fatalf("缺少会话能力 %s", key)
			}
		}
	}
}
