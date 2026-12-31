package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestMessagesDeepSeekToolRound(t *testing.T) {
	requests := make(chan map[string]any, 2)
	const usage = `{"type":"message_start","message":{"usage":{"input_tokens":3,"output_tokens":0}}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/proxy/v1/messages" {
			t.Error("model did not call the Messages endpoint")
		}
		if r.Header.Get("x-api-key") != "fixture-only" || r.Header.Get("Authorization") != "" ||
			r.Header.Get("anthropic-version") != "2023-06-01" || r.Header.Get("Accept") != "text/event-stream" {
			t.Error("incorrect Messages request headers")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error("could not decode Messages request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		first := len(requests) == 0
		requests <- body
		w.Header().Set("Content-Type", "text/event-stream")
		if first {
			writeMessagesFrames(w,
				usage,
				`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"Checking "}}`,
				`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"目录"}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"content_block_start","index":3,"content_block":{"type":"tool_use","id":"toolu_status","name":"catalog_status","input":{}}}`,
				`{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"toolu_total","name":"catalog_total","input":{}}}`,
				`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"quantity\":"}}`,
				`{"type":"content_block_stop","index":3}`,
				`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"3}"}}`,
				`{"type":"content_block_stop","index":1}`,
				`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":8}}`,
				`{"type":"message_stop"}`)
			return
		}
		writeMessagesFrames(w,
			usage,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"catalog:ok | total:21"}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`,
			`{"type":"message_stop"}`)
	}))
	defer server.Close()

	model, err := NewMessagesDeepSeek(server.URL+"/proxy/v1/", "fixture-model", "fixture-only")
	if err != nil {
		t.Fatalf("create Messages model: %v", err)
	}
	registry, err := NewRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	draft, err := Run(context.Background(), model, registry, nil, "report 3", 2)
	if err != nil {
		t.Fatalf("complete tool round: %v", err)
	}
	if draft.Text != "catalog:ok | total:21" {
		t.Fatalf("wrong completed text: %q", draft.Text)
	}
	if len(requests) != 2 {
		t.Fatalf("got %d provider requests, want 2", len(requests))
	}
	first, second := <-requests, <-requests
	for _, request := range []map[string]any{first, second} {
		if request["model"] != "fixture-model" || request["stream"] != true ||
			request["max_tokens"] == nil || !reflect.DeepEqual(request["thinking"], map[string]any{"type": "disabled"}) {
			t.Fatal("Messages common parameters missing")
		}
	}
	checkMessagesJSON(t, first["messages"], `[{"role":"user","content":[{"type":"text","text":"report 3"}]}]`)
	checkMessagesJSON(t, first["tools"], `[
		{"name":"catalog_status","description":"Read the catalog status","input_schema":{"type":"object","properties":{},"additionalProperties":false}},
		{"name":"catalog_total","description":"Calculate the total for quantity","input_schema":{"type":"object","properties":{"quantity":{"type":"integer","minimum":1,"maximum":100}},"required":["quantity"],"additionalProperties":false}}
	]`)
	checkMessagesJSON(t, second["messages"], `[
		{"role":"user","content":[{"type":"text","text":"report 3"}]},
		{"role":"assistant","content":[
			{"type":"text","text":"Checking 目录"},
			{"type":"tool_use","id":"toolu_status","name":"catalog_status","input":{}},
			{"type":"tool_use","id":"toolu_total","name":"catalog_total","input":{"quantity":3}}
		]},
		{"role":"user","content":[
			{"type":"tool_result","tool_use_id":"toolu_status","content":[{"type":"text","text":"catalog:ok"}]},
			{"type":"tool_result","tool_use_id":"toolu_total","content":[{"type":"text","text":"total:21"}]}
		]}
	]`)
}

func TestMessagesDeepSeekFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   Code
	}{
		{"non-success HTTP", http.StatusBadRequest, "synthetic provider error", "provider_http"},
		{"redirect", http.StatusTemporaryRedirect, "", "provider_http"},
		{"mismatched event", http.StatusOK, "event: ping\ndata: {\"type\":\"message_start\"}\n\n", "provider_stream"},
		{"in-band error", http.StatusOK, "data: {\"type\":\"error\",\"error\":{\"message\":\"synthetic provider error\"}}\n\n", "provider_stream"},
		{"no terminal event", http.StatusOK, "data: {\"type\":\"message_start\",\"message\":{\"usage\":{}}}\n\n", "provider_stream"},
		{"unterminated terminal event", http.StatusOK, strings.Join([]string{
			"data: {\"type\":\"message_start\",\"message\":{\"usage\":{}}}\n\n",
			"data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"hello\"}}\n\n",
			"data: {\"type\":\"content_block_stop\",\"index\":0}\n\n",
			"data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\n",
			"data: {\"type\":\"message_stop\"}\n",
		}, ""), "provider_stream"},
		{"unclosed content block", http.StatusOK, strings.Join([]string{
			"data: {\"type\":\"message_start\",\"message\":{\"usage\":{}}}\n\n",
			"data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"hello\"}}\n\n",
			"data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\n",
			"data: {\"type\":\"message_stop\"}\n\n",
		}, ""), "provider_stream"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/messages" {
					t.Error("incorrect Messages request target")
				}
				w.Header().Set("Location", "/redirect")
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer server.Close()
			model, err := NewMessagesDeepSeek(server.URL, "fixture-model", "fixture-only")
			if err != nil {
				t.Fatalf("create Messages model: %v", err)
			}
			if got, err := model.Complete(context.Background(), []Message{{Role: "user", Content: "hello"}}, nil); err != tc.want || got.Role != "" {
				t.Fatalf("got response role %q and error %v, want empty response and %v", got.Role, err, tc.want)
			}
		})
	}
}

func TestMessagesDeepSeekCancellation(t *testing.T) {
	ready := make(chan struct{})
	unblocked := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		writeMessagesFrames(w, `{"type":"message_start","message":{"usage":{}}}`)
		w.(http.Flusher).Flush()
		close(ready)
		<-r.Context().Done()
		close(unblocked)
	}))
	defer server.Close()
	model, err := NewMessagesDeepSeek(server.URL, "fixture-model", "fixture-only")
	if err != nil {
		t.Fatalf("create Messages model: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := model.Complete(ctx, []Message{{Role: "user", Content: "hello"}}, nil)
		result <- err
	}()
	select {
	case <-ready:
		cancel()
	case <-ctx.Done():
		t.Fatal("model did not open SSE response")
	}
	select {
	case err := <-result:
		if err != Code("provider_transport") {
			t.Fatalf("canceled provider request returned %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("provider request did not return on cancellation")
	}
	select {
	case <-unblocked:
	case <-time.After(2 * time.Second):
		t.Fatal("cancellation did not close the provider connection")
	}
}

func TestChatCompletionsKeepsToolFailureInternal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		var request struct {
			Messages []map[string]any
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Messages) == 0 {
			t.Error("could not decode Chat Completions request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if len(request.Messages) == 1 {
			fmt.Fprintln(w, `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"fixture-tool",`+
				`"type":"function","function":{"name":"catalog_total","arguments":"{}"}}]}}]}`)
			fmt.Fprint(w, "\ndata: [DONE]\n\n")
			return
		}
		last := request.Messages[len(request.Messages)-1]
		want := map[string]any{"role": "tool", "tool_call_id": "fixture-tool", "content": "invalid_arguments"}
		if !reflect.DeepEqual(last, want) {
			t.Errorf("unexpected legacy tool result: %v", last)
		}
		fmt.Fprintln(w, `data: {"choices":[{"index":0,"delta":{"content":"failed tool acknowledged"}}]}`)
		fmt.Fprint(w, "\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	model, err := NewDeepSeek(server.URL, "fixture-model", "fixture-only")
	if err != nil {
		t.Fatal(err)
	}
	registry, err := NewRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	journal := Journal{Root: t.TempDir()}
	app := App{Model: model, Registry: registry, Rounds: 2, Journal: journal}
	if _, err := app.Run(context.Background(), "total", "demo"); err != nil {
		t.Fatal(err)
	}
	records, err := journal.Load("demo")
	if err != nil || len(records) != 1 || len(records[0].Messages) != 4 {
		t.Fatalf("journal did not retain completed turn: %v", err)
	}
	stored, err := json.Marshal(records[0].Messages[2])
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if err := json.Unmarshal(stored, &result); err != nil || result["is_error"] != true {
		t.Fatal("journal did not retain the internal tool failure flag")
	}
}

func writeMessagesFrames(w io.Writer, frames ...string) {
	for _, frame := range frames {
		var event struct{ Type string }
		json.Unmarshal([]byte(frame), &event)
		fmt.Fprintf(w, "event: %s\r\ndata: %s\r\n\r\n", event.Type, frame)
	}
}

func checkMessagesJSON(t *testing.T, actual any, expected string) {
	t.Helper()
	var want any
	if err := json.Unmarshal([]byte(expected), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, want) {
		got, _ := json.Marshal(actual)
		t.Fatalf("got %s, want %s", got, expected)
	}
}
