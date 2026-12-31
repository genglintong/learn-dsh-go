package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"dsh-lesson/harness"
	"dsh-lesson/internal/toolinput"
	"dsh-lesson/internal/wiretext"
)

type remoteTool struct {
	raw, public, description string
	schema                   fields
	check                    validator
	badSchema                bool
}
type generation struct {
	*client
	tools map[string]remoteTool
}
type server struct {
	cfg    Config
	mu     sync.RWMutex
	active *generation
	loaded map[string]map[string]bool
}
type Host struct {
	resources bool
	servers   []*server
	cancel    context.CancelFunc
	workers   sync.WaitGroup
}

func Open(ctx context.Context, configs []Config, resources bool) *Host {
	if len(configs) == 0 {
		return nil
	}
	life, cancel := context.WithCancel(ctx)
	host := &Host{cancel: cancel, resources: resources}
	var initial []chan struct{}
	for _, cfg := range configs {
		s := &server{cfg: cfg, loaded: map[string]map[string]bool{}}
		host.servers = append(host.servers, s)
		ready := make(chan struct{})
		host.workers.Go(func() { s.serve(life, ready) })
		// All connections start independently. Wait for the first attempt
		// only; retries must not prevent unrelated sessions from starting.
		initial = append(initial, ready)
	}
	for _, ready := range initial {
		<-ready
	}

	slices.SortFunc(host.servers, func(a, b *server) int { return strings.Compare(a.cfg.Name, b.cfg.Name) })
	return host
}

// RequiredReady checks servers that make successful activation conditional
// on the initial handshake. Ordinary optional servers may still reconnect.
func (h *Host) RequiredReady() bool {
	if h != nil {
		for _, s := range h.servers {
			if s.cfg.Fail && s.snapshot() == nil {
				return false
			}
		}
	}
	return true
}

func (h *Host) Close() {
	if h != nil {
		h.cancel()
		h.workers.Wait()
	}
}
func (h *Host) Forget(agent string) {
	if h == nil {
		return
	}
	for _, s := range h.servers {
		s.mu.Lock()
		delete(s.loaded, agent)
		s.mu.Unlock()
	}
}
func (s *server) publish(g *generation) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Losing the connection is different from publishing a list that
	// deliberately omits a tool. Only a complete list can retire names.
	if g != nil {
		for _, loaded := range s.loaded {
			for raw := range loaded {
				if _, offered := g.tools[raw]; !offered {
					delete(loaded, raw)
				}
			}
		}
	}
	s.active = g
}
func (s *server) snapshot() *generation { s.mu.RLock(); defer s.mu.RUnlock(); return s.active }

func (s *server) connect(ctx context.Context) (*generation, error) {
	ctx, stop := context.WithTimeout(ctx, ms(s.cfg.Startup))
	defer stop()
	c := &client{replaced: make(chan struct{}), closed: make(chan struct{}), changed: make(chan struct{}, 1)}
	if s.cfg.Transport == "stdio" {
		var err error
		c.wire, err = startChild(c, s.cfg)
		if err != nil {
			return nil, err
		}
	} else {
		c.wire = startHTTP(c, s.cfg)
	}
	err := c.initialize(ctx, s.cfg)
	if err == nil {
		var g *generation
		g, err = s.discover(ctx, c)
		if err == nil {
			return g, nil
		}
	}
	c.wire.close()
	return nil, err
}

