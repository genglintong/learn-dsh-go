package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sync/atomic"
	"testing"
	"time"

	"dsh-lesson/harness"
	"dsh-lesson/internal/launcher"
)

// TestSDKToolHarness runs the normal SDK server with local, gated test tools.
// The contract test starts this test binary in place of the packaged CLI.
func TestSDKToolHarness(t *testing.T) {
	root := os.Getenv("DSH_TEST_TOOL_URL")
	if root == "" {
		return
	}
	endpoint, err := url.Parse(root)
	if err != nil || endpoint.Scheme != "http" || endpoint.Hostname() != "127.0.0.1" || endpoint.Port() == "" {
		os.Exit(fail(harness.Code("invalid_fixture_url")))
	}
	client := &http.Client{Timeout: 7 * time.Second}
	idPattern := regexp.MustCompile(`^[a-z][a-z0-9-]{0,15}$`)
	var bSettled atomic.Bool
	run := func(ctx context.Context, args map[string]any) (string, bool) {
		id, ok := args["id"].(string)
		if !ok || !idPattern.MatchString(id) {
			return "", false
		}
		stop := context.AfterFunc(ctx, func() {
			resp, err := client.Get(root + "/abort/" + id)
			if err == nil {
				resp.Body.Close()
			}
		})
		defer stop()
		// This gate models a body that observes cancellation but drains before return.
		resp, err := client.Get(root + "/run/" + id)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		text, err := io.ReadAll(io.LimitReader(resp.Body, 1024))
		if id == "b" {
			bSettled.Store(true)
		}
		return string(text), err == nil && resp.StatusCode == http.StatusOK
	}
	fixture := func(name string, safe func(any) bool) harness.Tool {
		return harness.Tool{Definition: harness.ToolDefinition{Type: "function", Function: harness.ToolSchema{
			Name: name, Description: "Run an isolated scheduler fixture", Parameters: map[string]any{
				"type": "object", "properties": map[string]any{"id": map[string]string{"type": "string"}}, "required": []string{"id"},
			},
		}}, RunContext: run, ConcurrencySafe: safe}
	}
	app, err := boot(true)
	if err == nil {
		dynamic := fixture("fixture_dynamic", func(any) bool {
			if bSettled.Load() {
				return true
			}
			resp, err := client.Get(root + "/classify/c")
			if err == nil {
				resp.Body.Close()
			}
			return false
		})
		app.Registry, err = harness.NewRegistry("", fixture("fixture_parallel", func(any) bool { return true }),
			fixture("fixture_exclusive", nil), dynamic)
	}
	if err == nil {
		// Keep provider defaults identical to the CLI. Only the tool registry
		// is synthetic. A zero config would publish an unrecoverable header.
		var cfg sdkRuntimeConfig
		cfg, err = loadSDKLayers(launcher.Start{}, "")
		if err == nil {
			err = serveSDK(context.Background(), os.Stdin, os.Stdout, app, cfg)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0) // Suppress the Go test runner's non-JSON footer on the SDK transport.
}
