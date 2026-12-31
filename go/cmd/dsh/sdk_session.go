package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dsh-lesson/harness"
	"dsh-lesson/internal/account"
	"dsh-lesson/internal/commands"
	"dsh-lesson/internal/delivery"
	"dsh-lesson/internal/progress"
	"dsh-lesson/internal/project"
	"dsh-lesson/internal/ptc"
	"dsh-lesson/internal/team"
	"dsh-lesson/internal/title"
)

var sdkSessionID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func validSDKSession(id string) bool { return sdkSessionID.MatchString(id) }

type sdkBlock = harness.UserBlock

type sdkUserMessage struct {
	ID      string         `json:"id"`
	Role    string         `json:"role"`
	Content []sdkBlock     `json:"content"`
	Source  map[string]any `json:"source"`
}

type sdkJob struct {
	prompt  string
	message sdkUserMessage
}

type sdkTurnInput struct {
	sdkJob
	stepCount int
	proposal  *sdkStepProposal
	steered   bool
	plan      sdkPlanView
}

type sdkSession struct {
	officeActive     atomic.Bool
	clock            sdkClock
	observe          func(string, sdkEvent) error
	observeChunk     func(map[string]any)
	choice           atomic.Pointer[sdkChoice]
	nextChoice       *sdkChoice // guarded by mu
	program          ptc.Owner
	delivery         *delivery.Log
	title            title.State
	board            *team.Board
	tasks            progress.Tasks
	chain            progress.Chain
	skillHistory     skillHistory
	instructionState instructionState
	observations     project.Observations
	children         sdkChildren
	child            *sdkChild
	id               string
	runtime          *sdkRuntime
	timeline         *sdkTimeline

	mu                   sync.Mutex
	queue                []sdkJob
	jobWakes             int
	jobPending           map[string]bool
	stepReady            chan struct{} // Closed only after a next-step insertion is committed.
	idle                 chan struct{} // Non-nil owns one active generation.
	failure              error
	seq                  int
	lastTime             int64
	turn                 int
	history              []harness.SDKHistoryInput
	replay               map[int][]harness.AssistantReplay
	directory            sdkDirectory
	maintenance          chan struct{}
	wakeAfterMaintenance bool
	compacted            bool
	offloaded            bool
	controls             harness.GenerationControls
	requests             sdkRequestState
	system               sdkSystemState
	bash                 sdkBash
	permissions          sdkPermissions
	goal                 sdkGoalState
	plan                 sdkPlanState
	turnCancel           context.CancelFunc
	promptContext        context.Context
}

func newSDKMessageID() (string, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", harness.Code("message_id_failed")
	}
	return "msg-" + hex.EncodeToString(bytes[:]), nil
}