// serve is the sole publisher. Readers see a complete, immutable snapshot.
// A failed refresh cannot replace a working list with a partial one.
func (s *server) serve(ctx context.Context, ready chan struct{}) {
	policy := s.cfg.Retry
	delay, attempts := policy.Initial, 0
	var previous *client
	defer func() {
		if previous != nil {
			close(previous.replaced)
		}
	}()
	for {
		g, err := s.connect(ctx)
		if err == nil {
			s.publish(g)
		}
		if previous != nil {
			previous.replacement = g
			close(previous.replaced)
			previous = nil
		}
		if ready != nil {
			close(ready)
			ready = nil
		}
		if err == nil {
			since := time.Now()
			s.watch(ctx, g.client)
			previous = g.client
			s.publish(nil)
			g.wire.close()
			if time.Since(since) >= ms(policy.Max) {
				attempts = 0
				delay = policy.Initial
			}
		}
		if ctx.Err() != nil || !policy.Enabled || attempts >= policy.Attempts {
			return
		}
		attempts++
		select {
		case <-ctx.Done():
			return
		case <-time.After(ms(delay)):
		}
		delay = min(delay*2, policy.Max)
	}
}
func (s *server) watch(ctx context.Context, c *client) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.closed:
			return
		case <-c.changed:
			refresh, stop := context.WithTimeout(ctx, ms(s.cfg.Timeout))
			g, err := s.discover(refresh, c)
			stop()
			if errors.Is(err, errExpired) {
				return
			}
			if err == nil {
				s.publish(g)
			}
		}
	}
}

// PublicName mirrors the original 64-character tool namespace. The suffix
// distinguishes raw names that collapse to the same safe prefix.
func PublicName(server, raw string) string {
	joined := "mcp__" + server + "__" + raw
	if len(joined) <= 64 && fieldName.MatchString(joined) {
		return joined
	}
	var clean strings.Builder
	for _, r := range utf16.Encode([]rune(joined)) {
		if clean.Len() == 51 {
			break
		}
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			clean.WriteByte(byte(r))
		} else {
			clean.WriteByte('_')
		}
	}
	hash := sha256.Sum256([]byte(server + "\x00" + raw))
	return clean.String() + "_" + hex.EncodeToString(hash[:6])
}
func (s *server) discover(ctx context.Context, c *client) (*generation, error) {
	g := &generation{client: c, tools: map[string]remoteTool{}}
	if c.capabilities["tools"] == nil {
		return g, nil
	}
	page, err := c.pages(ctx, "tools/list", "tools", nil)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, row := range page["tools"].([]any) {
		obj, _ := row.(fields)
		name, _ := obj["name"].(string)
		input, _ := obj["inputSchema"].(fields)
		if name == "" || input["type"] != "object" {
			return nil, errInvalid
		}
		public := PublicName(s.cfg.Name, name)
		if seen[public] {
			return nil, errInvalid
		}
		seen[public] = true
		if name == "load_tools" && s.cfg.Loading == "on-demand" {
			continue
		}
		desc, _ := obj["description"].(string)
		check, err := outputCheck(obj["outputSchema"])
		g.tools[name] = remoteTool{name, public, desc, input, check, err != nil}
	}
	return g, nil
}

func (h *Host) Tools(agent string) []harness.Tool {
	if h == nil {
		return nil
	}
	var out []harness.Tool
	active := map[string]*server{}
	for _, s := range h.servers {
		s.mu.RLock()
		if g := s.active; g != nil {
			active[s.cfg.Name] = s
			lazy := s.cfg.Loading == "on-demand"
			if lazy {
				out = append(out, s.loader(agent))
			}
			for _, t := range g.tools {
				if !lazy || s.loaded[agent][t.raw] {
					out = append(out, s.tool(agent, g, t))
				}
			}
		}
		s.mu.RUnlock()
	}
	if h.resources && len(active) > 0 {
		for _, spec := range Specs {
			out = append(out, spec.Tool(func(ctx context.Context, input fields) harness.ToolOutput {
				name := input["server"].(string)
				s := active[name]
				if s == nil {
					return toolinput.Invalid(`server: MCP resource server "` + name + `" is unavailable in this agent's scope`)
				}
				return s.resource(ctx, spec.Name, input)
			}))
		}
	}
	return out
}

