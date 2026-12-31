// Package acp translates automation requests to live, persisted agents. The
// transport owns the activation set. Each agent owns its model and workspace.
package acp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"dsh-lesson/internal/mcp"
	"dsh-lesson/internal/wiretext"
)

type Fields = map[string]any

type Config struct {
	Provider, Model string
	PageSize        int
	Images          bool
}

func Default() Config {
	return Config{Provider: "deepseek-official", Model: "deepseek-v4-flash", PageSize: 100}
}

type Header struct {
	ID      string `json:"id"`
	CWD     string `json:"cwd"`
	Created int64  `json:"createdAt"`
	Origin  string `json:"origin"`
}

type Activation struct {
	ID, CWD    string
	Resume     bool
	Servers    []mcp.Config
	Notify     func(Fields) error
	Permission func(context.Context, string) string
}

// A live session outlives a single prompt. Close must release the write lease
// before a subsequent session/resume for the same id can succeed.
type Session interface {
	Options() []Fields
	Select(string, string) error
	Prompt(context.Context, []Block) (string, error)
	Close() error
}
type Host struct {
	Config
	Headers  func() ([]Header, error)
	Activate func(context.Context, Activation) (Session, error)
}

type wireError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *wireError) Error() string { return e.Message }
func Invalid(s string) error {
	if s != "" {
		s = ": " + s
	}
	return &wireError{-32602, "Invalid params" + s}
}
func Internal(s string) error {
	if s != "" {
		s = ": " + s
	}
	return &wireError{-32603, "Internal error" + s}
}
func responseError(e error) *wireError {
	var rpc *wireError
	if errors.As(e, &rpc) {
		return rpc
	}
	return &wireError{-32603, "Internal error"}
}

func (c Config) Capabilities() Fields {
	return Fields{"protocolVersion": 1, "agentInfo": Fields{"name": "deepseek-harness-acp", "version": "0.0.1"}, "authMethods": []any{},
		"agentCapabilities": Fields{"mcpCapabilities": Fields{"http": true}, "promptCapabilities": Fields{"image": c.Images, "audio": false, "embeddedContext": false}, "sessionCapabilities": Fields{"close": Fields{}, "list": Fields{}, "resume": Fields{}}}}
}

