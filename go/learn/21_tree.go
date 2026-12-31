package learn

import (
	"encoding/json"
	"errors"
)

var (
	ErrTreeIncomplete = errors.New("missing turn, child result or parent delivery")
	ErrTreeMismatch   = errors.New("unexpected child identity or outcome")
	ErrTreeFailed     = errors.New("at least one turn did not complete")
)

type childProgress struct {
	terminal string // from subagent.finished
	notice   string // from a parent user/message
}

// TreeProof observes one new root and its direct children, from before the
// first prompt until the session/wait reply. Its one owner is Client.Call.
type TreeProof struct {
	Root     string
	Turns    int
	Idle     bool
	Failed   bool
	children map[string]childProgress
}

type treeParams struct {
	SessionID, ParentSessionID, ChildSessionID string
	Status, StopReason                         string
	Event                                      struct {
		Type string
		// request/header has a string reason. turn/end has an object.
		Data json.RawMessage
	}
}

// Observe joins two facts from different notifications. In particular,
// a parent turn can end while the provider is still working on a child.
func (p *TreeProof) Observe(method string, raw json.RawMessage) error {
	var f treeParams
	if p.Root == "" || json.Unmarshal(raw, &f) != nil {
		return ErrTreeMismatch
	}
	if method == "subagent.started" || method == "subagent.finished" {
		if f.ParentSessionID != p.Root {
			return nil
		}
		id := f.ChildSessionID
		if id == "" || id == p.Root {
			return ErrTreeMismatch
		}
		child, known := p.children[id]
		if method == "subagent.started" {
			if known {
				return ErrTreeMismatch
			}
			if p.children == nil {
				p.children = make(map[string]childProgress)
			}
			p.children[id] = childProgress{}
			return nil
		}
		if !known || child.terminal != "" || f.StopReason == "" || (f.Status != "ok" && f.Status != "error") {
			return ErrTreeMismatch
		}
		child.terminal = f.StopReason
		p.children[id] = child
		p.Failed = p.Failed || f.Status != "ok" || f.StopReason != "completed"
		return nil
	}
	if f.SessionID != p.Root {
		return nil
	}
	if method == "session.status" {
		p.Idle = f.Status == "idle"
	}
	if method != "session.event" {
		return nil
	}
	switch f.Event.Type {
	case "turn/start":
		p.Idle = false
	case "turn/end":
		var end struct{ Reason struct{ Kind string } }
		if json.Unmarshal(f.Event.Data, &end) != nil || end.Reason.Kind == "" {
			return ErrTreeMismatch
		}
		p.Turns++
		p.Failed = p.Failed || end.Reason.Kind != "completed"
	case "user/message":
		var msg struct {
			Source struct{ Kind, SenderSessionID, StopReason string }
		}
		if json.Unmarshal(f.Event.Data, &msg) != nil {
			return ErrTreeMismatch
		}
		source := msg.Source
		if source.Kind != "subagent-settled" {
			return nil
		}
		id := source.SenderSessionID
		child, known := p.children[id]
		if !known || child.notice != "" || source.StopReason == "" {
			return ErrTreeMismatch
		}
		child.notice = source.StopReason
		p.children[id] = child
	}
	return nil
}

func (p TreeProof) Pending() int {
	n := 0
	for _, child := range p.children {
		if child.terminal == "" || child.notice == "" {
			n++
		}
	}
	return n
}

// AfterWait checks evidence for this assignment, which requires at least
// one child. Call only after the server acknowledges session/wait.
func (p TreeProof) AfterWait() error {
	if !p.Idle || p.Turns == 0 || len(p.children) == 0 || p.Pending() > 0 {
		return ErrTreeIncomplete
	}
	for _, child := range p.children {
		if child.terminal != child.notice {
			return ErrTreeMismatch
		}
	}
	if p.Failed {
		return ErrTreeFailed
	}
	return nil
}
