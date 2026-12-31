package main

import (
	"encoding/json"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/schedule"
)

var sdkUserID = regexp.MustCompile(`^(?:msg-[0-9a-f]{32}|[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})$`)
var sdkLegacyMessageID = regexp.MustCompile(`^legacy-message:(?s:.+):[0-9]+$`)

type sdkInboxSplice struct {
	Target       string           `json:"target"`
	Start        int              `json:"start"`
	RemovedCount int              `json:"removedCount,omitempty"`
	Outcome      string           `json:"outcome,omitempty"`
	Inserted     []sdkUserMessage `json:"inserted"`
}

func nextTurnSplice(start, removed int, inserted ...sdkUserMessage) sdkInboxSplice {
	if inserted == nil {
		inserted = []sdkUserMessage{}
	}
	return sdkInboxSplice{Target: "next-turn", Start: start, RemovedCount: removed, Inserted: inserted}
}

// pending keeps all inputs removed while preparing the next step. claim
// names just the one prompt used to start a turn. A later step may have a
// whole pending batch and no such prompt.
type sdkClaimBatch []sdkJob

func (batch sdkClaimBatch) messages() []sdkUserMessage {
	messages := make([]sdkUserMessage, len(batch))
	for i, job := range batch {
		messages[i] = job.message
	}
	return messages
}

// A return is an exact replay of prior admissions, never permission to
// manufacture a prompt with a previously seen ID or a different source.
func (batch sdkClaimBatch) matches(messages []sdkUserMessage) bool {
	if len(batch) == 0 || len(batch) != len(messages) {
		return false
	}
	for i, job := range batch {
		if !reflect.DeepEqual(job.message, messages[i]) {
			return false
		}
	}
	return true
}

type sdkOpenTurn struct {
	turn           int
	step           int
	stepActive     bool
	claim          *sdkJob
	pending        sdkClaimBatch
	partialStep    bool
	allowHookInput bool
	steered        bool
	answered       bool
	retry          sdkRetryProgress
	tools          sdkStepTools
	afterRevision  int
	messages       []harness.Message // A non-nil slice belongs to a turn without a committed revision.
	committed      int
	replay         []harness.AssistantReplay
	notices        []sdkUserMessage
	planNarration  string
	beforePrompt   []harness.Message
}

type sdkProjection struct {
	session           *sdkSession
	byID              map[string]harness.Record
	admitted          map[string]bool
	returningSchedule *sdkUserMessage
	revision          int
	lastInput         int
	open              sdkOpenTurn
	interrupted       sdkClaimBatch
}

func (r *sdkRuntime) openSession(id string, resume bool, permissionMode string) (*sdkSession, error) {
	return r.openWithPreset(id, resume, permissionMode, "")
}
func (r *sdkRuntime) openWithPreset(id string, resume bool, permissionMode, name string) (*sdkSession, error) {
	log, err := r.sessionStorage.open(r.app.Journal.Root, id, r.cwd, resume)
	if err != nil {
		return nil, err
	}
	log.initialPreset = name
	session := &sdkSession{id: id, runtime: r, timeline: log, replay: make(map[int][]harness.AssistantReplay)}
	if err := session.restore(resume, permissionMode); err != nil {
		log.close()
		return nil, err
	}
	if err := session.onSessionStart(resume); err != nil {
		log.close()
		return nil, err
	}
	r.sessions[id] = session
	if r.scheduler != nil {
		r.scheduler.Activate(id, schedule.Inbox{Send: session.receiveSchedule, Resume: session.resumeSchedule}, session.scheduleNotice)
	}
	return session, nil
}

