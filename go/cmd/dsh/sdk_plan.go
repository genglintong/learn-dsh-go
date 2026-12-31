package main

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"dsh-lesson/harness"
)

const (
	sdkPlanNotice   = "plan-mode"
	sdkPlanPolicy   = "plan:policy"
	sdkPlanStatus   = "plan:status"
	sdkPlanActive   = "Plan mode is active. Follow the plan-mode instructions."
	sdkPlanInactive = "Plan mode is inactive. The plan-mode instructions no longer apply."
)

type sdkPlanConfig struct {
	section            string
	command, questions bool
}

type sdkPlanSelection struct {
	active, narrate bool
}

type sdkPlanView struct {
	active, entered bool
}

type sdkPlanState struct {
	active, entered, open bool
	pending               *sdkPlanSelection
}

func (state *sdkPlanState) view() sdkPlanView {
	active := state.active
	if state.pending != nil {
		active = state.pending.active
	}
	return sdkPlanView{active: active, entered: state.entered || active}
}

func (state *sdkPlanState) accept(active bool) {
	state.active = active
	state.entered = state.entered || active
	state.pending = nil
}

func (state *sdkPlanState) fold(event sdkEvent) error {
	fields, ok := object(event.Data)
	active := string(fields["active"])
	if !ok || len(fields) != 1 || active != "true" && active != "false" {
		return harness.Code("session_corrupt")
	}
	state.accept(active == "true")
	return nil
}

func (s *sdkSession) commitPlanLocked(active bool) error {
	if err := s.recordLocked("plan/mode", map[string]bool{"active": active}, true); err != nil {
		return err
	}
	s.plan.accept(active)
	return nil
}

func sdkPlanNarration(active bool) string {
	if active {
		return "The user switched this session to plan mode."
	}
	return "The user switched this session back to the default mode."
}

func newSDKPlanNotice(active bool) (sdkUserMessage, error) {
	text := sdkPlanNarration(active)
	notice, err := directoryMessage(sdkPlanNotice, text)
	notice.Source["form"], notice.Source["summary"] = "notice", text
	return notice, err
}

func (s *sdkSession) selectPlanLocked(active bool) (string, error) {
	state := &s.plan
	if state.view().active == active {
		return "noop", nil
	}
	if state.active == active {
		state.pending = nil
		return "cancelled", nil
	}
	if state.open {
		state.pending = &sdkPlanSelection{active, true}
		return "queued", nil
	}
	if err := s.commitPlanLocked(active); err != nil {
		return "", err
	}
	notice, err := newSDKPlanNotice(active)
	if err != nil {
		return "", err
	}
	return "committed", s.queueStepInputLocked(notice)
}

func (s *sdkSession) executePlan(request sdkCommandRequest, commandID, args string, attachments []sdkBlock, admissionErr error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runtime.ctx.Err() != nil {
		return s.abortInputCommandLocked(commandID)
	}
	if admissionErr != nil {
		return s.finishCommandLocked(request, commandID, sdkCommandOutcome{Kind: "error", Text: admissionErr.Error()})
	}
	text := strings.TrimFunc(args, sdkCommandSpace)
	active := text != "off"
	if !active && len(attachments) != 0 {
		return s.finishCommandLocked(request, commandID, sdkCommandOutcome{Kind: "error", Text: "Attachments cannot accompany /plan off."})
	}
	selection, err := s.selectPlanLocked(active)
	if err != nil {
		return err
	}
	response := "Entering plan mode (applies from the next step). Use /plan off to leave."
	if active && selection == "committed" {
		response = "Plan mode on. Use /plan off to leave."
	}
	if !active {
		switch {
		case selection == "committed":
			response = "Plan mode off."
		case selection == "cancelled":
			response = "Plan mode entry cancelled."
		case s.plan.active:
			response = "Leaving plan mode (applies from the next step)."
		default:
			response = "Plan mode is already inactive."
		}
	}
	outcome := sdkCommandOutcome{Kind: "success", Text: response}
	if !active || text == "" && len(attachments) == 0 {
		return s.finishCommandLocked(request, commandID, outcome)
	}
	inputID, err := newSDKMessageID()
	if err != nil {
		return err
	}
	if text != "" {
		attachments = append(attachments, sdkBlock{Type: "text", Text: &text})
	}
	message := sdkUserMessage{ID: inputID, Role: "user", Content: attachments, Source: map[string]any{"kind": "user"}}
	if err := s.queueStepInputLocked(message); err != nil {
		return err
	}
	if err := s.recordCommandDoneLocked(commandID, outcome); err != nil {
		return err
	}
	if !request.host {
		s.goal.queries = append(s.goal.queries, sdkGoalQuery{commandID: commandID, inputID: inputID, turnReason: "completed"})
	}
	s.replyCommand(request, commandID, outcome)
	if s.maintenance != nil {
		s.wakeAfterMaintenance = true
	}
	s.kickLocked()
	return nil
}

