package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestRequestMeasurement(t *testing.T) {
	data, err := os.ReadFile("../../../tests/request-measurement-fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []struct {
		Name          string          `json:"name"`
		InputTokens   *int64          `json:"inputTokens"`
		Durable       string          `json:"durable"`
		Stream        json.RawMessage `json:"stream"`
		StreamTokens  int             `json:"streamTokens"`
		SurfaceTokens int64           `json:"surfaceTokens"`
		TotalTokens   int64           `json:"totalTokens"`
	}
	if err := json.Unmarshal(data, &fixtures); err != nil {
		t.Fatal(err)
	}
	for _, fixture := range fixtures {
		t.Run(fixture.Name, func(t *testing.T) {
			header := sdkRequestHeader{Config: sdkCallConfig{Provider: "scripted", Model: "measure-fixture"}}
			var rows []sdkEventRow
			appendEvent := func(kind string, data any, surfaceOp any) {
				raw, err := json.Marshal(data)
				if err != nil {
					t.Fatal(err)
				}
				rows = append(rows, sdkEventRow{Event: sdkEvent{Seq: len(rows) + 1, Type: kind, Data: raw, SurfaceOp: surfaceOp}})
			}
			user := func(text, id string) map[string]any {
				return map[string]any{"id": "msg-" + strings.Repeat(id, 32), "role": "user", "source": map[string]string{"kind": "user"},
					"content": []map[string]string{{"type": "text", "text": text}}}
			}
			boundary := sdkStepBoundary{Turn: 1, Step: 1}
			appendEvent("user/message", user("abcd", "a"), "append")
			appendEvent("step/start", boundary, nil)
			appendEvent("request/header", sdkHeaderEvent{Header: header, Reason: "initial"}, nil)
			appendEvent("user/message", user("late", "b"), "append")
			content := []map[string]string{}
			if fixture.Durable != "" {
				content = append(content, map[string]string{"type": "text", "text": fixture.Durable})
			}
			assistant := map[string]any{"turn": 1, "step": 1, "stream": fixture.Stream, "message": map[string]any{"role": "assistant",
				"content": content, "source": map[string]string{"kind": "model", "model": header.Config.Model, "provider": header.Config.Provider}}}
			if fixture.InputTokens != nil {
				assistant["usage"] = map[string]int64{"inputTokens": *fixture.InputTokens, "outputTokens": 9,
					"cacheReadTokens": 7, "cacheWriteTokens": 2, "totalTokens": *fixture.InputTokens + 18}
			}
			appendEvent("assistant/message", assistant, "append")
			appendEvent("step/end", boundary, nil)
			var stream []sdkAnchorRecord
			if err := json.Unmarshal(fixture.Stream, &stream); err != nil {
				t.Fatal(err)
			}
			if tokens, err := sdkAssistantStreamTokens(stream); err != nil || tokens != fixture.StreamTokens {
				t.Fatalf("raw stream tokens = %d, want %d, err = %v", tokens, fixture.StreamTokens, err)
			}
			surface, err := buildSDKSurface(rows)
			if err != nil {
				t.Fatal(err)
			}
			if tokens, err := measurePressure(rows, header, surface, structuralNodeTokens); err != nil || tokens != fixture.TotalTokens {
				t.Fatalf("pressure = %d, want %d, err = %v", tokens, fixture.TotalTokens, err)
			}
			header.Config.MaxTokens = 1024
			if tokens, err := measurePressure(rows, header, surface, structuralNodeTokens); err != nil || tokens != fixture.SurfaceTokens {
				t.Fatalf("pressure after header override = %d, want %d, err = %v", tokens, fixture.SurfaceTokens, err)
			}
		})
	}
}
