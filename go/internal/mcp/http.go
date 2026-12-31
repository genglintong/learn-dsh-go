package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
)

var errUnsupported = errors.New("discovery unsupported")

// HTTP session state never enters an agent's history, tool input or diagnostics.
type httpWire struct {
	cfg              Config
	http             *http.Client
	client           *client
	version, session string
	stop             sync.Once
}

func startHTTP(c *client, cfg Config) transport {
	return &httpWire{cfg: cfg, client: c, http: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{MaxConnsPerHost: 16}}}
}
func (h *httpWire) exchange(ctx context.Context, msg request) (fields, error) {
	data, err := json.Marshal(msg)
	if err != nil {
		return nil, errInvalid
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.cfg.URL, bytes.NewReader(data))
	if err != nil {
		return nil, errInvalid
	}
	for k, v := range h.cfg.Headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if h.session != "" {
		req.Header.Set("Mcp-Session-Id", h.session)
	}
	if h.version != "" {
		req.Header.Set("Mcp-Protocol-Version", h.version)
	}
	if msg.Method == "server/discover" || h.version == currentVersion {
		req.Header.Set("Mcp-Protocol-Version", currentVersion)
		req.Header.Set("Mcp-Method", msg.Method)
		if uri, ok := msg.Params["uri"].(string); ok {
			req.Header.Set("Mcp-Name", uri)
		}
		if name, ok := msg.Params["name"].(string); ok {
			req.Header.Set("Mcp-Name", name)
		}
	}
	resp, err := h.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errClosed
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if msg.Method == "server/discover" && (resp.StatusCode == 400 || resp.StatusCode == 404 || resp.StatusCode == 405) {
			return nil, errUnsupported
		}
		if h.session != "" {
			if resp.StatusCode == 404 {
				return nil, errExpired
			}
			if resp.StatusCode == 400 {
				body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
				reason := strings.ToLower(string(body))
				if strings.Contains(reason, "session") || strings.Contains(reason, "not initialized") {
					return nil, errExpired
				}
			}
		}
		return nil, errors.New("HTTP request failed: " + http.StatusText(resp.StatusCode))
	}
	if msg.Method == "initialize" {
		h.session = resp.Header.Get("Mcp-Session-Id")
	}
	if msg.ID == 0 {
		return nil, nil
	}
	if strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		return h.events(resp.Body, msg.ID)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFrame+1))
	if err != nil || len(body) > maxFrame {
		return nil, errInvalid
	}
	f, err := decode(body)
	if err != nil {
		return nil, err
	}
	return f.unpack(msg.ID)
}

func (h *httpWire) events(body io.Reader, id int64) (fields, error) {
	lines := bufio.NewScanner(body)
	lines.Buffer(make([]byte, 4096), maxFrame)
	var data strings.Builder
	for lines.Scan() {
		line := lines.Text()
		if line == "" {
			if data.Len() == 0 {
				continue
			}
			f, err := decode([]byte(data.String()))
			data.Reset()
			if err != nil {
				return nil, err
			}
			if f.Method != "" {
				h.client.notify(f.Method)
				continue
			}
			if f.ID == id {
				return f.unpack(id)
			}
		} else if raw, ok := strings.CutPrefix(line, "data:"); ok {
			if data.Len()+len(raw) > maxFrame {
				return nil, errInvalid
			}
			data.WriteString(strings.TrimPrefix(raw, " "))
			data.WriteByte('\n')
		}
	}
	return nil, errClosed
}
func (h *httpWire) close() {
	h.stop.Do(func() {
		defer close(h.client.closed)
		defer h.http.CloseIdleConnections()
		if h.session == "" {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), ms(h.cfg.Close))
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodDelete, h.cfg.URL, nil)
		if err != nil {
			return
		}
		for k, v := range h.cfg.Headers {
			req.Header.Set(k, v)
		}
		req.Header.Set("Mcp-Session-Id", h.session)
		req.Header.Set("Mcp-Protocol-Version", h.version)
		if resp, err := h.http.Do(req); err == nil {
			resp.Body.Close()
		}
	})
}
