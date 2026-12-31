package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// The peer runs in this test executable. No Node installation, shell or
// outside service is needed to force two wire responses out of order.
func TestMCPReversePeer(t *testing.T) {
	if os.Getenv("LESSON_PEER") != "reverse" {
		return
	}
	if os.Getenv("LESSON_PARENT") != "" {
		os.Exit(2)
	}
	scanner := bufio.NewScanner(os.Stdin)
	var pending []request
	for scanner.Scan() {
		var req request
		if json.Unmarshal(scanner.Bytes(), &req) != nil {
			os.Exit(3)
		}
		pending = append(pending, req)
		if len(pending) != 2 {
			continue
		}
		for _, r := range slices.Backward(pending) {
			data, _ := json.Marshal(fields{"jsonrpc": "2.0", "id": r.ID, "result": r.Params})
			fmt.Println(string(data))
		}
		pending = nil
	}
	os.Exit(0)
}

func TestReverseWireAndCancel(t *testing.T) {
	t.Setenv("LESSON_PARENT", "private-to-parent")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c := &client{changed: make(chan struct{}, 1), closed: make(chan struct{})}
	c.wire, err = startChild(c, Config{Command: exe, Args: []string{"-test.run=^TestMCPReversePeer$"}, Env: map[string]string{"LESSON_PEER": "reverse"}, Close: 2000})
	if err != nil {
		t.Fatal(err)
	}
	defer c.wire.close()
	ctx, stop := context.WithTimeout(t.Context(), 4*time.Second)
	defer stop()
	var wg sync.WaitGroup
	for _, name := range []string{"pencil", "ruler"} {
		wg.Go(func() {
			out, err := c.call(ctx, "resources/read", fields{"name": name})
			if err != nil || out["name"] != name {
				t.Error("out-of-order response went to a different caller")
			}
		})
	}
	wg.Wait()
	short, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if _, err = c.call(short, "resources/read", nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("unanswered request remained pending")
	}
	s := c.wire.(*stdio)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.waiting) != 0 {
		t.Fatal("pending call survived cancellation")
	}
}

func TestPrivateBoundaryAndRedirect(t *testing.T) {
	hit := make(chan bool, 1)
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit <- true }))
	defer other.Close()
	sensitiveBody := "synthetic-private-marker"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
			return
		}
		w.WriteHeader(503)
		_, _ = io.WriteString(w, sensitiveBody)
	}))
	defer srv.Close()
	for _, path := range []string{"/redirect", "/failure"} {
		c := &client{closed: make(chan struct{})}
		c.wire = startHTTP(c, Config{URL: srv.URL + path})
		_, err := c.call(t.Context(), "tools/call", nil)
		c.wire.close()
		if err == nil || strings.Contains(err.Error(), sensitiveBody) || len(hit) != 0 {
			t.Fatal("response body or redirect crossed the transport boundary")
		}
	}
	t.Setenv("LESSON_SAMPLE", sensitiveBody)
	cfg, err := Parse(fields{"serverName": "shop", "transport": "streamable-http", "url": srv.URL, "headers": fields{"X-Example": "${env:LESSON_SAMPLE}"}}, nil)
	if err != nil || cfg.Headers["X-Example"] != sensitiveBody || strings.Contains(cfg.clean("error "+sensitiveBody), sensitiveBody) {
		t.Fatal("diagnostic redaction")
	}
	if _, err := outputCheck(fields{"$ref": other.URL + "/should-not-run"}); err == nil || len(hit) > 0 {
		t.Fatal("remote schema import accepted")
	}
}

func TestBadConfig(t *testing.T) {
	for _, invalid := range []fields{
		{"transport": "stdio", "serverName": "space here", "command": "node"},
		{"transport": "stdio", "serverName": "ok", "command": "node", "toolCallTimeoutMs": -1},
		{"transport": "stdio", "serverName": "ok", "command": "node", "env": fields{"bad=name": "a"}},
		{"transport": "streamable-http", "serverName": "ok", "url": "http://example.invalid/mcp"},
		{"transport": "streamable-http", "serverName": "ok", "url": "https://example.invalid/mcp", "headers": fields{"Mcp-Protocol-Version": "wrong"}},
		{"transport": "stdio", "serverName": "ok", "command": "node", "reconnect": fields{"initialDelayMs": 300, "maxDelayMs": 200}},
	} {
		if _, err := Parse(invalid, nil); err == nil {
			t.Fatal("invalid endpoint or limits accepted")
		}
	}
}

func TestSessionDisposalDropsOnlyItsOwnTools(t *testing.T) {
	g := &generation{client: &client{}, tools: map[string]remoteTool{"lookup": {raw: "lookup", public: "mcp__shop__lookup"}}}
	s := &server{cfg: Config{Name: "shop", Loading: "on-demand"}, active: g, loaded: map[string]map[string]bool{}}
	h := Host{servers: []*server{s}}
	for _, agent := range []string{"lead", "other"} {
		if out := s.loader(agent).RunContent(t.Context(), fields{"tools": []any{"lookup"}}); out.IsError || out.Code != "" {
			t.Fatal("loader failed")
		}
	}
	h.Forget("lead")
	if len(h.Tools("lead")) != 1 || len(h.Tools("other")) != 2 {
		t.Fatal("a previous activation retained its tools or the other agent lost them")
	}
}
