package main

import (
	"context"
	"encoding/json"
	"os"

	"dsh-lesson/harness"
	"dsh-lesson/internal/team"
	"dsh-lesson/internal/toolinput"
)

type sdkTeamConfig struct {
	maxTasks       int
	defaultEnabled bool
	tools          bool
}

func teamOptions(fields map[string]any) *sdkTeamConfig {
	cfg := &sdkTeamConfig{maxTasks: 256}
	for k, v := range fields {
		switch k {
		case "defaultEnabled":
			on, ok := v.(bool)
			if !ok {
				return nil
			}
			cfg.defaultEnabled = on
		case "maxTasks":
			n, ok := progressLimit(v, 1)
			if !ok {
				return nil
			}
			cfg.maxTasks = n
		default:
			return nil
		}
	}
	return cfg
}

// The SDK's Team switch is selected during root startup. A resumed session
// without a selection must not pick up a new installation default.
func (s *sdkSession) initTeam(rows []sdkEventRow, resume bool) error {
	cfg := s.runtime.childOptions.team
	if s.child != nil || cfg == nil || !s.timeline.native {
		return nil
	}
	b := team.New(s.id, cfg.maxTasks)
	s.board = b
	start := 0
	for i, r := range rows {
		if r.Event.Type == "session/end-seed" {
			var marker struct{ Inherited bool }
			if json.Unmarshal(r.Event.Data, &marker) == nil && marker.Inherited {
				start = i + 1
			}
		}
	}
	for _, r := range rows[start:] {
		b.Replay(r.Event.Type, r.Event.Data)
	}
	if !resume && !b.Selected && cfg.defaultEnabled {
		if err := s.recordLocked("team/mode", map[string]bool{"enabled": true}, true); err != nil {
			return err
		}
		b.Enabled, b.Selected = true, true
	}
	return nil
}

func (s *sdkSession) hasBoard() bool {
	root := s.lead()
	return root.board != nil && root.board.Enabled
}
func (s *sdkSession) teamToolsEnabled() bool {
	return s.hasBoard() && s.runtime.childOptions.team.tools && os.Getenv("DSH_PROFILE") != "status-only"
}

func (s *sdkSession) runTeam(ctx context.Context, name string, args map[string]any) harness.ToolOutput {
	root := s.lead()
	root.mu.Lock()
	defer root.mu.Unlock()
	if ctx.Err() != nil {
		return harness.ToolOutput{Code: "ABORTED", Text: "Error: tool call aborted"}
	}
	lead := team.Actor{ID: root.id, Name: "lead"}
	caller := lead
	if s != root {
		member := root.children.find(s.id)
		if member == nil || member.live != s {
			return subagentFailure("UNAUTHORIZED", "inactive sender")
		}
		caller = team.Actor{ID: s.id, Name: member.Name}
	}
	resolve := func(address string) (team.Actor, bool) {
		if address == "lead" || address == root.id {
			return lead, true
		}
		if member := root.children.find(address); member != nil && member.Mode == "continuable" {
			return team.Actor{ID: member.ID, Name: member.Name}, true
		}
		return team.Actor{}, false
	}
	value, problem := root.board.Execute(caller, name, args, resolve, func(event team.Event) error {
		return root.recordLocked("team/task", event, true)
	})
	if problem == nil {
		return harness.ToolOutput{Text: sdkJSONString(value)}
	}
	if problem.Code == "INVALID_ARGS" {
		return toolinput.Invalid(problem.Text)
	}
	return harness.ToolOutput{Text: "Error: " + problem.Text, Code: harness.Code(problem.Code), ErrorName: "TeamError"}
}
func (s *sdkSession) withTeamTools(reg harness.Registry) harness.Registry {
	if !s.teamToolsEnabled() {
		return reg
	}
	for _, spec := range team.Specs {
		reg = reg.WithTool(spec.Tool(func(ctx context.Context, args map[string]any) harness.ToolOutput {
			return s.runTeam(ctx, spec.Name, args)
		}))
	}
	return reg
}