func (r *sdkRuntime) admit(id json.RawMessage, method string, raw json.RawMessage, pending *sdkAdmissionBatch) error {
	values, _ := object(raw)
	sessionID, _ := nonemptyString(values["sessionId"])
	query := method == "session/query"
	var rawBlocks []json.RawMessage
	var input []sdkInputBlock
	var prompt string
	var err error
	if query {
		const invalidQuery = "session/query requires a non-empty sessionId and contentBlocks, with an optional timeZone"
		if sessionID == "" {
			return harness.Code(invalidQuery)
		}
		for key := range values {
			switch key {
			case "sessionId", "contentBlocks", "timeZone":
			default:
				return harness.Code(invalidQuery)
			}
		}
	}
	rawZone, hasZone := values["timeZone"]
	requestedZone, stringZone := stringValue(rawZone)
	if hasZone && !stringZone {
		return harness.Code(method + " timeZone must be a string")
	}
	if query {
		if json.Unmarshal(values["contentBlocks"], &rawBlocks) != nil || len(rawBlocks) == 0 {
			return harness.Code("session/query requires a non-empty contentBlocks array")
		}
		input, prompt, err = parseSDKInput(rawBlocks, true)
		if err != nil {
			return err
		}
	}
	if r.provider == "" {
		return harness.Code(sdkNotInitialized)
	}
	if !r.sessionStorage.validID(sessionID) {
		return harness.Code("invalid_prompt")
	}
	var zone string
	if hasZone {
		zone = sdkCanonicalTimeZone(requestedZone)
		if zone == "" {
			return harness.Code("timeZone must be UTC or a valid IANA Area/Location name: " + sdkJSONString(requestedZone))
		}
	}
	firstText := firstSDKText(input)
	var cmd commands.Command
	var native bool
	if query && firstText != nil {
		cmd, native = r.slash.Query(sessionID, *firstText)
	}
	if !native && !hasZone {
		zone = sdkProcessTimeZone()
	}
	session := r.sessions[sessionID]
	if session == nil {
		var err error
		session, err = r.openSession(sessionID, false, "")
		if err != nil {
			return err
		}
	}
	if !query {
		if err := decodeSDKPromptBlocks(values["contentBlocks"], &rawBlocks); err != nil {
			return err
		}
		input, prompt, err = parseSDKInput(rawBlocks, false)
		if err != nil {
			return err
		}
	}
	if native {
		for _, block := range input {
			if block.Text != firstText && block.upload == nil {
				return harness.Code("Native SDK commands require one text block and optional encoded image blocks")
			}
		}
		var uploads []sdkInputBlock
		for _, block := range input {
			if block.upload != nil {
				uploads = append(uploads, block)
			}
		}
		return r.runCommand(sdkCommandRequest{id: id}, session, cmd, uploads, nil, pending)
	}
	for _, block := range input {
		if block.admissionError != nil {
			return block.admissionError
		}
	}
	hasUploads := slices.ContainsFunc(input, func(block sdkInputBlock) bool { return block.upload != nil })
	r.deferSDKAdmission(pending, id, hasUploads, func() error {
		if r.ctx.Err() != nil {
			return harness.Code("SDK server is shutting down")
		}
		blocks, err := publishSDKInput(r.images, input, r.imageLimits)
		if err != nil {
			return err
		}
		return session.admitPrompt(id, method, zone, prompt, blocks)
	})
	return nil
}

type sdkAdmissionBatch struct {
	requests     []func()
	text, images []func()
}

func (batch *sdkAdmissionBatch) flush() {
	for _, start := range batch.requests {
		start()
	}
	for _, start := range batch.text {
		start()
	}
	for _, start := range batch.images {
		start()
	}
	clear(batch.text)
	clear(batch.images)
	clear(batch.requests)
	batch.requests = batch.requests[:0]
	batch.text = batch.text[:0]
	batch.images = batch.images[:0]
}

// Advance preparation after all currently readable frames have entered their
// handlers. Text jobs retain their order. Image preparation can perform IO
// without holding the stdio reader or the session lock.
func (r *sdkRuntime) deferSDKAdmission(pending *sdkAdmissionBatch, id json.RawMessage, hasUploads bool, admit func() error) {
	work := func() {
		if err := admit(); err != nil {
			r.conn.failure(id, err.Error())
		}
	}
	if hasUploads {
		pending.images = append(pending.images, func() { r.work.Go(work) })
	} else {
		pending.text = append(pending.text, work)
	}
}