func (s *sdkSession) restore(resume bool, permissionMode string) error {
	records, err := s.replayRecords()
	if err != nil {
		return err
	}
	rows, err := s.timeline.read()
	if err != nil {
		return err
	}
	if resume && s.child == nil && s.runtime.beforeRestore != nil {
		if err := s.runtime.beforeRestore(s.timeline, rows); err != nil {
			return err
		}
	}
	if s.child != nil && (resume || len(rows) > 0) && !s.child.verifyDescriptor(rows, s.runtime.childOptions) {
		return harness.Code("session_corrupt")
	}
	if e := s.restorePreset(rows, resume); e != nil {
		return e
	}
	materialized := len(rows) != 0 || len(records) != 0
	if err := s.loadDirectory(resume, materialized); err != nil {
		return err
	}
	s.compacted = hasCompactionReplacement(rows)
	s.offloaded = hasImageOffload(rows)
	var interruptedCompaction bool
	if hasCompactionEvents(rows) || s.offloaded || hasSystemEvents(rows) {
		surface, err := buildSDKSurface(rows)
		if err != nil {
			return err
		}
		interruptedCompaction = surface.openCompaction != ""
		s.system = surface.system
	}
	s.system.protectedHeadMissing = s.timeline.native && nativeSystemHeadMissing(rows)
	p := sdkProjection{session: s, byID: make(map[string]harness.Record), admitted: make(map[string]bool), revision: len(records)}
	var lastType string
	for _, record := range records {
		if record.SDKMessageID == "" {
			continue
		}
		if _, found := p.byID[record.SDKMessageID]; found {
			return harness.Code("session_corrupt")
		}
		p.byID[record.SDKMessageID] = record
	}
	for _, row := range rows {
		for _, event := range row.events() {
			if event.Type != "agent/inbox/spliced" {
				p.returningSchedule = nil
			}
			var err error
			if row.User != nil && event.Seq == row.User.Seq {
				err = p.addUser(event.Data, *row.AfterRevision)
			} else if row.Event.Type != "compaction/prune" || event.Type != "tool/result" {
				err = p.apply(event)
			}
			if err != nil {
				return err
			}
			s.seq, s.lastTime = event.Seq, event.Time
			s.clock.observe(event)
			s.observeTitle(event, false)
			s.observeDelivery(event)
			lastType = event.Type
		}
		missingPrompt := row.User == nil && row.Event.Type == "step/start" && p.open.step == 1
		if !s.timeline.native && (missingPrompt || p.open.stepActive && len(p.open.notices) != 0) {
			return harness.Code("session_corrupt")
		}
	}
	s.controls = s.runtime.controls
	previous := s.requests.currentSelection()
	if err := s.followDefault(resume, previous); err != nil {
		return err
	}
	if resume && previous.Provider == s.routeOwner().provider && previous.Model == s.activeModel() && s.controls.ReasoningEffort == "" {
		s.controls.ReasoningEffort = previous.ReasoningEffort
	}
	if len(p.byID) != 0 {
		return harness.Code("session_corrupt")
	}
	if err := s.timeline.publishMigration(); err != nil {
		return err
	}
	s.timeline.beginCache(s.runtime.checkpoints)
	s.restoreOffice()
	if s.turn == 0 {
		// Before the first logged turn, preserve the number of older committed turns.
		s.turn = len(records)
	}
	if resume {
		s.loadDescendants()
	}
	nativeResume := resume && s.timeline.native
	beforeRepair := s.seq
	if err := p.repair(); err != nil {
		return err
	}
	if nativeResume && (lastType != "session/end-seed" || s.seq != beforeRepair) {
		if err := s.recordLocked("session/end-seed", map[string]any{}, false); err != nil {
			return err
		}
	}
	for index := len(s.queue) - 1; index >= 0; index-- {
		if s.queue[index].message.Source["kind"] == "goal" {
			discard := nextTurnSplice(index, 1)
			discard.Outcome = "canceled"
			if err := s.recordLocked("agent/inbox/spliced", discard, false); err != nil {
				return err
			}
			s.queue = slices.Delete(s.queue, index, index+1)
		}
	}
	if interruptedCompaction && !nativeResume {
		// An inherited opening marker belongs to the terminated process.
		if err := s.recordLocked("session/end-seed", map[string]any{}, false); err != nil {
			return err
		}
	}
	s.timeline.cacheCreated(rows)
	if err := s.initTeam(rows, resume); err != nil {
		return err
	}
	if err := s.initializePermissions(permissionMode, materialized); err != nil {
		return err
	}
	if nativeResume {
		selected := sdkModelSelection{Provider: s.routeOwner().provider, Model: s.activeModel(), ReasoningEffort: s.controls.ReasoningEffort}
		if selected != previous {
			if err := s.recordLocked("model/selection", selected, true); err != nil {
				return err
			}
			s.requests.pendingModel = &selected
		}
	}
	return nil
}