// Compare both physical names when possible. Missing paths get the same
// lexical fallback on both sides, never one real path and one stale alias.
func SameDirectory(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	x, e := filepath.EvalSymlinks(a)
	y, f := filepath.EvalSymlinks(b)
	if e == nil && f == nil {
		return x == y
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func cursor(h Header) string {
	return base64.RawURLEncoding.EncodeToString([]byte(wiretext.JSON([]any{h.Created, h.ID})))
}

func decodeCursor(s string) (Header, error) {
	var parts []json.RawMessage
	var h Header
	data, e := base64.RawURLEncoding.Strict().DecodeString(s)
	if e != nil || json.Unmarshal(data, &parts) != nil || len(parts) != 2 || json.Unmarshal(parts[0], &h.Created) != nil || h.Created < 0 || h.Created > 1<<53-1 || json.Unmarshal(parts[1], &h.ID) != nil || h.ID == "" || s != cursor(h) {
		return h, Invalid("session/list cursor is invalid")
	}
	return h, nil
}
func order(a, b Header) int {
	switch {
	case a.Created > b.Created:
		return -1
	case a.Created < b.Created:
		return 1
	}
	return strings.Compare(a.ID, b.ID)
}
func (s *server) list(p Fields) (Fields, error) {
	dir, _ := p["cwd"].(string)
	if p["cwd"] != nil {
		if _, ok := p["cwd"].(string); !ok {
			return nil, Invalid("")
		}
		if !filepath.IsAbs(dir) {
			return nil, Invalid("cwd must be an absolute path: " + dir)
		}
	}
	var after Header
	if p["cursor"] != nil {
		t, ok := p["cursor"].(string)
		if !ok {
			return nil, Invalid("")
		}
		key, err := decodeCursor(t)
		if err != nil {
			return nil, err
		}
		after = key
	}
	entries, err := s.host.Headers()
	if err != nil {
		return nil, err
	}
	out := make([]Fields, 0)
	slices.SortFunc(entries, order)
	var last Header
	for _, h := range entries {
		if h.ID == "" || h.Origin == "subagent" || !filepath.IsAbs(h.CWD) || s.live[h.ID] != nil || dir != "" && !SameDirectory(h.CWD, dir) || after.ID != "" && order(h, after) <= 0 {
			continue
		}
		if len(out) == s.host.PageSize {
			return Fields{"sessions": out, "nextCursor": cursor(last)}, nil
		}
		out = append(out, Fields{"sessionId": h.ID, "cwd": h.CWD})
		last = h
	}
	return Fields{"sessions": out}, nil
}

type Block struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
	Data     string `json:"data,omitempty"`
}

// Content is a pure first pass. No attachment can escape an invalid batch.
func Content(prompt any, images bool) ([]Block, error) {
	rows, ok := prompt.([]any)
	if !ok {
		return nil, Invalid("")
	}
	var blocks []Block
	var text strings.Builder
	nonempty := false
	flush := func() {
		if text.Len() > 0 {
			v := text.String()
			blocks = append(blocks, Block{Type: "text", Text: v})
			text.Reset()
			if strings.TrimSpace(v) != "" {
				nonempty = true
			}
		}
	}
	for _, row := range rows {
		b, ok := row.(Fields)
		if !ok {
			return nil, Invalid("")
		}
		switch b["type"] {
		case "text":
			v, ok := b["text"].(string)
			if !ok {
				return nil, Invalid("")
			}
			text.WriteString(v)
		case "resource_link":
			name, a := b["name"].(string)
			uri, c := b["uri"].(string)
			if !a || !c {
				return nil, Invalid("")
			}
			fmt.Fprintf(&text, "\n[resource_link name=%s uri=%s]\n", wiretext.JSON(name), wiretext.JSON(uri))
		case "image":
			data, a := b["data"].(string)
			mime, c := b["mimeType"].(string)
			if !a || !c {
				return nil, Invalid("")
			}
			if !images {
				return nil, Invalid("inline image prompts were not advertised by this connection")
			}
			switch mime {
			case "image/png", "image/jpeg", "image/webp", "image/gif":
			default:
				return nil, Invalid("image mimeType must be image/png, image/jpeg, image/webp, or image/gif")
			}
			bytes, e := base64.StdEncoding.Strict().DecodeString(data)
			if e != nil || base64.StdEncoding.EncodeToString(bytes) != data {
				return nil, Invalid("image data must be canonical base64")
			}
			flush()
			blocks = append(blocks, Block{Type: "image", MimeType: mime, Data: data})
			nonempty = true
		case "audio":
			return nil, Invalid("audio prompt content is not supported")
		case "resource":
			return nil, Invalid("embedded resource prompt content is not supported")
		default:
			return nil, Invalid("")
		}
	}
	flush()
	if !nonempty {
		return nil, Invalid("empty prompt")
	}
	return blocks, nil
}

// Apply only fields owned by this application. The course does not accept a
// wire-supplied transport object or an embedded script as a configuration.
func (c *Config) Apply(fields Fields) error {
	for k, v := range fields {
		switch k {
		case "provider", "model":
			t, ok := v.(string)
			if !ok || strings.TrimSpace(t) == "" {
				return errors.New("invalid ACP route")
			}
			if k == "provider" {
				c.Provider = t
			} else {
				c.Model = t
			}
		case "sessionListPageSize":
			raw, _ := json.Marshal(v)
			if json.Unmarshal(raw, &c.PageSize) != nil || c.PageSize < 1 || int64(c.PageSize) > 1<<53-1 {
				return errors.New("invalid ACP page size")
			}
		default:
			return errors.New("invalid ACP setting")
		}
	}
	return nil
}