const sdkPlanExitDescription = "Use only in plan mode. Present your plan for the user's review and, on approval, leave plan mode. " +
	"The user may approve (carry out the plan from your next step) or keep " +
	"planning — their feedback comes back in the tool result; revise and present again."

func (s *sdkSession) planReviewTool() harness.Tool {
	parameters := map[string]any{"type": "object", "required": []string{"plan"}, "properties": map[string]any{
		"plan": map[string]any{"type": "string", "description": "The complete plan, as markdown, starting with a # heading that names it."},
	}}
	return harness.Tool{Definition: harness.ToolDefinition{Type: "function", Function: harness.ToolSchema{
		Name: "exit_plan_mode", Description: sdkPlanExitDescription, Parameters: parameters,
	}}, RunCallContent: s.reviewPlan}
}

func planToolError(code harness.Code, detail string) harness.ToolOutput {
	return harness.ToolOutput{Text: "Error: " + detail, Code: code, ErrorName: "PlanModeError", OmitErrorReason: true}
}

func (s *sdkSession) reviewPlan(ctx context.Context, args map[string]any, callID string) harness.ToolOutput {
	raw, present := args["plan"]
	if !present {
		return sdkQuestionArgsError(`missing required property "plan"`)
	}
	plan, ok := raw.(string)
	if !ok {
		return sdkQuestionArgsError(`"plan" must be a string`)
	}
	s.mu.Lock()
	active := s.plan.active
	s.mu.Unlock()
	if !active {
		return planToolError("PLAN_NOT_ACTIVE", "exit_plan_mode is only available in plan mode")
	}
	title, heading := strings.CutPrefix(trimSystemText(plan), "#")
	separator, _ := utf8.DecodeRuneInString(title)
	if !heading || !sdkCommandSpace(separator) {
		return sdkQuestionArgsError("exit_plan_mode requires a non-empty markdown plan starting with a # heading")
	}
	if !s.runtime.plan.questions {
		return harness.ToolOutput{Text: "Error: no user-questions channel is available to review the plan; ask the user to switch the session mode instead",
			Code: "TOOL_CONTEXT_UNAVAILABLE", ErrorName: "ToolContextUnavailableError", OmitErrorReason: true}
	}
	header := "Plan review"
	questions := []sdkHostQuestion{{ID: "plan-review", Header: &header, Question: "Approve this plan and leave plan mode?", Detail: plan,
		Options: &[]map[string]any{{"label": "Approve", "description": "Leave plan mode; the plan is carried out from the next step."},
			{"label": "Keep planning", "description": "Stay in plan mode; feedback goes back to the model."}},
		Intent: map[string]string{"kind": "plan-review", "approve": "Approve", "callId": callID}}}
	reply := s.askHostQuestions(ctx, questions, callID, 0)
	if reply.Code == "ASK_CANCELLED" {
		return harness.ToolOutput{Text: "The user dismissed the plan review to reply in their own words; plan mode remains active.", ConcludeTurn: true}
	}
	if reply.Code != "" {
		return reply
	}
	var result struct {
		Answers []struct {
			Selected []string `json:"selected"`
			Custom   *string  `json:"custom"`
		} `json:"answers"`
	}
	if json.Unmarshal([]byte(reply.Text), &result) != nil || len(result.Answers) != 1 {
		return sdkQuestionError("BAD_ANSWER", "SDK host must answer each question id exactly once with selected labels and optional custom text")
	}
	answer := result.Answers[0]
	if len(answer.Selected) != 1 || answer.Selected[0] != "Approve" || answer.Custom != nil {
		text := "The user chose to keep planning; revise the plan and present it again."
		if answer.Custom != nil && *answer.Custom != "" {
			text = "The user chose to keep planning; their feedback: " + *answer.Custom
		}
		return planToolError("PLAN_REVISION_REQUESTED", text)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return harness.ToolOutput{Text: "Error: tool call aborted", Code: harness.ToolAborted, ErrorName: "AbortError"}
	}
	s.plan.pending = &sdkPlanSelection{active: false}
	return harness.ToolOutput{Text: "Plan approved — plan mode exited; carry out the plan starting with your next step."}
}
