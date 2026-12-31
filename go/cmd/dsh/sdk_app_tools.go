package main

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/appspec"
	"dsh-lesson/internal/office"
	"dsh-lesson/internal/project"
	"dsh-lesson/internal/schedule"
	"dsh-lesson/internal/toolinput"
	"dsh-lesson/internal/wiretext"
	"dsh-lesson/internal/workflow"
)

// The scheduler is a producer, not a second session/prompt client. Only
// the committed inbox row acknowledges its request; no RPC reply is due.
func (s *sdkSession) receiveSchedule(ctx context.Context, text string) (schedule.Delivery, error) {
	id, err := newSDKMessageID()
	if err != nil {
		return schedule.Delivery{}, err
	}
	message := sdkUserMessage{ID: id, Role: "user", Content: []sdkBlock{{Type: "text", Text: &text}}, Source: map[string]any{"kind": "schedule"}}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return schedule.Delivery{}, ctx.Err()
	}
	if err := s.recordLocked("agent/inbox/spliced", nextTurnSplice(len(s.queue), 0, message), true); err != nil {
		return schedule.Delivery{}, err
	}
	s.queueAdmittedLocked(message, text)
	return schedule.Delivery{MessageID: id, Idle: s.scheduleIdle(ctx)}, nil
}

func (s *sdkSession) scheduleNotice(text string) {
	id, err := newSDKMessageID()
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.queueStepInputLocked(sdkUserMessage{ID: id, Role: "user", Content: []sdkBlock{{Type: "text", Text: &text}}, Source: map[string]any{"kind": "schedule"}})
}

func (s *sdkSession) scheduleTools() []harness.Tool {
	driver := s.runtime.scheduler
	if driver == nil || s.runtime.desktop.disabled["tool-schedule"] {
		return nil
	}
	var tools []harness.Tool
	for _, name := range []string{"schedule_create", "schedule_list", "schedule_view", "schedule_edit"} {
		t := harness.Tool{Definition: appspec.Definition(name), RunContent: func(ctx context.Context, args map[string]any) harness.ToolOutput {
			s.mu.Lock()
			cwd := s.directory.current
			s.mu.Unlock()
			if s.child != nil {
				return harness.ToolOutput{Text: wiretext.JSON(schedule.Problem{Code: "subagent_session", Message: "A delegated subagent cannot use scheduled tasks."})}
			}
			result := driver.Store.Invoke(ctx, s.id, cwd, name, args)
			if name == "schedule_create" || name == "schedule_edit" {
				driver.Wake()
			}
			return harness.ToolOutput{Text: wiretext.JSON(result)}
		}}
		if name == "schedule_view" || name == "schedule_list" {
			t.ConcurrencySafe = func(any) bool { return true }
		}
		tools = append(tools, t)
	}
	return tools
}

func (s *sdkSession) restoreOffice() {
	if s.runtime.office == nil || s.requests.header == nil {
		return
	}
	for _, tool := range s.requests.header.Tools {
		if slices.Contains(office.Names, tool.Name) {
			s.officeActive.Store(true)
			return
		}
	}
}

func (s *sdkSession) officeTools() []harness.Tool {
	r := s.runtime
	limits := r.imageLimits
	return r.office.Tools(office.Agent{
		Owner: s.lead().id, Model: s.activeModel(), AcceptImages: sdkMessagesProvider(s.routeOwner().provider) && s.routeOwner().imagePolicy(s.activeModel()) != nil,
		Files: func() project.Access {
			if r.fileConfig != nil {
				return s.projectFiles().Current()
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			return project.Access{CWD: s.directory.current, ReadOnly: true}
		},
		Images: r.images, Intake: limits.intake, MaxImages: limits.maxImages, MaxBatchBytes: limits.maxBatchBytes, MaxImageBytes: limits.maxImageBytes,
	})
}

func (s *sdkSession) inspectTool() harness.Tool {
	def := appspec.Definition("cordis_inspect")
	return harness.Tool{Definition: def, ConcurrencySafe: func(any) bool { return true },
		RunContent: func(_ context.Context, args map[string]any) harness.ToolOutput {
			if reason := workflow.Check(def.Function.Parameters, args, ""); reason != "" {
				return toolinput.Invalid(reason)
			}
			s.mu.Lock()
			var tools []harness.ToolSchema
			if h := s.requests.header; h != nil {
				tools = h.Tools
			}
			s.mu.Unlock()
			response, err := appspec.Inspect(args, tools, s.runtime.entries)
			if err != nil {
				if problem, ok := err.(*appspec.InspectError); ok {
					if problem.Code == "INVALID_ARGS" {
						return toolinput.Invalid(problem.Message)
					}
					return *sdkGateError("InspectError", problem.Code, problem.Message)
				}
				return *sdkGateError("InspectError", "INSPECT_FAILED", err.Error())
			}
			var out bytes.Buffer
			encoder := json.NewEncoder(&out)
			encoder.SetIndent("", "  ")
			encoder.SetEscapeHTML(false)
			if encoder.Encode(response) != nil {
				return *sdkGateError("InspectError", "INSPECT_INVALID_OUTPUT", "cannot encode catalog")
			}
			return harness.ToolOutput{Text: strings.TrimSuffix(out.String(), "\n")}
		}}
}
