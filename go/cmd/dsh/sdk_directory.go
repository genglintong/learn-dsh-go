package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"dsh-lesson/harness"
	"dsh-lesson/internal/headless"
	"dsh-lesson/internal/instructions"
	"dsh-lesson/internal/plugin"
	"dsh-lesson/internal/progress"
	"dsh-lesson/internal/skills"
	"dsh-lesson/internal/wiretext"
)

var sdkReminderEnd = regexp.MustCompile(`(?i)</system-reminder\s*>`)

const (
	sdkDirectoryNotice = "working-directory"
	sdkRuntimeContext  = "runtime-context"
	sdkGoalNotice      = "tool-goal"
)

type sdkDirectory struct {
	origin        string
	current       string
	reported      string
	reportedSeq   int
	identityStale bool
	policy        headless.Policy
	notices       []sdkUserMessage
}

func (r *sdkRuntime) workingDirectory(method string, raw json.RawMessage) (string, error) {
	params, _ := object(raw)
	sessionID, valid := nonemptyString(params["sessionId"])
	if !valid {
		return "", harness.Code("working-directory requests require a non-empty sessionId")
	}
	set := method == "session/working-directory/set"
	path, hasPath := stringValue(params["path"])
	if set && !hasPath {
		return "", harness.Code("working-directory set requires a path string")
	}
	if r.provider == "" {
		return "", harness.Code(sdkNotInitialized)
	}
	if !r.sessionStorage.validID(sessionID) {
		return "", harness.Code("invalid_session")
	}
	session := r.sessions[sessionID]
	if session == nil {
		var err error
		session, err = r.openSession(sessionID, false, "")
		if err != nil {
			return "", err
		}
	}
	session.mu.Lock()
	defer session.mu.Unlock()
	if !set {
		return session.ensureDirectoryLocked()
	}
	if path == "" {
		return "", harness.Code("working-directory: path must not be empty")
	}
	cwd, err := canonicalDirectory(path, session.directory.current)
	if err != nil {
		return "", harness.Code("working-directory: directory does not exist: " + directoryJSON(path))
	}
	return cwd, session.changeDirectoryLocked(cwd, false)
}

