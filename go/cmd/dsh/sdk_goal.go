package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"dsh-lesson/harness"
)

const sdkGoalUsage = "Usage: /goal [<objective>|clear|edit <objective>|pause|resume]"
const sdkGoalInvalid = "The goal command is not valid for the current state. Run /goal to view available commands."

type sdkGoalConfig struct {
	maxRounds, blockedAfter int
	query, driver, tools    bool
}

type sdkGoalRef struct {
	ID       string `json:"id"`
	Revision int    `json:"revision"`
}

type sdkGoalBlock struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type sdkGoalSnapshot struct {
	sdkGoalRef
	Objective     string        `json:"objective"`
	Phase         string        `json:"phase"`
	MaxGoalRounds int           `json:"maxGoalRounds"`
	BlockedReason *sdkGoalBlock `json:"blockedReason,omitempty"`
}

type sdkGoalChange struct {
	Kind      string           `json:"kind"`
	Version   int              `json:"version"`
	Operation string           `json:"operation"`
	Goal      *sdkGoalSnapshot `json:"goal,omitempty"`
	Rounds    *int             `json:"roundsStarted,omitempty"`
	CreatedAt *int64           `json:"createdAt,omitempty"`
	UpdatedAt *int64           `json:"updatedAt,omitempty"`
	Cleared   *sdkGoalRef      `json:"cleared,omitempty"`
	ClearedAt *int64           `json:"clearedAt,omitempty"`
}

type sdkGoalState struct {
	goal                 *sdkGoalSnapshot
	rounds               int
	createdAt, updatedAt int64
	armed                bool
	seen                 map[string]bool
	queries              []sdkGoalQuery
	deferred             map[string]sdkUserMessage
}

type sdkGoalQuery struct {
	commandID, goalID, inputID string
	outcome, turnReason        string
	response                   string
	stopped                    bool
}

func sdkGoalAction(args string) (action, text string) {
	text = strings.TrimFunc(args, sdkCommandSpace)
	switch strings.ToLower(text) {
	case "":
		return "show", ""
	case "clear", "pause", "resume":
		return strings.ToLower(text), ""
	case "edit":
		return "invalid-edit", ""
	}
	if len(text) > 4 && strings.EqualFold(text[:4], "edit") {
		if r, _ := utf8.DecodeRuneInString(text[4:]); sdkCommandSpace(r) {
			return "edit", strings.TrimFunc(text[4:], sdkCommandSpace)
		}
	}
	return "create", text
}

func (state *sdkGoalState) render(title string) string {
	goal := state.goal
	activation, command := "disarmed", "/goal edit <objective>, /goal resume, /goal clear"
	if state.armed {
		activation, command = "armed", "/goal edit <objective>, /goal pause, /goal clear"
	}
	if goal.Phase == "complete" {
		command = "/goal <objective>, /goal clear"
	}
	var reason string
	if goal.BlockedReason != nil {
		reason = "\nBlocker: " + goal.BlockedReason.Code + ": " + goal.BlockedReason.Message
	}
	return fmt.Sprintf("%s\nStatus: %s%s\nObjective: %s\nRounds: %d/%d\nActivation: %s\n\nCommands: %s",
		title, goal.Phase, reason, goal.Objective, state.rounds, goal.MaxGoalRounds, activation, command)
}

