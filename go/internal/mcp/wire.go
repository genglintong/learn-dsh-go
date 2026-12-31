package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
)

type fields = map[string]any

const (
	currentVersion = "2026-07-28"
	legacyVersion  = "2025-11-25"
	maxFrame       = 16 << 20
)

var errClosed = errors.New("connection closed")
var errInvalid = errors.New("invalid response")
var errExpired = errors.New("MCP session expired")

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return fmt.Sprintf("JSON-RPC error %d: %s", e.Code, e.Message) }

type request struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  fields `json:"params"`
}

type frame struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      int64     `json:"id"`
	Result  fields    `json:"result"`
	Error   *rpcError `json:"error"`
	Method  string    `json:"method"`
}

func (f frame) unpack(id int64) (fields, error) {
	if f.JSONRPC != "2.0" || f.ID != id || ((f.Error == nil) == (f.Result == nil)) {
		return nil, errInvalid
	}
	if f.Error != nil {
		return nil, f.Error
	}
	return f.Result, nil
}

type transport interface {
	exchange(context.Context, request) (fields, error)
	close()
}
type client struct {
	replaced     chan struct{}
	replacement  *generation
	wire         transport
	next         atomic.Int64
	changed      chan struct{}
	closed       chan struct{}
	modern       bool
	capabilities fields
	instructions string
}

func (c *client) notify(method string) {
	if method == "notifications/tools/list_changed" {
		select {
		case c.changed <- struct{}{}:
		default:
		}
	}
}
func (c *client) call(ctx context.Context, method string, p fields) (fields, error) {
	if p == nil {
		p = fields{}
	}
	if _, http := c.wire.(*httpWire); c.modern && http {
		p["_meta"] = metadata()
	}
	out, err := c.wire.exchange(ctx, request{"2.0", c.next.Add(1), method, p})
	if err == nil && c.modern {
		if out["resultType"] != "complete" {
			return nil, errInvalid
		}
		if method != "tools/call" {
			ttl, ok := out["ttlMs"].(float64)
			if !ok || ttl < 0 || float64(int64(ttl)) != ttl || (out["cacheScope"] != "public" && out["cacheScope"] != "private") {
				return nil, errInvalid
			}
		}
		delete(out, "resultType")
	}
	return out, err
}
func product() fields { return fields{"name": "dsh-mcp-client", "version": "0.0.1"} }
func metadata() fields {
	return fields{"io.modelcontextprotocol/protocolVersion": currentVersion, "io.modelcontextprotocol/clientInfo": product(), "io.modelcontextprotocol/clientCapabilities": fields{}}
}

// Negotiate before listing tools. A new protocol probe must not be
// mistaken for an initialized legacy session.
func (c *client) initialize(ctx context.Context, cfg Config) error {
	result, err := c.call(ctx, "server/discover", fields{"_meta": metadata()})
	if err == nil {
		c.modern = false
		if versions, ok := result["supportedVersions"].([]any); ok {
			c.modern = false
			for _, v := range versions {
				if v == currentVersion {
					c.modern = true
				}
			}
		}
	} else if !errors.As(err, new(*rpcError)) && !errors.Is(err, errUnsupported) {
		return err
	}
	if !c.modern {
		result, err = c.call(ctx, "initialize", fields{"protocolVersion": legacyVersion, "clientInfo": product(), "capabilities": fields{}})
		if err != nil {
			return err
		}
		version, _ := result["protocolVersion"].(string)
		switch version {
		case legacyVersion, "2025-06-18", "2025-03-26", "2024-11-05":
		default:
			return errInvalid
		}
		if httpWire, ok := c.wire.(*httpWire); ok {
			httpWire.version = version
		}
		if _, err = c.wire.exchange(ctx, request{"2.0", 0, "notifications/initialized", fields{}}); err != nil {
			return err
		}
	} else if h, ok := c.wire.(*httpWire); ok {
		h.version = currentVersion
	}
	c.capabilities, _ = result["capabilities"].(fields)
	c.instructions, _ = result["instructions"].(string)
	c.instructions = strings.TrimRight(c.instructions, " \r\n\t")
	if c.instructions != "" {
		c.instructions = "### MCP server: " + cfg.Name + "\n\n" + c.instructions
	}
	if c.capabilities == nil || len(c.instructions) > cfg.MaxInstructions {
		return errInvalid
	}
	return nil
}

func (c *client) pages(ctx context.Context, method, key string, params fields) (fields, error) {
	var previous []any
	all := []any{}
	var first fields
	for i := 0; i < 64; i++ {
		page, err := c.call(ctx, method, params)
		if err != nil {
			return nil, err
		}
		rows, ok := page[key].([]any)
		if !ok {
			return nil, errInvalid
		}
		if first == nil {
			first = page
		}
		next, more := page["nextCursor"].(string)
		// A server ignoring the cursor may return the same page forever.
		// A repeated cursor with new data must not drop those new rows.
		repeated := i > 0 && more && next == params["cursor"] && reflect.DeepEqual(previous, rows)
		if !repeated {
			all = append(all, rows...)
		}
		if repeated || !more {
			delete(first, "nextCursor")
			first[key] = all
			return first, nil
		}
		previous = rows
		params = fields{"cursor": next}
	}
	return nil, errors.New("LIST_PAGINATION_EXCEEDED: " + method + ": exceeded listMaxPages (64); server pagination did not terminate")
}

func decode(data []byte) (frame, error) {
	var f frame
	if json.Unmarshal(data, &f) != nil || f.JSONRPC != "2.0" {
		return frame{}, errInvalid
	}
	return f, nil
}
