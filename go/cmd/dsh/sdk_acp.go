package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"slices"

	"dsh-lesson/harness"
	"dsh-lesson/internal/acp"
	"dsh-lesson/internal/profile"
)

// The CLI owns the connection. Each activation owns one runtime with its own
// CWD, tool bindings, writer, and lifetime. A prompt owns none of these.
func serveACP(ctx context.Context, in io.Reader, out io.Writer, app harness.App, cfg sdkRuntimeConfig) error {
	if cfg.acp.Provider == "deepseek-official" {
		for _, m := range cfg.deepSeek.options.Models {
			if m.ID == cfg.acp.Model {
				cfg.acp.Images = slices.Contains(m.InputModalities, "image")
				break
			}
		}
	}
	storage, e := cfg.sessions.resolve()
	if e != nil {
		return e
	}
	return acp.Serve(ctx, in, out, acp.Host{Config: cfg.acp, Headers: storage.headers, Activate: func(parent context.Context, a acp.Activation) (acp.Session, error) {
		return activateACP(parent, app, cfg, a)
	}})
}

type acpAgent struct {
	session *sdkSession
	stop    context.CancelFunc
	stopped <-chan error
	notify  func(acp.Fields) error
	// These fields are updated only while holding session.mu.
	meter  sdkContextBreakdownProjection
	reason string
	failed bool
}

func activateACP(parent context.Context, app harness.App, cfg sdkRuntimeConfig, a acp.Activation) (acp.Session, error) {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan error, 1)
	ready := make(chan *acpAgent, 1)
	cfg.mcp = append(slices.Clone(cfg.mcp), a.Servers...)
	go func() {
		done <- runSDKRuntime(ctx, nil, io.Discard, app, cfg, func(r *sdkRuntime) error {
			if !r.mcp.RequiredReady() {
				return acp.Internal("could not start session MCP servers")
			}
			init, _ := json.Marshal(acp.Fields{"cwd": a.CWD, "provider": cfg.acp.Provider, "model": cfg.acp.Model, "approvalRequests": true})
			if err := r.initialize(init); err != nil {
				return err
			}
			r.acpPermission = a.Permission
			r.beforeRestore = func(log *sdkTimeline, _ []sdkEventRow) error {
				if !log.native || !acp.SameDirectory(log.origin, a.CWD) {
					return acp.Invalid("session cwd does not match: " + a.CWD)
				}
				return nil
			}
			s, err := r.openSession(a.ID, a.Resume, "")
			if err != nil {
				return err
			}
			if err = s.wait(ctx); err != nil {
				return err
			}
			agent := &acpAgent{session: s, stop: cancel, stopped: done, notify: a.Notify}
			if err = agent.attach(); err != nil {
				return err
			}
			ready <- agent
			<-ctx.Done()
			return nil
		})
	}()
	select {
	case live := <-ready:
		return live, nil
	case e := <-done:
		cancel()
		return nil, e
	}
}

func (a *acpAgent) attach() error {
	s := a.session
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.timeline.flushBlank(); err != nil {
		return err
	}
	rows, e := s.timeline.read()
	if e != nil {
		return e
	}
	for _, row := range rows {
		for _, event := range row.events() {
			if err := a.meter.apply(event); err != nil {
				return err
			}
		}
	}
	s.observe = a.observe
	return nil
}

func (a *acpAgent) Close() error {
	a.stop()
	return <-a.stopped
}