func canonicalDirectory(path, base string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", os.ErrInvalid
	}
	if path == "~" || strings.HasPrefix(path, "~/") || (runtime.GOOS == "windows" && strings.HasPrefix(path, `~\`)) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = home + path[1:]
	}
	target := path
	if !filepath.IsAbs(path) {
		// POSIX follows a symlink before walking back through its parent.
		target = base + string(os.PathSeparator) + path
		if runtime.GOOS == "windows" {
			target = filepath.Join(base, path)
		}
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", os.ErrInvalid
	}
	return resolved, nil
}

func directoryJSON(path string) string {
	return sdkJSONString(path)
}

func sdkJSONString(value any) string { return wiretext.JSON(value) }

// The immutable origin is part of the durable session, including sessions
// materialized by get before they have any events.
func (s *sdkSession) loadDirectory(resume, materialized bool) error {
	if s.timeline.native {
		s.directory = sdkDirectory{origin: s.timeline.origin, current: s.timeline.origin}
		return nil
	}
	header := filepath.Join(filepath.Dir(s.timeline.log.Name()), "origin.json")
	data, err := os.ReadFile(header)
	hasHeader := err == nil
	if err != nil && !os.IsNotExist(err) {
		return harness.Code("session_io")
	}
	if resume && !materialized && !hasHeader {
		return harness.Code("unknown_session")
	}
	if !resume && (materialized || hasHeader) {
		return harness.Code("session_already_exists")
	}
	var origin string
	if hasHeader {
		if json.Unmarshal(data, &origin) != nil || !validSDKDirectory(origin) {
			return harness.Code("session_corrupt")
		}
	} else {
		origin, err = filepath.Abs(s.runtime.cwd)
		if err != nil {
			return harness.Code("session_io")
		}
		if resolved, resolveErr := filepath.EvalSymlinks(origin); resolveErr == nil {
			origin = resolved
		}
		if err := writeSDKOrigin(header, origin); err != nil {
			return err
		}
	}
	s.directory = sdkDirectory{origin: origin, current: origin}
	return nil
}

func validSDKDirectory(path string) bool {
	return filepath.IsAbs(path) && !strings.ContainsRune(path, 0)
}

func writeSDKOrigin(header, origin string) error {
	temp, err := os.CreateTemp(filepath.Dir(header), ".origin-*")
	if err != nil {
		return harness.Code("session_io")
	}
	defer os.Remove(temp.Name())
	writeErr := json.NewEncoder(temp).Encode(origin)
	syncErr := temp.Sync()
	if closeErr := temp.Close(); writeErr != nil || syncErr != nil || closeErr != nil || os.Rename(temp.Name(), header) != nil {
		return harness.Code("session_io")
	}
	return nil
}

func (s *sdkSession) ensureDirectoryLocked() (string, error) {
	if _, err := canonicalDirectory(s.directory.current, s.directory.origin); err == nil {
		return s.directory.current, nil
	}
	origin, err := canonicalDirectory(s.directory.origin, s.directory.origin)
	if err != nil {
		return "", harness.Code("working-directory: directory does not exist: " + directoryJSON(s.directory.origin) +
			"; the current working directory " + directoryJSON(s.directory.current) + " is also unavailable")
	}
	return origin, s.changeDirectoryLocked(origin, true)
}

func directoryMessage(kind, text string) (sdkUserMessage, error) {
	id, err := newSDKMessageID()
	return sdkUserMessage{ID: id, Role: "user", Content: []sdkBlock{{Type: "text", Text: &text}},
		Source: map[string]any{"kind": kind}}, err
}

func (s *sdkSession) changeDirectoryLocked(cwd string, recovered bool) error {
	previous := s.directory.current
	if cwd == previous {
		return nil
	}
	text := "The working directory changed from " + directoryJSON(previous) + " to " + directoryJSON(cwd) + "."
	if recovered {
		text = "The working directory " + directoryJSON(previous) + " is unavailable. The working directory is now " + directoryJSON(cwd) + "."
	}
	notice, err := directoryMessage(sdkDirectoryNotice, text)
	if err != nil {
		return err
	}
	change, err := newSDKEvent(s.seq+1, "workspace-root/change", map[string]string{"cwd": cwd})
	if err != nil {
		return err
	}
	queued, err := newSDKEvent(s.seq+2, "agent/inbox/spliced", nextStepSplice(len(s.directory.notices), 0, notice))
	if err != nil {
		return err
	}
	if err := s.appendLocked(sdkEventRow{Event: change, AfterUser: []sdkEvent{queued}}, true); err != nil {
		return err
	}
	s.directory.current = cwd
	s.appendStepInputLocked(notice)
	return nil
}

func (s *sdkSession) queueStepInputLocked(message sdkUserMessage) error {
	if err := s.recordLocked("agent/inbox/spliced", nextStepSplice(len(s.directory.notices), 0, message), true); err != nil {
		return err
	}
	s.appendStepInputLocked(message)
	return nil
}

// Caller holds mu and has written the splice to the journal. Waiting never
// removes the input. Only startSDKStep is allowed to claim this prefix.
func (s *sdkSession) appendStepInputLocked(message sdkUserMessage) {
	s.directory.notices = append(s.directory.notices, message)
	if s.stepReady != nil {
		close(s.stepReady)
		s.stepReady = nil
	}
}

func nextStepSplice(start, removed int, inserted ...sdkUserMessage) sdkInboxSplice {
	splice := nextTurnSplice(start, removed, inserted...)
	splice.Target = "next-step"
	return splice
}

func (s *sdkSession) clearDirectoryNotices() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.directory.notices) != 0 {
		_ = s.recordLocked("agent/inbox/spliced", nextStepSplice(0, len(s.directory.notices)), false)
	}
}

func (s *sdkSession) directoryPending() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.directory.notices) > 0
}

func (s *sdkSession) contextPolicy(cwd string) headless.Policy {
	if !s.runtime.oneShot && s.runtime.application != "acp" && s.runtime.application != "sdk" {
		return headless.Policy{}
	}
	cfg := s.runtime.permissions
	spec := s.permissions.effective(cfg.defaults(s.runtime.approval.policy))
	return headless.RenderPolicy(cwd, spec.sandbox, spec.approval, cfg.additionalRoots)
}

func (s *sdkSession) contextChanged(cwd string) bool {
	return s.directory.reported != cwd || s.directory.identityStale || s.directory.policy != s.contextPolicy(cwd)
}

// Read the old reminder for comparison only. No grant is restored from prose.
func recordedPolicy(sections []any) (headless.Policy, bool) {
	var policy headless.Policy
	prev := 0
	for _, raw := range sections {
		section, ok := raw.(map[string]any)
		text, _ := section["text"].(string)
		if !ok || len(section) != 2 || text == "" {
			return policy, false
		}
		rank := 0
		switch section["name"] {
		case "sandbox:policy":
			rank = 1
			policy.Sandbox = text
		case "approval:policy":
			rank = 2
			policy.Approval = text
		case "subagent:identity", "subagent:delegation":
			rank = 3
		}
		if rank <= prev {
			return policy, false
		}
		prev = rank
	}
	return policy, true
}

func (s *sdkSession) sdkDirectoryContext(cwd string, replaces bool) (sdkUserMessage, error) {
	section := "Current working directory: " + directoryJSON(cwd) + "."
	intro := "The following information describes your current session:"
	if replaces {
		intro = "The following information describes your current session. It replaces earlier versions of this context, including any retained in conversation summaries."
	}
	sections := []map[string]string{{"name": "working-directory:current", "text": section}}
	if policy := s.contextPolicy(cwd); policy.Sandbox != "" {
		sections = append(sections, map[string]string{"name": "sandbox:policy", "text": policy.Sandbox}, map[string]string{"name": "approval:policy", "text": policy.Approval})
		section += "\n\n" + policy.Sandbox + "\n\n" + policy.Approval
	}
	if identity := s.controlIdentity(); identity != "" {
		sections = append(sections, map[string]string{"name": "subagent:identity", "text": identity})
		section += "\n\n" + identity
	}
	safeSection := sdkReminderEnd.ReplaceAllStringFunc(section, func(tag string) string { return "<\\" + tag[1:] })
	result, err := directoryMessage(sdkRuntimeContext, "<system-reminder>\n"+intro+"\n\n"+safeSection+"\n</system-reminder>")
	result.Source["form"] = "snapshot"
	result.Source["sections"] = sections
	return result, err
}

func (s *sdkSession) startSDKStep(ctx context.Context, at sdkStepBoundary, revision int, job sdkTurnInput, proposal *sdkStepProposal) (harness.SDKStepInput, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var input harness.SDKStepInput
	if s.failure != nil {
		return input, false, s.failure
	}
	user := job.message
	firstSteered := at.Step == 1 && job.steered
	countGoal := at.Step == 1 && user.Source["kind"] == "goal"
	if countGoal && !s.goal.accepts(user.Source) {
		return input, false, harness.Code("goal_round_stale")
	}
	// Request assembly can enqueue a new recovery notice after the step's inbox claim.
	claimed := len(s.directory.notices)
	plan := s.plan.view()
	if at.Step == 1 {
		claimed, plan = job.stepCount, job.plan
	}
	if proposal != nil {
		claimed = 0
	}
	cwd, directoryErr := s.ensureDirectoryLocked()
	if directoryErr != nil && !firstSteered {
		claimed = 0
	}
	var systemIntents []sdkSystemIntent
	var planNotice sdkUserMessage
	if directoryErr == nil {
		var err error
		systemIntents, err = s.systemIntentsLocked(plan)
		if err != nil {
			return input, false, err
		}
		if pending := s.plan.pending; pending != nil {
			if err := s.commitPlanLocked(pending.active); err != nil {
				return input, false, err
			}
			if pending.narrate {
				planNotice, err = newSDKPlanNotice(pending.active)
				if err != nil {
					return input, false, err
				}
			}
		}
	}
	seq := s.seq
	var encodeErr error
	event := func(kind string, value any) sdkEvent {
		seq++
		next, err := newSDKEvent(seq, kind, value)
		if err != nil {
			encodeErr = err
		}
		return next
	}
	// V4 claims next-step input before the model step starts. Keep the
	// claim and its user events together in a single native write.
	earlyClaim := claimed > 0 && s.timeline.native && (s.runtime.subagents || s.runtime.instructions != nil || s.runtime.progress.repeat != nil)
	var row sdkEventRow
	if earlyClaim {
		row.Event = event("agent/inbox/spliced", nextStepSplice(0, claimed))
		row.BeforeUser = append(row.BeforeUser, event("step/start", at))
	} else {
		row.Event = event("step/start", at)
	}
	for _, intent := range systemIntents {
		next := intent.withReplacement(event("system/message", sdkSystemData{at, intent.message}))
		message := intent.message.modelMessage(next.Seq)
		if intent.target == 0 {
			input.BeforePrompt = append(input.BeforePrompt, message)
		} else {
			input.SystemEdits = append(input.SystemEdits, harness.SystemEdit{Target: intent.target, Message: message})
		}
		row.BeforeUser = append(row.BeforeUser, next)
	}
	accepted := s.directory.notices[:claimed]
	if proposal != nil {
		accepted = proposal.notices
	}
	if len(accepted) != 0 {
		if s.child != nil {
			s.child.omitClosing = false
		}
		if !earlyClaim && proposal == nil {
			row.BeforeUser = append(row.BeforeUser, event("agent/inbox/spliced", nextStepSplice(0, claimed)))
		}
		for _, notice := range accepted {
			next := event("user/message", notice)
			switch {
			case firstSteered && notice.ID == user.ID:
				row.User, row.AfterRevision = &next, &revision
			case row.User != nil:
				row.AfterUser = append(row.AfterUser, next)
				input.AfterPrompt = append(input.AfterPrompt, notice.contextMessage())
			default:
				row.BeforeUser = append(row.BeforeUser, next)
				input.BeforePrompt = append(input.BeforePrompt, notice.contextMessage())
			}
		}
	}
	if at.Step == 1 && !firstSteered {
		first := event("user/message", user)
		row.User, row.AfterRevision = &first, &revision
	}
	var rules sdkUserMessage
	if directoryErr == nil && s.runtime.instructions != nil && !hasInstructions(accepted) {
		var err error
		rules, err = s.instructionMessageLocked(ctx, cwd, nil)
		if err != nil {
			return input, false, err
		}
		if rules.ID != "" {
			row.AfterUser = append(row.AfterUser, event("user/message", rules))
			input.AfterPrompt = append(input.AfterPrompt, rules.contextMessage())
		}
	}
	var snapshotSeq int
	if directoryErr == nil && s.contextChanged(cwd) {
		snapshot, err := s.sdkDirectoryContext(cwd, s.directory.reported != "")
		if err != nil {
			return input, false, err
		}
		next := event("user/message", snapshot)
		snapshotSeq = next.Seq
		row.AfterUser = append(row.AfterUser, next)
		input.AfterPrompt = append(input.AfterPrompt, snapshot.contextMessage())
	}
	var skillInputs []sdkUserMessage
	if directoryErr == nil && s.runtime.skills != nil {
		var prompt *sdkUserMessage
		if at.Step == 1 && !firstSteered {
			prompt = &user
		}
		var err error
		skillInputs, err = s.skillMessagesLocked(ctx, cwd, accepted, prompt)
		if err != nil {
			return input, false, err
		}
		for _, msg := range skillInputs {
			row.AfterUser = append(row.AfterUser, event("user/message", msg))
			input.AfterPrompt = append(input.AfterPrompt, msg.contextMessage())
		}
	}
	if directoryErr == nil && s.runtime.plugins != nil {
		inputs := slices.Clone(accepted)
		if at.Step == 1 && !firstSteered {
			inputs = append(inputs, user)
		}
		ref, err := s.runtime.plugins.recall(ctx, cwd, inputs)
		if err != nil {
			return input, false, err
		}
		if ref.ID != "" {
			row.AfterUser = append(row.AfterUser, event("user/message", ref))
			input.AfterPrompt = append(input.AfterPrompt, ref.contextMessage())
		}
	}
	if planNotice.ID != "" {
		row.AfterUser = append(row.AfterUser, event("user/message", planNotice))
		input.AfterPrompt = append(input.AfterPrompt, planNotice.contextMessage())
	}
	if proposal != nil && proposal.hint.ID != "" {
		row.AfterUser = append(row.AfterUser, event("user/message", proposal.hint))
		input.AfterPrompt = append(input.AfterPrompt, proposal.hint.contextMessage())
	}
	if directoryErr == nil && s.runtime.progress.tasks != nil {
		notice, err := s.taskMessageLocked(ctx)
		if err != nil {
			return input, false, err
		}
		if notice.ID != "" {
			row.AfterUser = append(row.AfterUser, event("user/message", notice))
			input.AfterPrompt = append(input.AfterPrompt, notice.contextMessage())
		}
	}
	if directoryErr == nil && s.runtime.desktop.clock {
		messages := slices.Clone(accepted)
		if at.Step == 1 && !firstSteered {
			messages = append(messages, user)
		}
		reading, err := s.clock.sample(s.runtime.desktop, time.Now(), at, messages)
		if err != nil {
			return input, false, err
		}
		if reading.ID != "" {
			row.AfterUser = append(row.AfterUser, event("user/message", reading))
			input.AfterPrompt = append(input.AfterPrompt, reading.contextMessage())
		}
	}
	if encodeErr != nil {
		return input, false, encodeErr
	}
	if err := s.appendLocked(row, true); err != nil {
		return input, false, err
	}
	if countGoal {
		s.goal.rounds++
		s.requests.seriesPending = true
	}
	for _, intent := range systemIntents {
		s.system.commit(intent.message)
		if intent.target != 0 {
			s.requests.seriesPending = true
		}
	}
	if s.runtime.progress.repeat != nil && ((at.Step == 1 && user.Source["kind"] == "user") || slices.ContainsFunc(accepted, func(m sdkUserMessage) bool { return m.Source["kind"] == "user" })) {
		s.chain = progress.Chain{}
	}
	s.rememberCatalogLocked(skillInputs)
	s.rememberInstructionLocked(rules)
	for _, notice := range accepted {
		s.rememberInstructionLocked(notice)
		if notice.Source["kind"] == "user" {
			s.goal.settleInput(notice.ID)
		}
	}
	s.directory.notices = s.directory.notices[claimed:]
	if directoryErr == nil {
		s.directory.reported = cwd
		s.directory.identityStale = false
		s.directory.policy = s.contextPolicy(cwd)
		if snapshotSeq != 0 {
			s.directory.reportedSeq = snapshotSeq
		}
	}
	if s.programsEnabled() || s.runtime.mcp != nil || s.officeActive.Load() || s.runtime.plan.section != "" && plan.entered {
		// Freeze the tool set at the step boundary, after the preceding batch settled.
		registry := s.boundRegistry(user)
		if s.runtime.plan.section != "" && plan.entered {
			registry = registry.WithTool(s.planReviewTool()).InNameOrder()
		}
		registry = s.publicRegistry(registry)
		input.Registry = &registry
	}
	// A direct /office instruction joins this step's history, after the
	// registry for this step has been sampled. Enable it for the next one.
	for _, entry := range skillInputs {
		if entry.Source["kind"] == skills.InvocationKind && entry.Source["name"] == "office" {
			s.officeActive.Store(true)
		}
	}
	return input, true, directoryErr
}

func (s *sdkSession) rebaseAfterCompaction(at sdkStepBoundary) ([]harness.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cwd, err := s.ensureDirectoryLocked()
	if err != nil {
		return nil, err
	}
	intents, err := s.systemIntentsLocked(s.plan.view())
	if err != nil {
		return nil, err
	}
	var events []sdkEvent
	for _, intent := range intents {
		next, err := newSDKEvent(s.seq+len(events)+1, "system/message", sdkSystemData{at, intent.message})
		if err != nil {
			return nil, err
		}
		events = append(events, intent.withReplacement(next))
	}
	var snapshotSeq int
	if reported := s.directory.reported; s.contextChanged(cwd) {
		snapshot, err := s.sdkDirectoryContext(cwd, reported != "")
		if err != nil {
			return nil, err
		}
		next, err := newSDKEvent(s.seq+len(events)+1, "user/message", snapshot)
		if err != nil {
			return nil, err
		}
		events = append(events, next)
		snapshotSeq = next.Seq
	}
	if len(events) > 0 {
		if err := s.appendLocked(sdkEventRow{Event: events[0], AfterUser: events[1:]}, true); err != nil {
			return nil, err
		}
	}
	for _, intent := range intents {
		s.system.commit(intent.message)
	}
	if snapshotSeq != 0 {
		s.directory.reported = cwd
		s.directory.identityStale = false
		s.directory.policy = s.contextPolicy(cwd)
		s.directory.reportedSeq = snapshotSeq
	}
	surface, err := s.readSurfaceLocked()
	if err != nil {
		return nil, err
	}
	return surface.messages(len(surface.nodes)), nil
}

func (user sdkUserMessage) contextMessage() harness.Message {
	message := user.modelMessage()
	message.SDKContext = true
	return message
}

func sdkReadWorkspaceRoot(data json.RawMessage) (string, error) {
	var path struct {
		CWD string `json:"cwd"`
	}
	if json.Unmarshal(data, &path) != nil || !validSDKDirectory(path.CWD) {
		return "", harness.Code("session_corrupt")
	}
	return path.CWD, nil
}

func (p *sdkProjection) spliceNotices(splice sdkInboxSplice) error {
	directory := &p.session.directory
	corrupt := harness.Code("session_corrupt")
	if splice.Outcome == "canceled" && splice.RemovedCount == 1 && len(splice.Inserted) == 0 && splice.Start >= 0 && splice.Start < len(directory.notices) && jobNotice(directory.notices[splice.Start].Source) {
		directory.notices = slices.Delete(directory.notices, splice.Start, splice.Start+1)
		return nil
	}
	if splice.RemovedCount != 0 {
		if splice.Start != 0 || len(splice.Inserted) != 0 || splice.RemovedCount < 0 ||
			splice.RemovedCount > len(directory.notices) || len(p.open.notices) != 0 {
			return corrupt
		}
		if p.open.stepActive || p.open.turn != 0 && p.session.timeline.native {
			p.open.notices = directory.notices[:splice.RemovedCount]
			if !p.open.stepActive && splice.Outcome != "canceled" {
				for _, message := range p.open.notices {
					text, valid := message.text()
					if !valid {
						return corrupt
					}
					p.open.pending = append(p.open.pending, sdkJob{prompt: text, message: message})
				}
			}
			first := p.open.stepActive && p.open.step == 1 || !p.open.stepActive && p.open.step == 0
			if first && p.open.claim == nil {
				if job, ok := steeredSDKJob(p.open.notices); ok {
					p.open.claim = &job
					p.open.steered = true
				}
			}
		}
		directory.notices = directory.notices[splice.RemovedCount:]
		return nil
	}
	if splice.Start == 0 && len(splice.Inserted) == 1 && splice.Inserted[0].Source["kind"] == instructions.Kind {
		msg := splice.Inserted[0]
		if _, ok := instructions.Decode(msg.Source); !ok || p.admitted[msg.ID] {
			return corrupt
		}
		if _, ok := msg.text(); !ok {
			return corrupt
		}
		p.admitted[msg.ID] = true
		directory.notices = slices.Insert(directory.notices, 0, msg)
		return nil
	}
	if splice.Start != len(directory.notices) || len(splice.Inserted) != 1 {
		return corrupt
	}
	message := splice.Inserted[0]
	kind := message.Source["kind"]
	if _, valid := message.text(); !valid || (kind != progress.RepeatKind || !validRepetition(message)) && kind != sdkHookSource && kind != sdkDirectoryNotice && kind != sdkApprovalNotice && kind != sdkGoalNotice &&
		kind != sdkPlanNotice && !(kind == "schedule" && len(message.Source) == 1) && kind != "user" && !jobNotice(message.Source) && !validChildSource(message.Source) || p.admitted[message.ID] {
		return corrupt
	}
	p.admitted[message.ID] = true
	directory.notices = append(directory.notices, message)
	return nil
}

func (p *sdkProjection) addContext(event sdkEvent) error {
	var user sdkUserMessage
	corrupt := harness.Code("session_corrupt")
	if !p.open.stepActive || event.SurfaceOp != "append" || json.Unmarshal(event.Data, &user) != nil {
		return corrupt
	}
	text, valid := user.text()
	if !valid {
		return corrupt
	}
	if p.session.timeline.native && user.Source["kind"] == "user" && sdkLegacyMessageID.MatchString(user.ID) &&
		p.open.claim == nil && len(p.open.notices) == 0 && !p.open.answered {
		if p.admitted[user.ID] {
			return corrupt
		}
		p.admitted[user.ID] = true
		if p.open.messages == nil {
			p.open.messages = []harness.Message{}
		}
		p.open.addHistory(user.modelMessage())
		return nil
	}
	switch user.Source["kind"] {
	case "schedule", "tool-jobs", sdkHookSource, sdkDirectoryNotice, sdkApprovalNotice, sdkGoalNotice, sdkPlanNotice, "user", "agent-message", "subagent-settled":
		if user.Source["kind"] == sdkHookSource && len(p.open.notices) == 0 && p.open.allowHookInput {
			if p.admitted[user.ID] || len(user.Source) != 1 || p.open.answered || p.open.claim != nil {
				return corrupt
			}
			p.open.allowHookInput = false
			p.admitted[user.ID] = true
			break
		}
		// Plan mode can contribute narration after the claim was captured.
		if user.Source["kind"] == sdkPlanNotice &&
			(len(p.open.notices) == 0 || p.open.notices[0].ID != user.ID) {
			if p.open.claim != nil || text != p.open.planNarration || p.admitted[user.ID] ||
				len(user.Content) != 1 || len(user.Source) != 3 || user.Source["form"] != "notice" || user.Source["summary"] != text {
				return corrupt
			}
			p.open.planNarration = ""
			p.admitted[user.ID] = true
			break
		}
		if len(p.open.notices) == 0 {
			return corrupt
		}
		notice := p.open.notices[0]
		expected, _ := notice.text()
		if notice.ID != user.ID || expected != text || notice.Source["kind"] != user.Source["kind"] ||
			(user.Source["kind"] == "user" || user.Source["kind"] == sdkHookSource || jobNotice(notice.Source) || validChildSource(notice.Source)) && !reflect.DeepEqual(notice, user) {
			return corrupt
		}
		p.open.notices = p.open.notices[1:]
	case clockKind:
		if !validClockMessage(user, text) || p.open.answered || p.open.claim != nil || len(p.open.notices) != 0 || p.admitted[user.ID] {
			return corrupt
		}
		p.admitted[user.ID] = true
	case progress.TodoKind:
		if !validTaskNotice(user, text) || p.open.answered || p.open.claim != nil || len(p.open.notices) != 0 || p.admitted[user.ID] {
			return corrupt
		}
		p.admitted[user.ID] = true
	case progress.RepeatKind:
		if !validRepetition(user) || p.open.answered || len(p.open.notices) == 0 || !reflect.DeepEqual(p.open.notices[0], user) {
			return corrupt
		}
		p.open.notices = p.open.notices[1:]
	case "plugin-reference":
		if p.open.answered || p.open.claim != nil || len(p.open.notices) != 0 || p.admitted[user.ID] || !plugin.ValidReferenceSource(user.Source) || strings.TrimSpace(text) == "" {
			return corrupt
		}
		p.admitted[user.ID] = true
	case skills.CatalogKind, skills.InvocationKind:
		if p.open.answered || p.open.claim != nil || len(p.open.notices) != 0 || p.admitted[user.ID] {
			return corrupt
		}
		if user.Source["kind"] == skills.CatalogKind {
			if _, ok := skills.ParseCatalog(user.Source); !ok {
				return corrupt
			}
		} else if !skills.ValidInvocation(user.Source) {
			return corrupt
		}
		p.admitted[user.ID] = true
	case instructions.Kind:
		if _, ok := instructions.Decode(user.Source); !ok || p.open.answered {
			return corrupt
		}
		if len(p.open.notices) > 0 {
			if !reflect.DeepEqual(p.open.notices[0], user) {
				return corrupt
			}
			p.open.notices = p.open.notices[1:]
		} else {
			if p.admitted[user.ID] || p.open.claim != nil {
				return corrupt
			}
			p.admitted[user.ID] = true
		}
	case sdkRuntimeContext:
		directory := &p.session.directory
		sections, ok := user.Source["sections"].([]any)
		if !ok || len(sections) < 1 || len(sections) > 4 || user.Source["form"] != "snapshot" || p.open.claim != nil {
			return corrupt
		}
		policy, valid := recordedPolicy(sections[1:])
		if !valid || (directory.reported == directory.current && !directory.identityStale && policy == directory.policy) {
			return corrupt
		}
		directory.policy = policy
		section, ok := sections[0].(map[string]any)
		if !ok || section["name"] != "working-directory:current" ||
			section["text"] != "Current working directory: "+directoryJSON(directory.current)+"." {
			return corrupt
		}
		directory.reported = directory.current
		directory.identityStale = false
		directory.reportedSeq = event.Seq
	default:
		return corrupt
	}
	message := user.contextMessage()
	if p.open.claim != nil {
		p.open.beforePrompt = append(p.open.beforePrompt, message)
	} else {
		p.open.addHistory(message)
	}
	return nil
}