func (s *sdkSession) admitPrompt(id json.RawMessage, method, zone, prompt string, blocks []sdkBlock) error {
	messageID, err := newSDKMessageID()
	if err != nil {
		return err
	}
	source := map[string]any{"kind": "user"}
	if zone != "" {
		source["clientTimeZone"] = zone
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runtime.ctx.Err() != nil {
		return harness.Code("SDK server is shutting down")
	}
	message := sdkUserMessage{ID: messageID, Role: "user", Content: blocks, Source: source}
	receipt := map[string]string{"messageId": messageID}
	if method == "session/query" {
		receipt["kind"] = "prompt"
	}
	if err := s.recordLocked("agent/inbox/spliced", nextTurnSplice(len(s.queue), 0, message), true); err != nil {
		var conflict nativeCreationConflict
		if errors.As(err, &conflict) {
			return s.rejectNativeCreationLocked(id, receipt, message, conflict)
		}
		return err
	}
	s.runtime.conn.result(id, receipt)
	s.queueAdmittedLocked(message, prompt)
	return nil
}

func (s *sdkSession) queueAdmittedLocked(message sdkUserMessage, prompt string) {
	s.queue = append(s.queue, sdkJob{prompt: prompt, message: message})
	if s.maintenance != nil {
		s.wakeAfterMaintenance = true
	}
	s.kickLocked()
}

// Notify the failed turn in memory and leave its events for the close drain.
func (s *sdkSession) rejectNativeCreationLocked(id json.RawMessage, receipt map[string]string, message sdkUserMessage, conflict nativeCreationConflict) error {
	publish := func(kind string, data any) error {
		event, err := newSDKEvent(s.seq+1, kind, data)
		if err != nil {
			return err
		}
		if err := encodeNativeSDKEvent(&s.timeline.nativePending, event); err != nil {
			return err
		}
		return s.acceptEventLocked(event, true)
	}
	if err := publish("agent/inbox/spliced", nextTurnSplice(0, 0, message)); err != nil {
		return err
	}
	s.runtime.conn.result(id, receipt)
	s.statusLocked("running")
	defer s.statusLocked("idle")
	s.turn++
	if err := publish("turn/start", map[string]int{"turn": s.turn}); err != nil {
		return err
	}
	if err := publish("agent/inbox/spliced", nextTurnSplice(0, 1)); err != nil {
		return err
	}
	if err := publish("agent/inbox/spliced", nextTurnSplice(0, 0, message)); err != nil {
		return err
	}
	return publish("turn/end", map[string]any{"turn": s.turn, "reason": map[string]any{"kind": "error",
		"error": map[string]string{"code": "UNKNOWN", "message": conflict.Error()}}})
}

func (s *sdkSession) kickLocked() {
	if s.idle != nil || s.maintenance != nil || s.failure != nil || s.runtime.ctx.Err() != nil {
		return
	}
	first := s.nextTurnInputLocked()
	if first.message.ID == "" && !(s.runtime.goals.driver && s.goal.armed) {
		return
	}
	s.idle = make(chan struct{})
	// A subsequent plan command belongs to this open turn even before the
	// pre-step worker finishes assembling the first request.
	s.plan.open = first.message.ID != ""
	s.statusLocked("running")
	s.runtime.work.Add(1)
	go s.drain(first)
}

func (s *sdkSession) nextTurnInputLocked() sdkTurnInput {
	notices := s.directory.notices
	input := sdkTurnInput{stepCount: len(notices), plan: s.plan.view()}
	if len(s.queue) != 0 {
		input.sdkJob = s.queue[0]
	} else if job, ok := steeredSDKJob(notices); ok {
		input.sdkJob, input.steered = job, true
	}
	return input
}

func steeredSDKJob(messages []sdkUserMessage) (sdkJob, bool) {
	for _, message := range messages {
		if message.Source["kind"] == "user" || validChildSource(message.Source) {
			prompt, valid := message.prompt()
			return sdkJob{prompt: prompt, message: message}, valid
		}
	}
	return sdkJob{}, false
}

func (s *sdkSession) notification(method string, params map[string]any) {
	params["sessionId"] = s.id
	s.runtime.conn.frame(map[string]any{"jsonrpc": "2.0", "method": method, "params": params}, true)
}

func (s *sdkSession) recordLocked(kind string, data any, publish bool) error {
	_, err := s.recordEventLocked(kind, data, publish, 0, 0)
	return err
}

func (s *sdkSession) recordEventLocked(kind string, data any, publish bool, timestamp int64, source int) (sdkEvent, error) {
	if s.failure != nil {
		return sdkEvent{}, s.failure
	}
	event, err := newSDKEvent(s.seq+1, kind, data)
	if err != nil {
		s.failure = err
		return sdkEvent{}, err
	}
	if timestamp != 0 {
		event.Time = timestamp
	}
	if source != 0 {
		event.SourceEventSeqs = []int{source}
	}
	return event, s.appendLocked(sdkEventRow{Event: event}, publish)
}

func newSDKEvent(seq int, kind string, data any) (sdkEvent, error) {
	payload, err := json.Marshal(data)
	if err != nil {
		return sdkEvent{}, harness.Code("session_corrupt")
	}
	event := sdkEvent{Seq: seq, Time: time.Now().UnixMilli(), Type: kind, Data: payload}
	if kind == "user/message" || kind == "assistant/message" || kind == "tool/result" || kind == "system/message" || kind == "developer/message" {
		event.SurfaceOp = "append"
	}
	return event, nil
}

func (s *sdkSession) appendLocked(row sdkEventRow, publish bool) error {
	if s.failure != nil {
		return s.failure
	}
	if err := s.timeline.append(row); err != nil {
		var conflict nativeCreationConflict
		if !errors.As(err, &conflict) {
			s.failure = err
		}
		return err
	}
	for _, event := range row.events() {
		if err := s.acceptEventLocked(event, publish); err != nil {
			s.failure = err
			return err
		}
	}
	return nil
}

func (s *sdkSession) acceptEventLocked(event sdkEvent, publish bool) error {
	s.seq, s.lastTime = event.Seq, event.Time
	s.clock.observe(event)
	s.observeTitle(event, true)
	s.observeDelivery(event)
	if event.Type == "user/message" && (len(s.jobPending) > 0 || s.jobWakes > 0) {
		var m sdkUserMessage
		if json.Unmarshal(event.Data, &m) == nil {
			if jobNotice(m.Source) {
				delete(s.jobPending, m.ID)
			}
			if m.Source["kind"] == "user" {
				s.jobWakes = 0
			}
		}
	}
	if s.runtime != nil && s.runtime.progress.tasks != nil {
		if err := s.tasks.Apply(event.Type, event.Data); err != nil {
			return harness.Code("session_corrupt")
		}
	}
	if !publish {
		return nil
	}
	return s.publishEventLocked(event)
}

// Already committed events may be held until a related generation is
// published. Notifying them must never move the write cursor backwards.
func (s *sdkSession) publishEventLocked(event sdkEvent) error {
	if s.observe != nil {
		return s.observe(s.id, event)
	}
	if s.timeline.native {
		wire, err := offsetSDKEvent(event, -1)
		if err != nil {
			return err
		}
		event = wire
	}
	s.notification("session.event", map[string]any{"event": event})
	return nil
}

func (s *sdkSession) replayRecords() ([]harness.Record, error) {
	if s.timeline.native {
		return nil, nil
	}
	return s.runtime.app.Replay(s.id)
}

func (s *sdkSession) event(kind string, data any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.recordLocked(kind, data, true)
}

func (s *sdkSession) statusLocked(status string) {
	s.notification("session.status", map[string]any{"status": status})
}

func (s *sdkSession) drain(first sdkTurnInput) {
	defer s.runtime.work.Done()
	if s.child != nil {
		defer s.finishChild()
		// Never wait for an external command while the parent holds its
		// admission mutex. This child owns the next input prefix.
		if s.hasHook(sessionStart) {
			err := s.onSessionStart(s.child.resumed)
			s.mu.Lock()
			if err != nil {
				s.failure = err
			}
			first.stepCount = len(s.directory.notices)
			s.mu.Unlock()
		}
		s.childHook(subagentStart)
	}
	stop := false
	for {
		s.mu.Lock()
		s.adoptChoiceLocked()
		input := first
		first = sdkTurnInput{}
		if input.message.ID == "" {
			input = s.nextTurnInputLocked()
		}
		if input.message.ID == "" && !stop && s.failure == nil {
			s.settleGoalQueriesLocked()
			if err := s.driveGoalLocked(); err != nil {
				s.failure = err
			}
			input = s.nextTurnInputLocked()
		}
		if stop || input.message.ID == "" || s.runtime.ctx.Err() != nil || s.failure != nil {
			s.plan.open = false
			s.statusLocked("idle")
			s.settleGoalQueriesLocked()
			close(s.idle)
			s.idle = nil
			s.mu.Unlock()
			return
		}
		turn := s.turn + 1
		if s.recordLocked("turn/start", map[string]int{"turn": turn}, true) != nil {
			s.mu.Unlock()
			continue // The write failure makes the next iteration settle the barrier.
		}
		if s.hasHook(userPromptSubmit) {
			batch, err := s.takeHookBatchLocked(input.stepCount)
			if err != nil {
				s.failure = err
				s.mu.Unlock()
				continue
			}
			input.proposal = batch
		}
		if !input.steered {
			if s.recordLocked("agent/inbox/spliced", nextTurnSplice(0, 1), true) != nil {
				s.mu.Unlock()
				continue
			}
			s.queue[0] = sdkJob{}
			s.queue = s.queue[1:]
		}
		if input.message.Source["kind"] == "user" {
			s.jobWakes = 0
		}
		s.turn = turn
		s.plan.open = true
		parent := s.runtime.ctx
		if s.promptContext != nil {
			parent = s.promptContext
		}
		if s.child != nil && s.child.flow != nil {
			parent = s.child.flow.ctx
		}
		var ctx context.Context
		var cancel context.CancelFunc
		if s.routeOwner().provider == account.ProviderName && s.routeOwner().account != nil {
			ctx, cancel = s.routeOwner().account.BindTask(parent)
		} else {
			ctx, cancel = context.WithCancel(parent)
		}
		s.turnCancel = cancel
		s.mu.Unlock()

		stop = s.run(ctx, turn, input) || errors.Is(context.Cause(ctx), account.ErrSignedOut)
		cancel()
		s.mu.Lock()
		s.turnCancel = nil
		s.mu.Unlock()
	}
}

func (s *sdkSession) run(ctx context.Context, turn int, job sdkTurnInput) (refusedSwitch bool) {
	at := sdkStepBoundary{Turn: turn}
	var entered bool
	var stepTools sdkStepTools
	var touched []string
	var history []harness.Message
	var baseRevision int
	var retries sdkStepRetry
	var input harness.SDKStepInput
	var final *string
	isGoal := job.message.Source["kind"] == "goal"
	compactedHistory, projectionErr := s.compactedHistory()
	observe := func(event harness.Event, revision int) error {
		switch event.Type {
		case "model.request":
			if err := ctx.Err(); err != nil {
				return err
			}
			retries = sdkStepRetry{}
			if at.Step != 0 {
				if err := s.event("step/end", at); err != nil {
					return err
				}
				at.Step = 0
				if err := s.queueInstructions(ctx, touched); err != nil {
					return err
				}
				touched = nil
			}
			next := sdkStepBoundary{Turn: turn, Step: event.Round}
			stepTools = nil
			adapter := s.stepModel()
			projected, err := s.compactBeforeStep(turn)
			if err != nil {
				return err
			}
			var started bool
			proposal, err := s.proposeStep(ctx, next, job)
			if err != nil {
				return err
			}
			input, started, err = s.startSDKStep(ctx, next, revision, job, proposal)
			if !started {
				at.Step = 0
				return err
			}
			at = next
			input.Model = adapter
			input.History = projected
			history = append(history, input.BeforePrompt...)
			if next.Step == 1 {
				prompt := job.message.modelMessage()
				input.Prompt = &prompt
				entered = true
				baseRevision = revision
				history = append(history, prompt)
			}
			history = append(history, input.AfterPrompt...)
			if err != nil {
				return err
			}
			if projectionErr != nil {
				return projectionErr
			}
		case "tool.request":
			if s.child != nil {
				s.child.omitClosing = false
			}
			call := stepTools.pending(event.CallID)
			if call == nil || call.started != 0 {
				return harness.Code("session_corrupt")
			}
			return s.writeToolStart(at, call)
		case "tool.result":
			call := stepTools.pending(event.CallID)
			if call == nil || call.started == 0 {
				return harness.Code("session_corrupt")
			}
			message := harness.Message{Role: "tool", Content: event.Text, ToolCallID: event.CallID, IsError: event.Code != ""}
			settled := sdkSettledTool{call: call, message: message}
			if output := event.ToolOutput; output != nil {
				settled.message.ToolContent = output.Blocks
				settled.message.IsError = settled.message.IsError || output.IsError
				settled.path = output.Path
				settled.meta = output.Meta
				settled.activation = output.Activation
			}
			if event.Code != "" {
				name := "ToolExecutionError"
				if event.Code == harness.ToolAbortedBeforeDispatch || event.Code == harness.ToolAborted {
					name = "AbortError"
				}
				settled.failure = &sdkToolError{Name: name, Code: string(event.Code)}
				if output := event.ToolOutput; output != nil && output.ErrorName != "" {
					settled.failure.Name = output.ErrorName
					if !output.OmitErrorReason {
						settled.failure.Reason = strings.TrimPrefix(event.Text, "Error: ")
					}
				}
			}
			if err := s.writeToolResult(at, settled, 0, true); err != nil {
				return err
			}
			s.captureStructured(call.call, settled.message, event.ToolOutput)
			if s.runtime.instructions != nil && !settled.message.IsError && ctx.Err() == nil {
				if path := touchedInstructionPath(call.call); path != "" {
					touched = append(touched, path)
				}
			}
			history = append(history, settled.message)
			return s.settleGoalTool(event.CallID)
		}
		return ctx.Err()
	}
	var formatter func(harness.ToolCall, harness.ToolOutput) harness.ToolOutput
	if s.runtime.spills != nil {
		s.runtime.spills.Start()
		formatter = s.formatTool
	}
	var repeat func(harness.ToolCall, harness.Code, bool) error
	if s.runtime.progress.repeat != nil {
		repeat = s.repetition
	}
	app := s.runtime.app
	if s.timeline.native {
		app.Journal = harness.Journal{}
		app.Audit = false
	}
	app.Registry = s.toolRegistry(job.message)
	header := s.requestHeader(app.Registry.Definitions())
	if choice := s.choice.Load(); choice != nil {
		app.Model = choice.model
	}
	if model := s.activeModel(); s.child != nil && s.child.flow != nil {
		app.Model = harness.BindMessagesModel(app.Model, model, s.routeOwner().imagePolicy(model))
	}
	app.Model = harness.BindMessagesControls(app.Model, header.Config.GenerationControls)
	app.Model = s.withDelivery(harness.BindMessagesSessionID(app.Model, s.id))
	app.Model = harness.BindMessagesStream(app.Model, s.observeChunk)
	var beforeTool harness.SDKToolGate
	var afterTool harness.SDKToolReviewer
	if s.runtime.approval.bashLocal && len(s.runtime.approval.hooks[preToolUse]) != 0 {
		beforeTool = func(ctx context.Context, call harness.ToolCall, args map[string]any) (*harness.ToolOutput, error) {
			return s.beforeTool(ctx, turn, call, args)
		}
	}
	if s.runtime.approval.bashLocal && len(s.runtime.approval.hooks[postToolUse]) != 0 {
		afterTool = func(ctx context.Context, call harness.ToolCall, text string) (harness.SDKToolReview, error) {
			return s.afterTool(ctx, turn, call, text)
		}
	}
	var maxTokensReached bool
	_, err := app.RunSDKObserved(ctx, job.prompt, s.id, harness.SDKTurn{
		MessageID: job.message.ID, History: s.history, Replay: s.replay, Observe: observe, CompactedHistory: compactedHistory,
		StepInput:        func() harness.SDKStepInput { return input },
		PendingStepInput: s.directoryPending,
		TurnStopping:     func(last bool) error { return s.stopHook(ctx, &at, last) },
		BeforeModel: func(definitions []harness.ToolDefinition) (harness.SDKRequestInput, error) {
			return s.recordRequestBoundary(s.requestHeader(definitions), at)
		},
		RetryModel: func(err error) (harness.SDKRetryAction, error) { return s.retryStep(at, err, &retries) },
		BeforeTool: s.structuredGate(beforeTool, nil), AfterTool: afterTool, FormatTool: formatter, ObserveTool: repeat, ToolContext: s.enqueueHookContext,
		Assistant: func(_ int, message harness.Message) error {
			if err := s.writeAssistant(at, message, false); err != nil {
				return err
			}
			maxTokensReached = maxTokensReached || message.MaxTokensReached
			stepTools = newSDKStepTools(message.ToolCalls)
			history = append(history, message)
			final = &message.Content
			return nil
		},
	})
	reason := map[string]any{"kind": "completed"}
	if maxTokensReached {
		reason["kind"] = "max-tokens"
	}
	if err == nil && entered {
		if s.timeline.native {
			s.history = append(s.history, harness.SDKHistoryInput{AfterRevision: baseRevision, Messages: history})
		} else {
			s.replay[baseRevision+1] = harness.ReplayForTurn(history)
		}
	}
	if err != nil {
		failure := harness.ProviderErrorFacts(err)
		refusedSwitch = failure.Code == "MODEL_SWITCH_COMPACTION_FAILED"
		if !entered && !isGoal && !job.steered && (refusedSwitch || s.runtime.ctx.Err() != nil) {
			s.mu.Lock()
			var returned sdkClaimBatch
			if job.proposal != nil {
				for _, message := range job.proposal.notices {
					text, _ := message.text()
					returned = append(returned, sdkJob{message: message, prompt: text})
				}
			}
			returned = append(returned, job.sdkJob)
			returnErr := s.recordLocked("agent/inbox/spliced", nextTurnSplice(0, 0, returned.messages()...), true)
			if returnErr == nil {
				s.queue = append(returned, s.queue...)
			}
			s.mu.Unlock()
			if returnErr != nil {
				return
			}
		}
		var attempt *harness.AssistantStreamFailure
		if errors.As(err, &attempt) {
			if attempt.Partial != nil {
				if s.writeAssistant(at, *attempt.Partial, true) != nil {
					return
				}
				final = &attempt.Partial.Content
				history = append(history, *attempt.Partial)
			} else if s.writeAssistantAttempt(at, attempt.Stream) != nil {
				return
			}
		}
		if entered {
			results, repairErr := s.repairToolResults(at, stepTools, 0, true)
			if repairErr != nil {
				return // Timeline failure is also returned through the wait barrier.
			}
			history = append(history, results...)
			s.history = append(s.history, harness.SDKHistoryInput{AfterRevision: baseRevision, Messages: history})
		}
		reason = map[string]any{"kind": "error", "error": failure}
		if s.runtime.ctx.Err() != nil {
			reason = map[string]any{"kind": "aborted", "reason": map[string]string{"kind": "disposed"}}
		} else if errors.Is(context.Cause(ctx), account.ErrSignedOut) {
			reason = map[string]any{"kind": "aborted", "reason": map[string]string{"kind": "hook", "reason": account.ErrSignedOut.Error()}}
		} else if errors.Is(err, promptBlocked) {
			reason = map[string]any{"kind": "blocked"}
		} else if ctx.Err() != nil {
			origin := "user"
			if s.child != nil {
				origin = "parent"
			}
			reason = map[string]any{"kind": "aborted", "reason": map[string]string{"kind": origin}}
		}
	}
	if at.Step != 0 {
		_ = s.event("step/end", at)
	}
	s.mu.Lock()
	_ = s.recordLocked("turn/end", map[string]any{"turn": turn, "reason": reason}, true)
	s.plan.open = false
	end, _ := reason["kind"].(string)
	if s.child != nil {
		s.child.reason, s.child.answer = end, ""
		if (end == "completed" || end == "max-tokens") && final != nil {
			s.child.answer = *final
		}
	}
	settledInput := job.message.ID
	if !entered && (refusedSwitch || s.runtime.ctx.Err() != nil) {
		settledInput = ""
	}
	s.goal.endTurn(settledInput, end, final, s.runtime.goals.driver && (end == "max-tokens" || s.runtime.ctx.Err() != nil || refusedSwitch))
	s.mu.Unlock()
	// A terminal error belongs to the turn; idle remains a barrier.
	// Out-of-band transport failures cancel the connection.
	return refusedSwitch || job.steered && !entered && err != nil
}

func (s *sdkSession) imageTool() harness.Tool {
	r := s.runtime
	return harness.ReadImageTool(r.images, s.activeModel(),
		sdkMessagesProvider(s.routeOwner().provider) && s.routeOwner().imagePolicy(s.activeModel()) != nil,
		min(r.imageLimits.maxImageBytes, r.imageLimits.maxBatchBytes), r.imageLimits.intake,
		func() string {
			s.mu.Lock()
			defer s.mu.Unlock()
			return s.directory.current
		})
}

// Capture the session, not a working directory from an earlier turn.
// The lock protects only the lookup, never a running search process.
func (s *sdkSession) searchTools() []harness.Tool {
	cfg := s.runtime.search
	if cfg == nil || os.Getenv("DSH_PROFILE") == "status-only" {
		return nil
	}
	options := *cfg
	if s.runtime.spills != nil {
		options.SaveResults = true
		options.ArchiveDir = s.archiveForRead
	}
	return options.Tools(func() string {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.directory.current
	})
}

func (s *sdkSession) boundRegistry(users ...sdkUserMessage) harness.Registry {
	registry := s.runtime.app.Registry
	if s.child != nil {
		registry, _ = harness.NewSDKRegistry(``)
	}
	if s.runtime.timed {
		registry = registry.WithTimeoutPolicy()
	}
	if s.runtime.childOptions.control && s.timeline.native && os.Getenv("DSH_PROFILE") != "status-only" {
		for _, tool := range s.controlTools() {
			registry = registry.WithTool(tool)
		}
	}
	var question string
	if len(users) > 0 && users[0].Source["kind"] == "user" && os.Getenv("DSH_WEB_SEND_QUESTION") == "1" {
		question, _ = users[0].text()
	}
	for _, tool := range s.runtime.web.Registry(s.routeOwner().provider, question) {
		registry = registry.WithTool(tool)
	}
	for _, tool := range s.runtime.mcp.Tools(s.id) {
		registry = registry.WithTool(tool)
	}
	registry = s.withTeamTools(registry)
	if s.runtime.application == "sdk" && os.Getenv("DSH_PROFILE") != "status-only" {
		off := s.runtime.desktop.disabled
		if !off["present"] {
			registry = registry.WithTool(s.presentTool())
		}
		if !off["tool-cordis"] && !off["cordis-host-runner"] {
			registry = registry.WithTool(s.inspectTool())
		}
		for _, tool := range s.scheduleTools() {
			registry = registry.WithTool(tool)
		}
		if s.runtime.office != nil && s.officeActive.Load() {
			for _, tool := range s.officeTools() {
				registry = registry.WithTool(tool)
			}
		}
	}
	if s.canManagePlugins() {
		registry = registry.WithTool(s.pluginTool())
	}
	if s.tasksEnabled() {
		registry = registry.WithTool(s.taskTool())
	}
	for _, tool := range s.searchTools() {
		registry = registry.WithTool(tool)
	}
	if s.runtime.skills != nil {
		registry = registry.WithTool(s.skillTool())
	}
	// A worker starts with no ambient course tools. Mount the explicitly
	// selected filesystem against its own directory and observations.
	cfg := s.runtime.fileConfig
	if s.runtime.subagents && s.timeline.native && os.Getenv("DSH_PROFILE") != "status-only" {
		if s.runtime.workflow.Enabled {
			registry = registry.WithTool(s.workflowTool())
		}
		if member := s.structuredMember(); member != nil {
			registry = registry.WithTool(member.tool())
		}
		if s.runtime.childOptions.spawn {
			registry = registry.WithTool(s.childTool("spawn"))
		}
		if s.runtime.childOptions.fork {
			registry = registry.WithTool(s.childTool("fork"))
		}
	}
	if s.child != nil && (cfg == nil || os.Getenv("DSH_PROFILE") == "status-only") {
		return s.limitTools(registry.InNameOrder())
	}
	image := s.imageTool()
	if s.runtime.nativeTools {
		delete(image.Definition.Function.Parameters, "additionalProperties")
		if s.child == nil && sdkBashAvailable {
			if !s.runtime.commands.DisabledPersistent {
				registry = registry.WithTool(s.bashTool())
			}
			for _, spec := range s.runtime.commands.Definitions() {
				registry = registry.WithTool(s.commandTool(spec))
			}
		}
	}
	if cfg == nil || cfg.ReadImage {
		registry = registry.WithTool(image)
	}
	if cfg != nil {
		for _, t := range s.projectFiles().Tools() {
			registry = registry.WithTool(t)
		}
	}
	if s.child != nil {
		return s.limitTools(registry.InNameOrder())
	}
	if s.runtime.askUser {
		registry = registry.WithTool(s.questionTool())
	}
	if s.runtime.goals.tools {
		var source map[string]any
		if len(users) != 0 {
			source = users[0].Source
		}
		for _, tool := range s.goalTools(source) {
			registry = registry.WithTool(tool)
		}
	}
	return s.limitTools(registry.InNameOrder())
}

func (s *sdkSession) wait(ctx context.Context) error {
	for {
		s.mu.Lock()
		idle := s.idle
		if idle == nil {
			idle = s.maintenance
		}
		if idle == nil {
			idle = s.children.idle
		}
		failure := s.failure
		s.mu.Unlock()
		if idle == nil {
			return failure
		}
		select {
		case <-idle:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