func (p *sdkProjection) apply(event sdkEvent) error {
	if event.Type == "todo/write" || p.session.runtime != nil && p.session.runtime.progress.tasks != nil {
		if err := p.session.tasks.Apply(event.Type, event.Data); err != nil {
			return harness.Code("session_corrupt")
		}
	}
	switch event.Type {
	case "todo/write":
		if !p.open.stepActive || !p.open.answered {
			return harness.Code("session_corrupt")
		}
		return nil
	case "goal/change":
		return p.session.goal.fold(event.Data)
	case "plan/mode":
		if err := p.session.plan.fold(event); err != nil {
			return err
		}
		if p.open.turn != 0 && !p.open.stepActive {
			p.open.planNarration = sdkPlanNarration(p.session.plan.active)
		}
		return nil
	case "agent/inbox/spliced":
		return p.splice(event.Data)
	case "turn/start", "step/start", "step/end", "turn/end":
		return p.lifecycle(event)
	case "assistant/message", "assistant/attempt", "tool/call", "tool/result":
		return p.stepMessage(event)
	case "request/header", "request/context":
		return p.requestEvent(event)
	case "agent-preset/selected":
		if !p.session.timeline.native {
			return harness.Code("session_corrupt")
		}
		return nil
	case "model/selection":
		if p.session.timeline.native {
			return p.session.requests.restoreModelSelection(event)
		}
		return harness.Code("session_corrupt")
	case "llm/retry", "llm/retry-started":
		return p.restoreRetry(event)
	case "system/message":
		data, _, err := readSystemEvent(event)
		if err != nil || !p.open.stepActive || p.open.answered || p.open.turn != data.Turn || p.open.step != data.Step {
			return harness.Code("session_corrupt")
		}
		return nil
	case "developer/message":
		data, err := readSDKDeveloper(event)
		if err != nil || !p.open.stepActive || p.open.answered || data.Turn != p.open.turn || data.Step != p.open.step {
			return harness.Code("session_corrupt")
		}
		return p.session.requests.toolHistory.admit(event.Seq, data)
	case "workspace-root/change":
		cwd, err := sdkReadWorkspaceRoot(event.Data)
		if err == nil {
			p.session.directory.current = cwd
		}
		return err
	case "user/message":
		if op, ok := event.SurfaceOp.(map[string]any); ok {
			if !p.session.compacted || op["op"] != "replace" {
				return harness.Code("session_corrupt")
			}
			p.session.forgetDirectorySnapshot(event.SourceEventSeqs)
			return nil // Standalone summary replacements are validated by the surface fold.
		}
		if p.session.timeline.native && p.open.claim != nil && p.open.step == 1 {
			var message struct{ ID string }
			if json.Unmarshal(event.Data, &message) == nil && message.ID == p.open.claim.message.ID {
				return p.addUser(event.Data, 0)
			}
		}
		return p.addContext(event)
	case "compaction/start", "compaction/end":
		var lifetime sdkCompactLifetime
		if json.Unmarshal(event.Data, &lifetime) != nil ||
			lifetime.Turn != nil && (p.open.answered || *lifetime.Turn != p.open.turn) {
			return harness.Code("session_corrupt")
		}
		return nil
	case "compaction/prune":
		if p.open.turn == 0 || p.open.answered {
			return harness.Code("session_corrupt")
		}
		p.session.requests.seriesPending = true
		return nil
	case "hook/invoked", "hook/result":
		return p.open.observeHook(event)
	case "deliverables/presented":
		// A presentation is evidence about a live invocation. Do not stat
		// the files again during recovery. They may have moved since then.
		var fact struct {
			Turn   int
			CallID string
			Files  []struct{ Path string }
		}
		if json.Unmarshal(event.Data, &fact) != nil || !p.open.stepActive || p.open.turn != fact.Turn || len(fact.Files) == 0 {
			return harness.Code("session_corrupt")
		}
		call := p.open.tools.pending(fact.CallID)
		if call == nil || call.started == 0 || call.call.Function.Name != "present" {
			return harness.Code("session_corrupt")
		}
		for _, file := range fact.Files {
			if file.Path == "" {
				return harness.Code("session_corrupt")
			}
		}
		return nil
	case "approval/asked", "approval/decided":
		if !p.open.stepActive || !p.open.answered {
			return harness.Code("session_corrupt")
		}
		return nil
	case "permission/preset", "sandbox/mode", "approval/policy":
		return p.session.permissions.fold(event, p.session.child != nil)
	case "subagent/descriptor":
		if p.session.child == nil || event.Seq > p.session.child.descriptorSeq {
			return harness.Code("session_corrupt")
		}
		return nil
	case "team/task", "team/mode", "team/member", "team/message/queued", "team/message/delivered":
		return nil
	case "subagent/catalog":
		p.session.children.restore(event.Data)
		return nil
	case "session/end-seed":
		var seed struct{ Inherited bool }
		if json.Unmarshal(event.Data, &seed) != nil {
			return harness.Code("session_corrupt")
		}
		if seed.Inherited {
			p.open.pending, p.interrupted = nil, nil
			if c := p.session.child; c != nil && c.descriptorSeq > event.Seq {
				p.enterFork()
			}
		}
		return nil
	// Nested PTC calls already have an owner. Only the outer result belongs
	// in model history; never evaluate the source again during recovery.
	case "tool/ptc-dispatch-start", "tool/ptc-dispatch",
		"tool-workflow/run-start", "tool-workflow/run-end", "tool-workflow/agent-start", "tool-workflow/agent-end":
		return nil
	case "command/run", "command/done", "feedback/record", "compaction/summary", "image/offload",
		"session-log-deepseek/delivery-accepted", "session/title", "session/title-llm-request", "job/registered", "job/settled":
		return nil
	default:
		if p.session.timeline.native && event.Ignorable {
			return nil
		}
		return harness.Code("session_corrupt")
	}
}

