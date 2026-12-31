package main

import (
	"context"
	"dsh-lesson/harness"
	"dsh-lesson/internal/instructions"
	"encoding/json"
	"os"
	"slices"
	"strings"
)

type instructionState struct {
	reader  instructions.Reader
	visible []instructions.Source
}

func touchedInstructionPath(call harness.ToolCall) string {
	switch call.Function.Name {
	case "read", "write", "edit":
		var args struct {
			Path string `json:"file_path"`
		}
		if json.Unmarshal([]byte(call.Function.Arguments), &args) == nil {
			return strings.TrimSpace(args.Path)
		}
	}
	return ""
}

func hasInstructions(batch []sdkUserMessage) bool {
	return slices.ContainsFunc(batch, func(msg sdkUserMessage) bool { return msg.Source["kind"] == instructions.Kind })
}

// A cold process, branch or summary must start from the retained surface.
// Queued and never-committed messages have no authority here.
func (s *sdkSession) instructionMessageLocked(ctx context.Context, cwd string, touches []string) (sdkUserMessage, error) {
	cfg := s.runtime.instructions
	if cfg == nil || cfg.MaxBytes <= 0 {
		return sdkUserMessage{}, nil
	}
	state := &s.instructionState
	if state.visible == nil {
		surface, err := s.readSurfaceLocked()
		if err != nil {
			return sdkUserMessage{}, err
		}
		state.visible = []instructions.Source{}
		for _, node := range surface.nodes {
			if node.instructionSource != nil {
				src, ok := instructions.Decode(node.instructionSource)
				if !ok {
					return sdkUserMessage{}, harness.Code("session_corrupt")
				}
				state.visible = append(state.visible, src)
			}
		}
	}
	homes := instructions.Homes{DSH: sdkDSHHome(), Agents: expandSDKHomePath(os.Getenv("DSH_AGENTS_HOME"))}
	result, err := state.reader.Compose(ctx, *cfg, homes, cwd, state.visible, touches)
	if err != nil || len(result.Blocks) == 0 {
		return sdkUserMessage{}, err
	}
	msg, err := directoryMessage(instructions.Kind, result.Blocks[0])
	if err != nil {
		return sdkUserMessage{}, err
	}
	msg.Source = result.Source.Fields()
	for _, text := range result.Blocks[1:] {
		msg.Content = append(msg.Content, sdkBlock{Type: "text", Text: &text})
	}
	return msg, nil
}

func (s *sdkSession) rememberInstructionLocked(msg sdkUserMessage) {
	if msg.Source["kind"] != instructions.Kind || s.instructionState.visible == nil {
		return
	}
	if src, ok := instructions.Decode(msg.Source); ok {
		s.instructionState.visible = append(s.instructionState.visible, src)
	}
}

// A batch of successful tool touches yields at most one prefix, in front of
// other pending notices. The dequeue and the user event happen in startSDKStep.
func (s *sdkSession) queueInstructions(ctx context.Context, touches []string) error {
	if len(touches) == 0 || s.runtime.instructions == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if hasInstructions(s.directory.notices) {
		return nil
	}
	msg, err := s.instructionMessageLocked(ctx, s.directory.current, touches)
	if err != nil || msg.ID == "" {
		return err
	}
	if err := s.recordLocked("agent/inbox/spliced", nextStepSplice(0, 0, msg), true); err != nil {
		return err
	}
	s.directory.notices = slices.Insert(s.directory.notices, 0, msg)
	if s.stepReady != nil {
		close(s.stepReady)
		s.stepReady = nil
	}
	return nil
}