func (a *acpAgent) selected() profile.Selection {
	s := a.session
	s.mu.Lock()
	defer s.mu.Unlock()
	fact := s.requests.currentSelection()
	if fact.Provider == "" {
		route := s.activeContext()
		return profile.Selection{Provider: route.Provider, Model: route.Model, ReasoningEffort: s.controls.ReasoningEffort}
	}
	return profile.Selection{Provider: fact.Provider, Model: fact.Model, ReasoningEffort: fact.ReasoningEffort}
}
func (a *acpAgent) Options() []acp.Fields {
	current := a.selected()
	owner := a.session.routeOwner()
	models, _ := owner.publicModels()
	return acp.Options(current, models, owner.offOnly())
}
func (a *acpAgent) Select(key, value string) error {
	current := a.selected()
	owner := a.session.routeOwner()
	var models []acp.Fields
	if key == "model" {
		models, _ = owner.publicModels()
	}
	selection, err := acp.Select(current, models, owner.offOnly(), key, value)
	if err != nil {
		return err
	}
	s := a.session
	choice, err := s.runtime.makeChoice(selection, false)
	if err != nil {
		return acp.Invalid("unknown model option: " + value)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.installChoiceLocked(selection, choice)
}
func (a *acpAgent) Prompt(ctx context.Context, blocks []acp.Block) (string, error) {
	s := a.session
	r := s.runtime
	raw := make([]json.RawMessage, 0, len(blocks))
	for _, b := range blocks {
		data, _ := json.Marshal(b)
		raw = append(raw, data)
	}
	parsed, text, e := parseSDKInput(raw, false)
	if e != nil {
		return "", acp.Invalid("invalid prompt")
	}
	input, e := publishSDKInput(r.images, parsed, r.imageLimits)
	if e != nil {
		return "", acp.Invalid("invalid image")
	}
	s.mu.Lock()
	a.failed, a.reason = false, "end_turn"
	s.promptContext = ctx
	s.mu.Unlock()
	// Even after cancellation, wait for the current writer to finish the
	// turn/end boundary before allowing another prompt on this session.
	e = s.admitPrompt(json.RawMessage("1"), "session/prompt", "", text, input)
	if e == nil {
		e = s.wait(r.ctx)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.promptContext = nil
	if ctx.Err() != nil {
		return "cancelled", nil
	}
	if e != nil || a.failed {
		return "", acp.Internal("turn failed")
	}
	return a.reason, nil
}

// UserBlock keeps extra fields opaque on all non-user block types.
// Decode the editor-visible subset of assistant output separately so that
// reasoning text is preserved without forwarding its provider signature.
type acpOutputBlock struct {
	Type       string            `json:"type"`
	Text       string            `json:"text"`
	Attachment *harness.ImageRef `json:"attachment"`
}

func (a *acpAgent) block(b acpOutputBlock) acp.Fields {
	switch b.Type {
	case "text", "reasoning":
		if b.Text != "" {
			return acp.Fields{"type": "text", "text": b.Text}
		}
	case "image":
		if b.Attachment != nil {
			if bin, err := a.session.runtime.images.Read(*b.Attachment); err == nil {
				return acp.Fields{"type": "image", "mimeType": b.Attachment.MediaType, "data": base64.StdEncoding.EncodeToString(bin)}
			}
		}
	}
	return nil
}

func (a *acpAgent) observe(id string, event sdkEvent) error {
	if id != a.session.id {
		return nil
	}
	if err := a.meter.apply(event); err != nil {
		return err
	}
	switch event.Type {
	case "assistant/message", "tool/result":
		var data struct {
			Message struct {
				ID, ToolCallID string
				IsError        bool
				Content        []acpOutputBlock
			}
			Usage json.RawMessage
		}
		if e := json.Unmarshal(event.Data, &data); e != nil {
			return e
		}
		m := data.Message
		body := []acp.Fields{}
		for _, b := range m.Content {
			content := a.block(b)
			if content == nil {
				continue
			}
			if event.Type == "tool/result" {
				body = append(body, acp.Fields{"type": "content", "content": content})
				continue
			}
			kind := "agent_message_chunk"
			if b.Type == "reasoning" {
				kind = "agent_thought_chunk"
			}
			if e := a.notify(acp.Fields{"sessionUpdate": kind, "messageId": m.ID, "content": content}); e != nil {
				return e
			}
		}
		if event.Type == "tool/result" {
			status := "completed"
			if m.IsError {
				status = "failed"
			}
			return a.notify(acp.Fields{"sessionUpdate": "tool_call_update", "toolCallId": m.ToolCallID, "status": status, "content": body})
		}
		if data.Usage != nil && a.session.activeContext().ContextWindow > 0 {
			v := a.meter.view()
			return a.notify(acp.Fields{"sessionUpdate": "usage_update", "size": a.session.activeContext().ContextWindow, "used": v.SystemTokens + v.ToolsTokens + v.MessageTokens})
		}
	case "tool/call":
		var call struct{ CallID, Name, Arguments string }
		if e := json.Unmarshal(event.Data, &call); e != nil {
			return e
		}
		var input any
		if json.Unmarshal([]byte(call.Arguments), &input) != nil {
			input = call.Arguments
		}
		return a.notify(acp.Fields{"sessionUpdate": "tool_call", "toolCallId": call.CallID, "title": call.Name, "kind": "other", "status": "in_progress", "rawInput": input})
	case "turn/end":
		var end struct{ Reason struct{ Kind string } }
		if e := json.Unmarshal(event.Data, &end); e != nil {
			return e
		}
		if end.Reason.Kind == "max-tokens" {
			a.reason = "max_tokens"
		}
		if end.Reason.Kind == "error" {
			a.failed = true
		}
	case "agent/error":
		a.failed = true
	}
	return nil
}