func (p *sdkProjection) addUser(data json.RawMessage, afterRevision int) error {
	corrupt := harness.Code("session_corrupt")
	var user sdkUserMessage
	if json.Unmarshal(data, &user) != nil || p.open.claim == nil || p.open.claim.message.ID != user.ID ||
		p.open.step != 1 || !p.open.stepActive || afterRevision < p.lastInput || afterRevision > p.revision {
		return corrupt
	}
	// A returned working-directory or plan notice is now a queued turn.
	// The original admission checked its source. Match that input exactly.
	content, valid := user.text()
	if !valid || content != p.open.claim.prompt || !reflect.DeepEqual(user, p.open.claim.message) {
		return corrupt
	}
	if p.open.steered {
		if len(p.open.notices) == 0 || !reflect.DeepEqual(p.open.notices[0], user) {
			return corrupt
		}
		p.open.notices = p.open.notices[1:]
		p.open.steered = false
	}
	if user.Source["kind"] == "goal" {
		if !p.session.goal.accepts(user.Source) {
			return corrupt
		}
		p.session.goal.rounds++
	}
	p.lastInput = afterRevision
	if committed, found := p.byID[user.ID]; found {
		first := slices.IndexFunc(committed.Messages, func(msg harness.Message) bool { return !msg.SDKContext })
		if committed.Revision != p.lastInput+1 || first < 0 ||
			committed.Messages[first].Role != "user" || committed.Messages[first].Content != content ||
			!reflect.DeepEqual(committed.Messages[first].UserContent, user.modelMessage().UserContent) {
			return corrupt
		}
		delete(p.byID, user.ID)
		p.lastInput++
		p.open.committed = committed.Revision
	} else {
		p.open.afterRevision = afterRevision
		p.open.messages = append(p.open.beforePrompt, user.modelMessage())
	}
	p.open.beforePrompt = nil
	p.open.claim = nil
	return nil
}

