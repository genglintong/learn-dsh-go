package profile

import (
	"context"
	"sync"
)

const DefaultID = "agent-default-model"

type Selection struct {
	Provider        string `json:"provider"`
	Model           string `json:"model"`
	ReasoningEffort string `json:"reasoningEffort,omitempty"`
}

func SelectionFrom(v Row) (Selection, error) {
	s := Selection{Provider: text(v["provider"]), Model: text(v["model"]), ReasoningEffort: text(v["reasoningEffort"])}
	_, present := v["reasoningEffort"]
	if s.Provider == "" || s.Model == "" || present && s.ReasoningEffort == "" {
		return Selection{}, ErrInvalid
	}
	return s, nil
}
func (s Selection) Fields() Row {
	out := Row{"provider": s.Provider, "model": s.Model}
	if s.ReasoningEffort != "" {
		out["reasoningEffort"] = s.ReasoningEffort
	}
	return out
}

type ModelEditor interface {
	Lookup(string) (Row, bool)
	Edit(context.Context, string, Change) error
}
type AgentDefaultModel struct {
	owner    ModelEditor
	id       string
	fallback Selection
	mu       sync.Mutex
	last     <-chan struct{}
}

func NewDefault(owner ModelEditor, id string, fallback Selection) *AgentDefaultModel {
	return &AgentDefaultModel{owner: owner, id: id, fallback: fallback}
}
func (a *AgentDefaultModel) CurrentSelection() Selection {
	if a.owner != nil {
		if m, ok := a.owner.Lookup(a.id); ok && m["disabled"] != true {
			if current, err := SelectionFrom(config(m["config"])); err == nil {
				return current
			}
		}
	}
	return a.fallback
}

// Enqueue assigns the ordering ticket before any goroutine can perform IO.
// Waiting on completion, not the predecessor's error, keeps a rejection local.
func (a *AgentDefaultModel) Enqueue(ctx context.Context, next Selection) <-chan error {
	result := make(chan error, 1)
	finish := func(e error) { result <- e; close(result) }
	if a.owner == nil {
		finish(nil)
		return result
	}
	if _, ok := a.owner.Lookup(a.id); !ok {
		finish(nil)
		return result
	}
	config := next.Fields()
	if _, err := SelectionFrom(config); err != nil {
		finish(err)
		return result
	}
	done := make(chan struct{})
	a.mu.Lock()
	prev := a.last
	a.last = done
	a.mu.Unlock()
	go func() {
		defer close(done)
		if prev != nil {
			<-prev
		}
		if err := ctx.Err(); err != nil {
			finish(err)
			return
		}
		finish(a.owner.Edit(ctx, a.id, func(Row, Row) (Row, error) { return config, nil }))
	}()
	return result
}
func (a *AgentDefaultModel) SaveSelection(ctx context.Context, next Selection) error {
	return <-a.Enqueue(ctx, next)
}
