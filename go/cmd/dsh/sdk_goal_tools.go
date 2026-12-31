package main

import (
	"context"
	"fmt"
	"strings"

	"dsh-lesson/harness"
)

func sdkGoalGuidance(blockedAfter int) string {
	return fmt.Sprintf("create_goal may infer goal intent from a direct human request in any language. "+
		"After session resume or fork, an active goal is disarmed: when "+
		"a human asks to continue or resume in any wording or language, use update_goal action "+
		"resume to rearm it. Mark complete only when the objective is actually achieved. Mark "+
		"blocked only after the same blocking condition persists for at least %d "+
		"consecutive goal rounds, and report that concrete condition in blocked_reason; difficulty, uncertainty, "+
		"or useful remaining work is not blocked.", blockedAfter)
}

func goalToolError(name, code, text string) harness.ToolOutput {
	return harness.ToolOutput{Text: "Error: " + text, Code: harness.Code(code), ErrorName: name, OmitErrorReason: true}
}

func goalToolArgs(detail string) harness.ToolOutput {
	return goalToolError("ToolArgsError", "INVALID_ARGS", "invalid arguments: "+detail)
}

func (state *sdkGoalState) toolValue() harness.ToolOutput {
	if state.goal == nil {
		return harness.ToolOutput{Text: `{"goal":null}`}
	}
	activation := "disarmed"
	if state.armed {
		activation = "armed"
	}
	goal := struct {
		sdkGoalRef
		Objective     string        `json:"objective"`
		Phase         string        `json:"phase"`
		RoundsStarted int           `json:"roundsStarted"`
		MaxGoalRounds int           `json:"maxGoalRounds"`
		BlockedReason *sdkGoalBlock `json:"blockedReason,omitempty"`
	}{state.goal.sdkGoalRef, state.goal.Objective, state.goal.Phase, state.rounds, state.goal.MaxGoalRounds, state.goal.BlockedReason}
	return harness.ToolOutput{Text: sdkJSONString(struct {
		Goal       any    `json:"goal"`
		Activation string `json:"activation"`
	}{goal, activation})}
}

func (s *sdkSession) goalTools(source map[string]any) []harness.Tool {
	text := func(description string) map[string]any {
		return map[string]any{"type": "string", "description": description}
	}
	number := func(description string) map[string]any {
		return map[string]any{"type": "number", "description": description}
	}
	tool := func(name, description string, properties map[string]any, required []string) harness.Tool {
		schema := map[string]any{"type": "object", "properties": properties}
		if len(required) != 0 {
			schema["required"] = required
		}
		return harness.Tool{Definition: harness.ToolDefinition{Type: "function", Function: harness.ToolSchema{
			Name: name, Description: description, Parameters: schema}}, RunCallContent: func(ctx context.Context, args map[string]any, id string) harness.ToolOutput {
			s.mu.Lock()
			defer s.mu.Unlock()
			if ctx.Err() != nil {
				return harness.ToolOutput{Text: "Error: tool call aborted", Code: harness.ToolAborted, ErrorName: "AbortError"}
			}
			return s.runGoalToolLocked(name, args, id, source)
		}}
	}
	return []harness.Tool{
		tool("get_goal", "Read the current session goal, including the id and revision that update_goal requires.", map[string]any{}, nil),
		tool("create_goal", "Create a persisted goal that keeps this session working across automatic continuation rounds. Use it when the direct human request is a long-running objective, even if the user did not say \"goal\"; not for single-turn work.",
			map[string]any{"objective": text("The concrete completion objective inferred from the direct human request."),
				"max_goal_rounds": number("Optional positive safe-integer limit on automatic continuation rounds.")}, []string{"objective"}),
		tool("update_goal", "Update the current goal.", map[string]any{
			"goal_id": text("Exact id returned by get_goal."), "revision": number("Exact positive revision returned by get_goal."),
			"action": map[string]any{"type": "string", "enum": []string{"edit", "pause", "resume", "complete", "blocked"},
				"description": "edit, pause, and resume require a direct top-level human request. complete and blocked are also allowed during an automatic continuation of this goal; blocked is rejected before the configured minimum round count."},
			"objective":       text("Replacement objective; valid only with action edit."),
			"max_goal_rounds": number("Replacement cap; valid only with action edit."),
			"blocked_reason":  text("Required only with action blocked: the concrete condition that persisted across rounds and blocks progress."),
		}, []string{"goal_id", "revision", "action"}),
	}
}