func (p *sdkProjection) splice(data json.RawMessage) error {
	s := p.session
	var splice sdkInboxSplice
	if json.Unmarshal(data, &splice) != nil || splice.Inserted == nil {
		return harness.Code("session_corrupt")
	}
	// remove + followup is the sole exception to admission uniqueness
	// here. Only the adjacent, byte-equivalent message can re-enter.
	previous := p.returningSchedule
	p.returningSchedule = nil
	if splice.Outcome == "canceled" && splice.RemovedCount == 1 && len(splice.Inserted) == 0 && splice.Start >= 0 {
		if m, ok := s.scheduleAt(splice.Target, splice.Start); ok {
			p.returningSchedule = &m
			s.removeScheduleLocked(splice.Target, splice.Start)
			return nil
		}
	}
	if splice.Target == "next-step" {
		return p.spliceNotices(splice)
	}
	if splice.Target != "next-turn" {
		return harness.Code("session_corrupt")
	}
	if splice.Outcome == "canceled" {
		if splice.RemovedCount != 1 || len(splice.Inserted) != 0 || splice.Start < 0 || splice.Start >= len(s.queue) ||
			s.queue[splice.Start].message.Source["kind"] != "goal" && !jobNotice(s.queue[splice.Start].message.Source) {
			return harness.Code("session_corrupt")
		}
		s.queue = slices.Delete(s.queue, splice.Start, splice.Start+1)
		return nil
	}
	if splice.Outcome != "" {
		return harness.Code("session_corrupt")
	}
	if splice.RemovedCount == 1 && splice.Start == 0 && len(splice.Inserted) == 0 && len(s.queue) > 0 &&
		p.open.turn != 0 && p.open.step == 0 && (p.open.claim == nil || p.open.steered) {
		// The original claims next-step before next-turn. The explicitly
		// queued turn becomes the prompt, the earlier messages stay in front.
		job := s.queue[0]
		p.open.claim, p.open.steered = &job, false
		p.open.pending = append(p.open.pending, job)
		s.queue = s.queue[1:]
		return nil
	}
	if splice.RemovedCount != 0 || len(splice.Inserted) == 0 {
		return harness.Code("session_corrupt")
	}
	if splice.Start == 0 {
		switch {
		case p.open.pending.matches(splice.Inserted):
			s.queue = append(p.open.pending, s.queue...)
			p.open.pending, p.open.notices, p.open.claim, p.open.steered = nil, nil, nil, false
			return nil
		case p.interrupted.matches(splice.Inserted):
			s.queue = append(p.interrupted, s.queue...)
			p.interrupted = nil
			return nil
		}
	}
	if len(splice.Inserted) != 1 {
		return harness.Code("session_corrupt")
	}
	user := splice.Inserted[0]
	prompt, valid := user.prompt()
	if !valid {
		return harness.Code("session_corrupt")
	}
	if (p.admitted[user.ID] && !reflect.DeepEqual(previous, &user)) || splice.Start != len(s.queue) || p.interrupted != nil {
		return harness.Code("session_corrupt")
	}
	p.admitted[user.ID] = true
	s.queue = append(s.queue, sdkJob{prompt: prompt, message: user})
	return nil
}

func (p *sdkProjection) lifecycle(event sdkEvent) error {
	s := p.session
	var boundary struct {
		Turn   int `json:"turn"`
		Step   int `json:"step"`
		Reason struct {
			Kind string `json:"kind"`
		} `json:"reason"`
	}
	if json.Unmarshal(event.Data, &boundary) != nil || boundary.Turn <= 0 {
		return harness.Code("session_corrupt")
	}
	if event.Type == "turn/start" && p.open.turn == 0 && p.interrupted == nil &&
		(boundary.Turn == s.turn+1 || s.turn == 0 && boundary.Turn <= p.revision+1) {
		s.turn = boundary.Turn
		p.open = sdkOpenTurn{turn: boundary.Turn}
		return nil
	}
	if p.open.turn != boundary.Turn {
		return harness.Code("session_corrupt")
	}
	switch {
	case event.Type == "step/start" && !p.open.stepActive && boundary.Step == p.open.step+1:
		if p.open.partialStep {
			return harness.Code("session_corrupt")
		}
		p.open.pending = nil
		p.open.step = boundary.Step
		p.open.stepActive = true
	case event.Type == "step/end" && p.open.stepActive && boundary.Step == p.open.step && !p.open.tools.unsettled():
		if s.timeline.native && len(p.open.notices) != 0 {
			// V4 may end after step/start but before all user/message
			// rows. A repair can close that step only as interrupted.
			if p.open.answered {
				return harness.Code("session_corrupt")
			}
			p.open.partialStep = true
		}
		p.open.stepActive = false
		p.open.answered = false
		p.open.retry = sdkRetryProgress{}
		p.open.tools = nil
		p.open.planNarration = ""
		p.open.allowHookInput = false
	case event.Type == "turn/end" && !p.open.stepActive && boundary.Reason.Kind != "":
		if boundary.Reason.Kind == "interrupted" {
			p.interrupted = p.open.pending
		} else if p.open.partialStep {
			return harness.Code("session_corrupt")
		}
		p.finish()
	default:
		return harness.Code("session_corrupt")
	}
	return nil
}