func (s *sdkSession) executeGoal(request sdkCommandRequest, id, args string, attachments []sdkBlock, admissionErr error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runtime.ctx.Err() != nil {
		return s.abortInputCommandLocked(id)
	}
	defer func() {
		if s.idle == nil {
			s.settleGoalQueriesLocked()
		}
	}()
	finish := func(kind, text string) error {
		return s.finishCommandLocked(request, id, sdkCommandOutcome{Kind: kind, Text: text})
	}
	if admissionErr != nil {
		return finish("error", admissionErr.Error())
	}
	action, text := sdkGoalAction(args)
	if len(attachments) != 0 && action != "create" && action != "edit" {
		return finish("error", "Attachments only accompany a goal objective: /goal <objective> or /goal edit <objective>.")
	}
	state := &s.goal
	goal := state.goal
	var title string
	var err error
	switch {
	case action == "show":
		if goal == nil {
			return finish("success", "No goal is currently set.\n"+sdkGoalUsage)
		}
		return finish("success", state.render("Goal"))
	case action == "invalid-edit":
		return finish("error", "Goal editing requires a replacement objective.\n"+sdkGoalUsage)
	case action == "clear" && goal == nil:
		return finish("success", "No goal to clear.")
	case action != "create" && goal == nil:
		return finish("error", fmt.Sprintf("No goal is currently set; /goal %s requires one. %s", action, sdkGoalUsage))
	case action == "create" && goal != nil && goal.Phase != "complete":
		return finish("error", fmt.Sprintf("A goal is already %s. Use /goal edit <objective> to change it or /goal clear before replacing it.", goal.Phase))
	case action == "pause" && goal.Phase != "active",
		action == "resume" && (goal.Phase == "complete" || state.armed || state.rounds >= goal.MaxGoalRounds):
		return finish("error", sdkGoalInvalid)
	}
	if action == "edit" && goal.Phase == "complete" {
		action = "create"
	}
	switch action {
	case "create":
		err = s.createGoalLocked(text, s.runtime.goals.maxRounds)
		title = "Goal created"
	case "edit":
		next := *goal
		next.Objective = text
		err = s.changeGoalLocked("edit", next, state.armed)
		title = "Goal updated"
	case "pause", "resume":
		next := *goal
		if action == "pause" {
			next.Phase, title = "paused", "Goal paused"
		} else {
			next.Phase, title = "active", "Goal resumed"
		}
		next.BlockedReason = nil
		err = s.changeGoalLocked(action, next, action == "resume")
	case "clear":
		latest := max(time.Now().UnixMilli(), state.updatedAt)
		ref := sdkGoalRef{goal.ID, goal.Revision + 1}
		err = s.commitGoalLocked(sdkGoalChange{Kind: "goal/change", Version: 1, Operation: "clear", Cleared: &ref, ClearedAt: &latest}, false)
	}
	if err != nil {
		return err
	}
	if action == "pause" && s.runtime.goals.driver && s.turnCancel != nil {
		s.turnCancel()
	}
	var inputID string
	if len(attachments) != 0 {
		inputID, err = s.enqueueGoalAttachmentsLocked(attachments)
		if err != nil {
			return err
		}
	}
	followsGoal := action == "create" || action == "resume"
	if followsGoal || inputID != "" {
		result := sdkCommandOutcome{Kind: "success", Text: state.render(title)}
		if err := s.recordCommandDoneLocked(id, result); err != nil {
			return err
		}
		query := sdkGoalQuery{commandID: id, inputID: inputID, turnReason: "completed"}
		if followsGoal {
			query.goalID = state.goal.ID
		}
		if !request.host {
			state.queries = append(state.queries, query)
		}
		s.replyCommand(request, id, result)
		s.kickLocked()
		return nil
	}
	if action == "clear" {
		return finish("success", "Goal cleared.")
	}
	s.kickLocked()
	return finish("success", state.render(title))
}

func (s *sdkSession) enqueueGoalAttachmentsLocked(attachments []sdkBlock) (string, error) {
	id, err := newSDKMessageID()
	if err != nil {
		return "", err
	}
	text := "Reference attachments for the goal objective."
	message := sdkUserMessage{ID: id, Role: "user", Content: append(attachments, sdkBlock{Type: "text", Text: &text}), Source: map[string]any{"kind": "user"}}
	return id, s.enqueueSDKJobLocked(sdkJob{prompt: text, message: message})
}

func (s *sdkSession) enqueueSDKJobLocked(job sdkJob) error {
	if err := s.recordLocked("agent/inbox/spliced", nextTurnSplice(len(s.queue), 0, job.message), true); err != nil {
		return err
	}
	s.queue = append(s.queue, job)
	return nil
}