func goalPositive(value any) (int, bool) {
	number, ok := value.(float64)
	if !ok || !sdkPositiveInteger(number) || number > 9007199254740991 || float64(int(number)) != number {
		return 0, false
	}
	return int(number), true
}

func (s *sdkSession) runGoalToolLocked(name string, args map[string]any, callID string, source map[string]any) harness.ToolOutput {
	state := &s.goal
	goal := state.goal
	direct := source["kind"] == "user"
	if name == "get_goal" {
		return state.toolValue()
	}
	domain := func(code, text string) harness.ToolOutput { return goalToolError("GoalError", code, text) }
	failed := func(err error) harness.ToolOutput {
		s.failure = err
		return goalToolError("GoalError", "GOAL_STATE_CORRUPT", err.Error())
	}
	noHuman := func() harness.ToolOutput {
		return goalToolError("HarnessError", "GOAL_TOOL_AUTHORITY_REQUIRED", "this goal operation requires a direct human turn on a top-level agent")
	}
	objective, _ := args["objective"].(string)
	objective = strings.TrimFunc(objective, sdkCommandSpace)
	cap, capOK := goalPositive(args["max_goal_rounds"])
	if name == "create_goal" {
		if _, exists := args["objective"]; !exists {
			return goalToolArgs(`missing required property "objective"`)
		}
		if !direct {
			return noHuman()
		}
		if goal != nil && goal.Phase != "complete" {
			return domain("GOAL_ALREADY_EXISTS", fmt.Sprintf("goal %q already exists with phase %q", goal.ID, goal.Phase))
		}
		if objective == "" {
			return domain("GOAL_INVALID_OBJECTIVE", "goal objective must be non-empty")
		}
		if _, exists := args["max_goal_rounds"]; !exists {
			cap = s.runtime.goals.maxRounds
		} else if !capOK {
			return domain("GOAL_INVALID_MAX_ROUNDS", "maxGoalRounds must be a positive safe integer")
		}
		if err := s.createGoalLocked(objective, cap); err != nil {
			return failed(err)
		}
		return state.toolValue()
	}
	for _, field := range []string{"goal_id", "revision", "action"} {
		if _, exists := args[field]; !exists {
			return goalToolArgs(`missing required property "` + field + `"`)
		}
	}
	id, _ := args["goal_id"].(string)
	revision, revisionOK := goalPositive(args["revision"])
	action, _ := args["action"].(string)
	if id == "" || strings.TrimSpace(id) != id || !revisionOK {
		return goalToolError("HarnessError", "GOAL_TOOL_INVALID_UPDATE", "goal_id must be non-empty and revision must be a positive safe integer")
	}
	if action != "edit" && action != "pause" && action != "resume" && action != "complete" && action != "blocked" {
		return goalToolArgs(`"action" must be one of the allowed values`)
	}
	terminalAction := action == "complete" || action == "blocked"
	auto := goal != nil && source["kind"] == "goal" && source["goalId"] == goal.ID &&
		source["revision"] == float64(goal.Revision) && source["round"] == float64(state.rounds)
	if !direct {
		if !terminalAction {
			return noHuman()
		}
		if !auto {
			return goalToolError("HarnessError", "GOAL_TOOL_AUTHORITY_REQUIRED", "complete and blocked require a direct human turn or the current goal round")
		}
	}
	var blocker string
	if action == "blocked" {
		blocker, _ = args["blocked_reason"].(string)
		blocker = strings.TrimFunc(blocker, sdkCommandSpace)
		if blocker == "" {
			return goalToolError("HarnessError", "GOAL_TOOL_INVALID_UPDATE", "blocked_reason is required with action blocked")
		}
		if auto && state.rounds < s.runtime.goals.blockedAfter {
			return goalToolError("HarnessError", "GOAL_TOOL_BLOCK_THRESHOLD", fmt.Sprintf("blocked requires at least %d consecutive goal rounds; current round is %d", s.runtime.goals.blockedAfter, state.rounds))
		}
	}
	if goal == nil {
		return domain("GOAL_NOT_FOUND", "no current goal")
	}
	if id != goal.ID || revision != goal.Revision {
		return domain("GOAL_STALE_REVISION", fmt.Sprintf("stale goal ref %q revision %d; current is %q revision %d", id, revision, goal.ID, goal.Revision))
	}
	next, armed, operation := *goal, state.armed, action
	switch action {
	case "edit":
		if goal.Phase == "complete" {
			return domain("GOAL_INVALID_TRANSITION", sdkGoalInvalid)
		}
		if objective != "" {
			next.Objective = objective
		}
		if args["max_goal_rounds"] != nil && args["max_goal_rounds"] != float64(0) && !capOK {
			return domain("GOAL_INVALID_MAX_ROUNDS", "maxGoalRounds must be a positive safe integer")
		}
		if capOK {
			next.MaxGoalRounds = cap
		}
		if objective == "" && !capOK {
			return domain("GOAL_INVALID_EDIT", "goal edit requires objective and/or maxGoalRounds")
		}
	case "pause":
		if goal.Phase != "active" {
			return domain("GOAL_INVALID_TRANSITION", sdkGoalInvalid)
		}
		next.Phase, armed = "paused", false
	case "resume":
		if goal.Phase == "paused" {
			return goalToolError("HarnessError", "GOAL_TOOL_RESUME_PAUSED", "the model cannot resume a paused goal; the user must resume it")
		}
		if goal.Phase == "complete" || state.armed || state.rounds >= goal.MaxGoalRounds {
			return domain("GOAL_INVALID_TRANSITION", sdkGoalInvalid)
		}
		next.Phase, next.BlockedReason, armed = "active", nil, true
	case "complete":
		if goal.Phase == "complete" {
			return domain("GOAL_INVALID_TRANSITION", sdkGoalInvalid)
		}
		next.Phase, next.BlockedReason, armed = "complete", nil, false
	case "blocked":
		if goal.Phase != "active" {
			return domain("GOAL_INVALID_TRANSITION", sdkGoalInvalid)
		}
		next.Phase, next.BlockedReason, armed, operation = "blocked", &sdkGoalBlock{"model-reported", blocker}, false, "block"
	}
	if err := s.changeGoalLocked(operation, next, armed); err != nil {
		return failed(err)
	}
	if auto && terminalAction {
		notice, err := directoryMessage(sdkGoalNotice, sdkGoalWrapup(next))
		if err != nil {
			return failed(err)
		}
		notice.Source["form"] = "notice"
		notice.Source["summary"] = action + ": " + next.Objective
		if state.deferred == nil {
			state.deferred = make(map[string]sdkUserMessage)
		}
		state.deferred[callID] = notice
	}
	return state.toolValue()
}

