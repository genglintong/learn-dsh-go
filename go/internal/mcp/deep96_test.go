package mcp

import (
	"io"
	"strings"
	"testing"
)

func TestDeep96SSEEventBoundary(t *testing.T) {
	c := &client{changed: make(chan struct{}, 1)}
	w := httpWire{client: c}
	stream := []string{": ignorable", "", "event: message", `data: {"jsonrpc":"2.0","method":"notifications/tools/list_changed"}`, "", `data: {"jsonrpc":"2.0","id":2,"result":{"price":0}}`, "", `data: {"jsonrpc":"2.0","id":3,`, `data: "result":{"price":7}}`, "", ""}
	text := strings.Join(stream, "\r\n")
	readers := []io.Reader{}
	for _, char := range text {
		readers = append(readers, strings.NewReader(string(char)))
	}
	out, err := w.events(io.MultiReader(readers...), 3)
	if err != nil || out["price"] != float64(7) || len(c.changed) != 1 {
		t.Fatal("chunks, notifications or unrelated id confused a complete response")
	}
	if _, err := w.events(strings.NewReader(`data: {"jsonrpc":"2.0","id":3,"result":{}}`), 3); err == nil {
		t.Fatal("unterminated event was delivered")
	}
}