func (s *sdkSession) createGoalLocked(objective string, cap int) error {
	now := time.Now().UnixMilli()
	next := sdkGoalSnapshot{sdkGoalRef: sdkGoalRef{"goal-" + sdkRequestUUID(), 1}, Objective: objective, Phase: "active", MaxGoalRounds: cap}
	rounds := 0
	if err := s.commitGoalLocked(sdkGoalChange{Kind: "goal/change", Version: 1, Operation: "create", Goal: &next,
		Rounds: &rounds, CreatedAt: &now, UpdatedAt: &now}, true); err != nil {
		return err
	}
	return nil
}

func (s *sdkSession) changeGoalLocked(action string, next sdkGoalSnapshot, armed bool) error {
	state := &s.goal
	next.Revision++
	now := max(time.Now().UnixMilli(), state.updatedAt)
	rounds, created := state.rounds, state.createdAt
	return s.commitGoalLocked(sdkGoalChange{Kind: "goal/change", Version: 1, Operation: action, Goal: &next,
		Rounds: &rounds, CreatedAt: &created, UpdatedAt: &now}, armed)
}

func (s *sdkSession) commitGoalLocked(change sdkGoalChange, armed bool) error {
	if err := s.recordLocked("goal/change", change, true); err != nil {
		return err
	}
	return s.goal.apply(change, armed)
}

func (state *sdkGoalState) apply(change sdkGoalChange, armed bool) error {
	corrupt := harness.Code("session_corrupt")
	if change.Kind != "goal/change" || change.Version != 1 {
		return corrupt
	}
	current, next := state.goal, change.Goal
	if change.Operation == "clear" {
		if current == nil || change.Cleared == nil || change.Cleared.ID != current.ID || change.Cleared.Revision != current.Revision+1 ||
			change.ClearedAt == nil || *change.ClearedAt < state.updatedAt || next != nil {
			return corrupt
		}
		state.goalOutcome(current.ID, "aborted")
		state.goal, state.rounds, state.armed = nil, 0, false
		return nil
	}
	if next == nil || next.ID == "" || next.Revision < 1 || next.MaxGoalRounds < 1 || next.Objective == "" ||
		strings.TrimFunc(next.Objective, sdkCommandSpace) != next.Objective || change.Rounds == nil || *change.Rounds < 0 ||
		change.CreatedAt == nil || *change.CreatedAt < 0 || change.UpdatedAt == nil || *change.UpdatedAt < *change.CreatedAt ||
		(next.Phase == "blocked") != (next.BlockedReason != nil) || change.Cleared != nil || change.ClearedAt != nil {
		return corrupt
	}
	if change.Operation == "create" {
		if next.Phase != "active" || *change.Rounds != 0 || next.Revision != 1 ||
			(current != nil && current.Phase != "complete") || state.seen[next.ID] {
			return corrupt
		}
		if state.seen == nil {
			state.seen = make(map[string]bool)
		}
		state.seen[next.ID] = true
	} else {
		if current == nil || next.ID != current.ID || next.Revision != current.Revision+1 || *change.Rounds != state.rounds ||
			*change.CreatedAt != state.createdAt || *change.UpdatedAt < state.updatedAt ||
			(change.Operation != "edit" && (next.Objective != current.Objective || next.MaxGoalRounds != current.MaxGoalRounds)) {
			return corrupt
		}
		valid := false
		switch change.Operation {
		case "edit":
			valid = next.Phase == current.Phase && current.Phase != "complete"
		case "pause":
			valid = current.Phase == "active" && next.Phase == "paused"
		case "resume":
			valid = current.Phase != "complete" && next.Phase == "active" && state.rounds < next.MaxGoalRounds
		case "complete":
			valid = current.Phase != "complete" && next.Phase == "complete"
		case "block":
			valid = current.Phase == "active" && next.Phase == "blocked"
		}
		if !valid {
			return corrupt
		}
	}
	state.goal, state.rounds, state.armed = next, *change.Rounds, armed
	state.createdAt, state.updatedAt = *change.CreatedAt, *change.UpdatedAt
	switch next.Phase {
	case "paused":
		state.goalOutcome(next.ID, "aborted")
	case "complete":
		state.goalOutcome(next.ID, "completed")
	case "blocked":
		state.goalOutcome(next.ID, "error")
	}
	return nil
}