func sdkGoalWrapup(goal sdkGoalSnapshot) string {
	const grounding = "Report only what earlier rounds and tool results in this session actually establish; when a detail is not in the session, say so instead of inventing it. "
	const ending = "Address the user directly. Do not call any more tools in this run; further work waits for the user's next instruction.\n"
	heading := "Objective: " + sdkJSONString(goal.Objective) + "\n"
	if goal.BlockedReason != nil {
		return "<goal_blocked>\n" + heading + "Blocked: " + sdkJSONString(goal.BlockedReason.Message) + "\n" +
			"The goal is marked blocked and this autonomous run is ending. Write the closing message to the user now: state what has been completed so far, describe the concrete blocking condition and what you tried, and say exactly what you need from the user to continue. " +
			grounding + ending + "</goal_blocked>"
	}
	return "<goal_complete>\n" + heading +
		"The goal is marked complete and this autonomous run is ending. Write the closing message to the user now: state the outcome, summarize what was done and how it was verified, and point to the concrete results (files, commits, or other artifacts). " +
		grounding + "Note anything the user should review or do next. " + ending + "</goal_complete>"
}

func (s *sdkSession) settleGoalTool(id string) error {
	if !s.runtime.goals.tools {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	notice, ok := s.goal.deferred[id]
	if !ok {
		return nil
	}
	delete(s.goal.deferred, id)
	if err := s.recordLocked("agent/inbox/spliced", nextStepSplice(len(s.directory.notices), 0, notice), true); err != nil {
		return err
	}
	s.appendStepInputLocked(notice)
	return nil
}