func (s *server) resource(ctx context.Context, name string, input fields) harness.ToolOutput {
	g := s.snapshot()
	if g == nil {
		return failure("MCP_SERVER_UNAVAILABLE", "MCP server disconnected")
	}
	ctx, stop := context.WithTimeout(ctx, ms(s.cfg.Timeout))
	defer stop()
	method, key := "resources/list", "resources"
	var result fields
	var err error
	if name == "read_mcp_resource" {
		method = "resources/read"
		result, err = g.call(ctx, method, fields{"uri": input["uri"]})
		if _, ok := result["contents"].([]any); err == nil && !ok {
			err = errInvalid
		}
	} else {
		if name == "list_mcp_resource_templates" {
			method, key = "resources/templates/list", "resourceTemplates"
		}
		p := fields{}
		if cursor, ok := input["cursor"]; ok {
			p["cursor"] = cursor
		}
		result = fields{key: []any{}}
		if g.capabilities["resources"] != nil {
			result, err = g.pages(ctx, method, key, p)
		}
	}
	if err != nil {
		if errors.Is(err, errExpired) {
			g.wire.close()
		}
		return s.problem(method, err)
	}
	return harness.ToolOutput{Text: Render(s.cfg.Name, result)}
}

// retryTarget is used only after a definite refusal. Waiting for the
// immediately following generation bounds this to at most one resend.
func retryTarget(ctx context.Context, old *client, raw string) (*generation, remoteTool, bool) {
	select {
	case <-ctx.Done():
		return nil, remoteTool{}, false
	case <-old.replaced:
		next := old.replacement
		if next == nil || ctx.Err() != nil {
			return nil, remoteTool{}, false
		}
		t, ok := next.tools[raw]
		if !ok {
			return nil, remoteTool{}, false
		}
		return next, t, true
	}
}

func (s *server) tool(agent string, g *generation, t remoteTool) harness.Tool {
	return harness.Tool{
		Definition: harness.ToolDefinition{Type: "function", Function: harness.ToolSchema{
			Name: t.public, Description: t.description, Parameters: t.schema,
		}},
		Current: func() bool {
			s.mu.RLock()
			defer s.mu.RUnlock()
			return s.active == g && (s.cfg.Loading != "on-demand" || s.loaded[agent][t.raw])
		},
		RunContent: func(ctx context.Context, in fields) harness.ToolOutput {
			return s.send(ctx, g, t, in, true)
		},
	}
}

func (s *server) send(parent context.Context, g *generation, t remoteTool, in fields, canRetry bool) harness.ToolOutput {
	if t.badSchema {
		return t.invalid("its output schema cannot be compiled")
	}
	ctx, stop := context.WithTimeout(parent, ms(s.cfg.Timeout))
	result, err := g.call(ctx, "tools/call", fields{"name": t.raw, "arguments": in})
	stop()
	if errors.Is(err, errExpired) {
		g.wire.close()
		if canRetry {
			wait, cancel := context.WithTimeout(parent, ms(s.cfg.Timeout))
			defer cancel()
			if next, tool, ok := retryTarget(wait, g.client, t.raw); ok {
				return s.send(parent, next, tool, in, false)
			}
		}
	}
	if err != nil {
		return s.problem(`tool "`+t.raw+`"`, err)
	}
	out := t.project(result)
	if out.Code != "" {
		out.Text = s.cfg.clean(out.Text)
	}
	return out
}

func (h *Host) Sections() map[string]string {
	if h == nil {
		return nil
	}
	out := map[string]string{}
	names := []string{}
	for _, s := range h.servers {
		g := s.snapshot()
		if g == nil {
			continue
		}
		name := s.cfg.Name
		names = append(names, name)
		if instructions := g.instructions; instructions != "" {
			out["mcp:"+name] = instructions
		}
		if s.cfg.Loading == "on-demand" && len(g.tools) > 0 {
			out["mcp:"+name+":tools"] = s.catalog(g.tools)
		}
	}
	if h.resources && len(names) > 0 {
		out["mcp-resource-servers"] = "## MCP resource servers\n\nUse list_mcp_resources, list_mcp_resource_templates, or read_mcp_resource with one of these names as the server argument: " + wiretext.JSON(names) + "."
	}
	return out
}