func (p *sdkProjection) stepMessage(event sdkEvent) error {
	var at sdkStepBoundary
	corrupt := harness.Code("session_corrupt")
	if json.Unmarshal(event.Data, &at) != nil || !p.open.stepActive || p.open.retry.waiting || p.open.turn != at.Turn || p.open.step != at.Step {
		return corrupt
	}
	switch event.Type {
	case "assistant/attempt":
		var data struct {
			Stream []harness.AssistantStreamRecord `json:"stream"`
		}
		if p.open.answered || event.SurfaceOp != nil || len(event.SourceEventSeqs) != 0 || json.Unmarshal(event.Data, &data) != nil || data.Stream == nil {
			return corrupt
		}
	case "assistant/message":
		var data sdkAssistant
		if p.open.answered || event.SurfaceOp != "append" || json.Unmarshal(event.Data, &data) != nil {
			return corrupt
		}
		message, err := data.response()
		if err != nil {
			return err
		}
		p.open.answered = true
		p.open.tools = newSDKStepTools(message.ToolCalls)
		if p.open.committed != 0 {
			p.open.replay = append(p.open.replay, harness.ReplayForAssistant(message))
		}
		p.open.addHistory(message)
	case "tool/call":
		var data sdkToolCall
		if json.Unmarshal(event.Data, &data) != nil {
			return corrupt
		}
		call := p.open.tools.pending(data.CallID)
		if call == nil || call.started != 0 || call.call.Function.Name != data.Name || call.call.Function.Arguments != data.Arguments {
			return corrupt
		}
		call.started = event.Seq
	case "tool/result":
		data, message, err := readSDKToolResult(event.Data)
		if err != nil {
			return err
		}
		call := p.open.tools.pending(data.Message.Source.CallID)
		if call == nil || event.SurfaceOp != "append" || !call.acceptsResult(event.SourceEventSeqs, data.Error) {
			return corrupt
		}
		call.settled = true
		p.open.addHistory(message)
	}
	return nil
}

func (turn *sdkOpenTurn) addHistory(messages ...harness.Message) {
	if turn.messages != nil {
		turn.messages = append(turn.messages, messages...)
	}
}

func (p *sdkProjection) finish() {
	if p.open.messages != nil {
		p.session.history = append(p.session.history, harness.SDKHistoryInput{AfterRevision: p.open.afterRevision, Messages: p.open.messages})
	}
	if p.open.committed != 0 && len(p.open.replay) > 0 {
		p.session.replay[p.open.committed] = p.open.replay
	}
	p.open = sdkOpenTurn{}
}

func (p *sdkProjection) repair() error {
	s := p.session
	timestamp := s.lastTime
	if p.open.stepActive {
		at := sdkStepBoundary{Turn: p.open.turn, Step: p.open.step}
		results, err := s.repairToolResults(at, p.open.tools, timestamp, false)
		if err != nil {
			return err
		}
		p.open.addHistory(results...)
		if _, err := s.recordEventLocked("step/end", at, false, timestamp, 0); err != nil {
			return err
		}
	}
	if p.open.turn != 0 {
		data := map[string]any{"turn": p.open.turn, "reason": map[string]string{"kind": "interrupted"}}
		if _, err := s.recordEventLocked("turn/end", data, false, timestamp, 0); err != nil {
			return err
		}
		p.interrupted = p.open.pending
		p.finish()
	}
	if p.interrupted != nil {
		if err := s.recordLocked("agent/inbox/spliced", nextTurnSplice(0, 0, p.interrupted.messages()...), false); err != nil {
			return err
		}
		s.queue = append(p.interrupted, s.queue...)
	}
	return nil
}

func (user sdkUserMessage) prompt() (string, bool) {
	if user.Source["kind"] == "goal" {
		id, valid := user.Source["goalId"].(string)
		revision, revisionOK := user.Source["revision"].(float64)
		round, roundOK := user.Source["round"].(float64)
		if len(user.Source) != 4 || !valid || id == "" || !revisionOK || !roundOK || !sdkPositiveInteger(revision) || !sdkPositiveInteger(round) {
			return "", false
		}
		return user.text()
	}
	if user.Source["kind"] == "schedule" && len(user.Source) == 1 {
		return user.text()
	}
	if user.Source["kind"] != "user" && !validChildSource(user.Source) && !jobNotice(user.Source) {
		return "", false
	}
	for _, value := range user.Source {
		if _, ok := value.(string); !ok && value != nil {
			return "", false
		}
	}
	return user.text()
}

func (user sdkUserMessage) text() (string, bool) {
	if !sdkUserID.MatchString(user.ID) && !sdkLegacyMessageID.MatchString(user.ID) || user.Role != "user" {
		return "", false
	}
	if user.Source["kind"] == "user" {
		if user.Content == nil {
			return "", false
		}
		var text strings.Builder
		for _, block := range user.Content {
			switch block.Type {
			case "text":
				if block.Text == nil {
					return "", false
				}
				text.WriteString(*block.Text)
			case "image":
				if block.Attachment == nil || !block.Attachment.Valid() {
					return "", false
				}
			}
		}
		return text.String(), true
	}
	text, hasImage, valid := harness.UserContentText(user.Content)
	return text, valid && !hasImage
}