func (state *sdkGoalState) fold(raw json.RawMessage) error {
	var change sdkGoalChange
	if json.Unmarshal(raw, &change) != nil {
		return harness.Code("session_corrupt")
	}
	return state.apply(change, false)
}

func (state *sdkGoalState) accepts(source map[string]any) bool {
	goal := state.goal
	return goal != nil && goal.Phase == "active" && source["goalId"] == goal.ID &&
		source["revision"] == float64(goal.Revision) && source["round"] == float64(state.rounds+1) && state.rounds < goal.MaxGoalRounds
}

func (s *sdkSession) driveGoalLocked() error {
	state := &s.goal
	goal := state.goal
	if !s.runtime.goals.driver || !state.armed || goal == nil || s.runtime.ctx.Err() != nil {
		return nil
	}
	if state.rounds >= goal.MaxGoalRounds {
		next := *goal
		next.Phase = "blocked"
		next.BlockedReason = &sdkGoalBlock{"round-limit", fmt.Sprintf("Goal reached its configured limit of %d rounds.", goal.MaxGoalRounds)}
		return s.changeGoalLocked("block", next, false)
	}
	id, err := newSDKMessageID()
	if err != nil {
		return err
	}
	round := state.rounds + 1
	text := fmt.Sprintf("<goal_round>\nObjective: %s\nRound: %d/%d\n\n", sdkJSONString(goal.Objective), round, goal.MaxGoalRounds) +
		"Continue working toward the objective in this same session. Treat the current workspace, tool results, and durable session state as authoritative; inspect them instead of assuming earlier narration is still current. Make concrete progress and verify the result. Before claiming completion, gather evidence that the whole objective is achieved, read the current goal, and mark it complete. If work remains, leave the goal active for the next round. Follow the configured goal-tool policy before reporting a blocker.\n</goal_round>"
	source := map[string]any{"kind": "goal", "goalId": goal.ID, "revision": float64(goal.Revision), "round": float64(round)}
	return s.enqueueSDKJobLocked(sdkJob{prompt: text, message: sdkUserMessage{ID: id, Role: "user", Content: []sdkBlock{{Type: "text", Text: &text}}, Source: source}})
}

func (state *sdkGoalState) goalOutcome(id, outcome string) {
	for index := range state.queries {
		query := &state.queries[index]
		if query.goalID == id && query.outcome == "" {
			query.outcome = outcome
		}
	}
}

func (state *sdkGoalState) endTurn(inputID, reason string, response *string, disarm bool) {
	state.settleInput(inputID)
	for index := range state.queries {
		query := &state.queries[index]
		query.turnReason = reason
		if response != nil {
			query.response = *response
		}
		if disarm && state.armed && state.goal != nil && state.goal.Phase == "active" && query.goalID == state.goal.ID {
			query.stopped = true
		}
	}
	if disarm {
		state.armed = false
	}
}

func (state *sdkGoalState) settleInput(inputID string) {
	if inputID == "" {
		return
	}
	for index := range state.queries {
		if state.queries[index].inputID == inputID {
			state.queries[index].inputID = ""
		}
	}
}

func (s *sdkSession) settleGoalQueriesLocked() {
	state := &s.goal
	pending := state.queries[:0]
	for _, query := range state.queries {
		if query.inputID != "" {
			pending = append(pending, query)
			continue
		}
		reason, response := query.outcome, query.response
		switch {
		case query.goalID == "" || reason == "completed":
			reason = query.turnReason
		case reason == "" && query.stopped:
			reason = "error"
			if response == "" {
				response = "Goal execution stopped before reaching a terminal state."
			}
		case reason == "":
			pending = append(pending, query)
			continue
		}
		s.notification("session.query.completed", map[string]any{"commandId": query.commandID, "finishReason": reason, "finalResponse": response})
	}
	clear(state.queries[len(pending):])
	state.queries = pending
}
