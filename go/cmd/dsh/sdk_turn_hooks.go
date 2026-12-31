package main

import (
	"context"
	"encoding/json"
	"strings"

	"dsh-lesson/harness"
)

const (
	sessionStart     = "SessionStart"
	userPromptSubmit = "UserPromptSubmit"
	hookStop         = "Stop"
	promptBlocked    = harness.Code("hook_prompt_blocked")
)

func (s *sdkSession) hasHook(point string) bool {
	config := s.runtime.approval
	return config.bashLocal && len(config.hooks[point]) > 0
}

func (s *sdkSession) onSessionStart(resume bool) error {
	if !s.hasHook(sessionStart) {
		return nil
	}
	source := "startup"
	if resume {
		source = "resume"
	}
	decision, err := s.runHooks(s.runtime.ctx, 0, sessionStart, source, map[string]any{"source": source})
	if err != nil || len(decision.hints) == 0 {
		return err
	}
	// Inject a notice, never wake the model just for opening the session.
	return s.enqueueHookContext(decision.hints)
}

// Moving a prefix out of the inbox releases the session mutex before invoking
// any external command. Input arriving during that command belongs to a later step.
type sdkStepProposal struct {
	notices []sdkUserMessage
	hint    sdkUserMessage
}

func (s *sdkSession) takeHookBatchLocked(count int) (*sdkStepProposal, error) {
	proposal := &sdkStepProposal{}
	if count == 0 {
		return proposal, nil
	}
	if count > len(s.directory.notices) {
		return nil, harness.Code("session_corrupt")
	}
	if err := s.recordLocked("agent/inbox/spliced", nextStepSplice(0, count), true); err != nil {
		return nil, err
	}
	proposal.notices = s.directory.notices[:count:count]
	for _, m := range proposal.notices {
		if m.Source["kind"] == "user" {
			s.jobWakes = 0
		}
	}
	s.directory.notices = s.directory.notices[count:]
	return proposal, nil
}

func (p *sdkStepProposal) text(prompt *sdkUserMessage) string {
	var text strings.Builder
	appendText := func(m sdkUserMessage) {
		for _, block := range m.Content {
			if block.Type == "text" && block.Text != nil {
				text.WriteString(*block.Text)
			}
		}
	}
	for _, message := range p.notices {
		appendText(message)
	}
	if prompt != nil {
		appendText(*prompt)
	}
	return text.String()
}

func (s *sdkSession) proposeStep(ctx context.Context, at sdkStepBoundary, job sdkTurnInput) (*sdkStepProposal, error) {
	if !s.hasHook(userPromptSubmit) {
		return nil, nil
	}
	proposal := job.proposal
	var prompt *sdkUserMessage
	if at.Step == 1 {
		if !job.steered {
			prompt = &job.message
		}
	} else {
		s.mu.Lock()
		batch, err := s.takeHookBatchLocked(len(s.directory.notices))
		s.mu.Unlock()
		if err != nil {
			return nil, err
		}
		proposal = batch
	}
	if prompt == nil && len(proposal.notices) == 0 {
		return proposal, nil
	}
	result, err := s.runHooks(ctx, at.Turn, userPromptSubmit, "", map[string]any{"prompt": proposal.text(prompt)})
	if err != nil {
		return proposal, err
	}
	if ctx.Err() != nil {
		return proposal, ctx.Err()
	}
	if result.rank == 2 {
		return proposal, promptBlocked
	}
	if len(result.hints) > 0 {
		proposal.hint, err = sdkHookMessage(result.hints)
	}
	return proposal, err
}

func (s *sdkSession) stopHook(ctx context.Context, at *sdkStepBoundary, last bool) error {
	if !s.hasHook(hookStop) || at.Step == 0 {
		return nil
	}
	if err := s.event("step/end", *at); err != nil {
		return err
	}
	at.Step = 0
	decision, err := s.runHooks(ctx, at.Turn, hookStop, "", map[string]any{"stop_hook_active": false})
	if err != nil || decision.rank != 2 {
		return err
	}
	if last {
		return harness.Code("round_limit")
	}
	text := decision.reason
	if text == "" {
		text = "continue: blocked by Stop hook"
	}
	return s.enqueueHookContext([]string{text})
}

// The same audit fields can occur on either side of step/start. A prompt
// contribution is written directly, whereas a post-tool hint must be claimed.
func (turn *sdkOpenTurn) observeHook(event sdkEvent) error {
	var data struct {
		Turn  int
		Point string
	}
	corrupt := harness.Code("session_corrupt")
	if json.Unmarshal(event.Data, &data) != nil || turn.turn == 0 || data.Turn != turn.turn {
		return corrupt
	}
	switch data.Point {
	case preToolUse, postToolUse:
		if !turn.stepActive || !turn.answered {
			return corrupt
		}
	case userPromptSubmit:
		if turn.stepActive {
			return corrupt
		}
		if event.Type == "hook/result" {
			turn.allowHookInput = true
		}
	case hookStop:
		if turn.stepActive || turn.step == 0 {
			return corrupt
		}
	default:
		return corrupt
	}
	return nil
}

const (
	subagentStart = "SubagentStart"
	subagentStop  = "SubagentStop"
)

// Child lifecycle listeners observe a residency, including a cold reopen.
// They cannot keep the child's turn alive. Only a still-running child can
// accept a start hint. Stop runs after its writer has closed.
func (s *sdkSession) childHook(point string) {
	if !s.hasHook(point) {
		return
	}
	s.runtime.work.Add(1)
	go func() {
		defer s.runtime.work.Done()
		data := map[string]any{"agent_id": s.id, "agent_type": "general-purpose"}
		if point == subagentStop {
			data["stop_hook_active"] = false
		}
		result, err := s.runHooks(s.runtime.ctx, 0, point, "general-purpose", data)
		if err == nil {
			s.acceptChildContext(point, result.hints)
		}
	}()
}

// The callback belongs to this child object. A new process might have
// reopened the same session ID while a slow old handler was finishing.
func (s *sdkSession) acceptChildContext(point string, hints []string) {
	if point != subagentStart || len(hints) == 0 {
		return
	}
	message, err := sdkHookMessage(hints)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.idle != nil && s.runtime.ctx.Err() == nil {
		_ = s.queueStepInputLocked(message)
	}
}
