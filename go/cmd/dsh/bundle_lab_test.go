package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// The test binary also launches the real CLI, including any -overlay edits.
func TestShopBundleProcess(t *testing.T) {
	if os.Getenv("DSH_SHOP_BUNDLE_LAB") == "local" {
		os.Exit(cli([]string{"shop", "--json", "--permission-mode", "workspace-write", "--approval-policy", "never", "quote"}))
	}
}

type shopProbe struct {
	mu        sync.Mutex
	operation string
	requests  int
	offered   []string
	outcome   string
}

// The peer deliberately asks for write even when it is not advertised.
// A name missing from the first request alone cannot prove the disk is safe.
func (p *shopProbe) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tools    []struct{ Name string }
		Messages []struct{ Content scriptInput }
	}
	if json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&body) != nil || len(body.Messages) == 0 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.requests++
	if p.requests == 1 {
		for _, tool := range body.Tools {
			switch tool.Name {
			case "read", "read_image", "write", "edit", "apply_patch":
				p.offered = append(p.offered, tool.Name)
			}
		}
		slices.Sort(p.offered)
		input := map[string]any{"file_path": "price.txt"}
		if p.operation == "write" {
			input = map[string]any{"file_path": "receipt.txt", "content": "36"}
		}
		sendScript(w, scriptCall("shop-call", p.operation, input))
		return
	}
	result, ok := body.Messages[len(body.Messages)-1].Content.result("shop-call")
	p.outcome = "unexpected"
	if ok && len(result.Content) > 0 {
		text := result.Content[0].Text
		switch {
		case result.IsError && strings.Contains(text, `unknown tool "write"`):
			p.outcome = "UNKNOWN_TOOL"
		case !result.IsError && p.operation == "read" && strings.Contains(text, "unit=12 count=3"):
			p.outcome = "total=36"
		case !result.IsError && p.operation == "write":
			p.outcome = "written"
		}
	}
	sendScript(w, scriptAnswer(p.outcome))
}

func setupShopProfile(t *testing.T, root, layer, overlay string) (string, string) {
	t.Helper()
	project := filepath.Join(root, "project")
	home := filepath.Join(root, "home")
	profile := filepath.Join(home, "profiles", "shop")
	bundle := filepath.Join(profile, "node_modules", "lesson-price")
	put := func(dir, name, body string) {
		t.Helper()
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	put(project, "price.txt", "unit=12 count=3\n")
	put(profile, "package.json", `{"name":"shop","private":true,"dependencies":{"lesson-price":"1.0.0"},"dsh":{"profile":{"bundles":["@deepseek-ai/dsh-base","@deepseek-ai/dsh-headless","lesson-price"]}}}`)
	put(bundle, "package.json", `{"name":"lesson-price","version":"1.0.0","dsh":{"bundle":{"patch":"rows.yml"}}}`)
	put(bundle, "rows.yml", layer)
	put(profile, "cordis.patch.yml", overlay)
	put(home, "cordis.patch.yml", `- id: session-log-deepseek
  disabled: true
- id: plugin-package-inventory-deepseek
  disabled: true
- id: session-title-llm
  disabled: true
- id: session-telemetry-otel
  disabled: true
- id: otel
  disabled: true
`)
	return project, home
}

func shopEvents(t *testing.T, root, project, home, url string) (status, final string) {
	t.Helper()
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-test.run=^TestShopBundleProcess$")
	cmd.Dir = project
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + root, "DSH_HOME=" + home, "DSH_AGENTS_HOME=" + filepath.Join(root, "agents"),
		"DSH_SHOP_BUNDLE_LAB=local", "DSH_TELEMETRY_DISABLED=1", "DEEPSEEK_API_KEY=synthetic-fixture", "DEEPSEEK_BASE_URL=" + url, "GORACE=atexit_sleep_ms=0"}
	events, err := cmd.Output()
	if err != nil {
		t.Fatalf("单次任务未正常退出，%v", err)
	}
	rows := bufio.NewScanner(bytes.NewReader(events))
	for rows.Scan() {
		var row struct{ Type, Text, Status string }
		if json.Unmarshal(rows.Bytes(), &row) != nil {
			t.Fatal("事件不是完整 JSON")
		}
		switch row.Type {
		case "tool_result":
			status = row.Status
		case "final":
			final = row.Text
		}
	}
	if rows.Err() != nil {
		t.Fatal("未读到完整事件")
	}
	return status, final
}

func TestShopBundleToDisk(t *testing.T) {
	cases := []struct{ name, layer, overlay, call, want, offer string }{
		{"只开放读取", "- id: tool-fs\n  config: {read: true, readImage: false, write: false, edit: false}\n", "[]\n", "read", "total=36", "read"},
		{"配置没有启用插件", "- id: tool-fs\n  disabled: true\n", "- id: tool-fs\n  config: {write: true}\n", "write", "UNKNOWN_TOOL", ""},
		{"显式恢复写入", "- id: tool-fs\n  disabled: true\n  config: {read: false, readImage: false, write: true, edit: false}\n", "- id: tool-fs\n  disabled: false\n", "write", "written", "write"},
		{"空配置回到插件默认", "- id: tool-fs\n  config: {write: false, edit: false}\n", "- id: tool-fs\n  config: {}\n", "write", "written", "apply_patch edit read read_image write"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			project, home := setupShopProfile(t, root, tc.layer, tc.overlay)
			probe := &shopProbe{operation: tc.call}
			server := httptest.NewServer(probe)
			defer server.Close()
			status, final := shopEvents(t, root, project, home, server.URL)
			expectedStatus := "completed"
			if tc.want == "UNKNOWN_TOOL" {
				expectedStatus = "error"
			}
			probe.mu.Lock()
			defer probe.mu.Unlock()
			if status != expectedStatus || final != tc.want || probe.requests != 2 || probe.outcome != tc.want || strings.Join(probe.offered, " ") != tc.offer {
				t.Fatalf("检查请求和结果。文件工具 %v，请求 %d 次，回执 %q，结果一致 %t", probe.offered, probe.requests, status, final == tc.want)
			}
			disk, err := os.ReadFile(filepath.Join(project, "receipt.txt"))
			if tc.want == "written" {
				if err != nil || string(disk) != "36" {
					t.Fatal("应写出金额 36")
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				t.Fatal("不应出现写入结果")
			}
			t.Logf("文件工具 %v → 请求 %s → 回执 %s → 二次请求 %s → 收据存在 %t", probe.offered, tc.call, status, probe.outcome, err == nil)
		})
	}
}
