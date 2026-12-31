package main

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"dsh-lesson/harness"
	"dsh-lesson/internal/title"
)

func (s *sdkSession) observeTitle(event sdkEvent, live bool) {
	if s.timeline == nil || !s.timeline.native || s.runtime.titles.Disabled {
		return
	}
	switch event.Type {
	case "user/message":
		var m sdkUserMessage
		if json.Unmarshal(event.Data, &m) != nil || m.Source["kind"] != "user" {
			return
		}
		var parts []string
		for _, b := range m.Content {
			if b.Type == "text" && b.Text != nil {
				parts = append(parts, *b.Text)
			}
		}
		s.title.Observe(event.Seq, "user", strings.Join(parts, "\n"), live)
	case "session/title":
		var data struct{ Source struct{ Kind string } }
		if json.Unmarshal(event.Data, &data) == nil && data.Source.Kind != "" {
			s.title.Accept(data.Source.Kind)
		}
	}
}

func (s *sdkSession) ensureTitleLocked(active sdkCallConfig) error {
	choice, ok := s.title.Next(s.runtime.titles)
	if !ok {
		return nil
	}
	seq := choice.Seq
	if choice.Caption != "" {
		if err := s.recordLocked("session/title", map[string]any{
			"title": choice.Caption, "source": map[string]string{"kind": "fallback"}, "messageSeqs": []int{seq},
		}, true); err != nil {
			return err
		}
	}
	previous := s.title.Current
	policy := s.runtime.titles.LLM
	if policy == nil || !choice.Live || s.child != nil {
		return nil
	}
	first := choice.Input
	route := policy.Override
	if route.Model == "" {
		route = title.Route{Provider: active.Provider, Model: active.Model}
	}
	if !sdkMessagesProvider(route.Provider) {
		return nil
	}
	first.Seq-- // The embedded JSON is text, outside the timeline's structural rebasing.
	input, fit := title.Frame(first, policy.InputBytes)
	if !fit {
		return nil
	}
	model, err := s.runtime.messagesModel(route.Provider, route.Model)
	if err != nil {
		return nil
	}
	id, err := newSDKMessageID()
	if err != nil {
		return nil
	}
	system := policy.System()
	message := map[string]any{"id": id, "role": "user", "source": map[string]string{"kind": "dsh-session-title-llm"}, "content": []any{map[string]string{"type": "text", "text": input}}}
	if err = s.recordLocked("session/title-llm-request", map[string]any{
		"titleProvider": title.FirstPrompt, "messageSeqs": []int{seq}, "route": route,
		"system": system, "messages": []any{message}, "maxTokens": policy.OutputTokens, "reasoningEffort": "off",
	}, true); err != nil {
		return err
	}

	// session/wait covers the user turn. Shutdown owns this separate request.
	timeout := time.Duration(policy.TimeoutMS) * time.Millisecond
	ctx, cancel := context.WithTimeout(s.runtime.ctx, timeout)
	s.runtime.work.Go(func() {
		defer cancel()
		answer, err := harness.GenerateTitle(ctx, s.withDelivery(model), s.id, system, input, policy.OutputTokens, timeout)
		if err != nil || answer.MaxTokensReached || len(answer.ToolCalls) > 0 {
			return
		}
		var parts []string
		for _, b := range answer.Blocks {
			if b.Type == "tool_use" {
				return
			}
			if b.Type == "text" {
				parts = append(parts, b.Text)
			}
		}
		generated := title.Parse(strings.Join(parts, " "), s.runtime.titles.Maximum)
		s.mu.Lock()
		defer s.mu.Unlock()
		if ctx.Err() != nil || generated == "" || s.title.Current != previous {
			return
		}
		_ = s.recordLocked("session/title", map[string]any{"title": generated, "messageSeqs": []int{seq}, "source": map[string]any{"kind": "provider", "provider": title.FirstPrompt, "model": route}}, true)
	})
	return nil
}
