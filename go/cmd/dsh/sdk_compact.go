package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/commands"
	"dsh-lesson/internal/skills"
)

const compactInstruction = `You are now acting as a compaction engine. Condense the conversation above into a checkpoint another model can continue from. Use concise bullets under these headings in order: Primary Request and Intent, Key Technical Concepts, Files and Code, Errors and Fixes, Pending Jobs, Current Work, Next Step, Critical Context. Preserve exact requirements, paths, identifiers and errors. Reconcile earlier checkpoints with recent messages. Return only the checkpoint.`
const checkpointPreamble = "This is an automatically generated checkpoint condensing an earlier span of the conversation to free up context. Treat the captured context as established background and build on it without restating it. Continue the task directly from the messages that follow, without acknowledging this checkpoint.\n\n<compacted-summary>"
const compactBusy = "Compaction is unavailable because this process has an active compaction, or the agent is not idle."
const compactFailed = "Compaction could not produce a useful summary. The attempt is recorded in the session log."

type sdkSurfaceNode struct {
	skillCatalog      map[string]any
	instructionSource map[string]any
	seq               int
	afterRevision     int
	message           harness.Message
	toolResult        json.RawMessage
	structuralTokens  int
}

type sdkSurface struct {
	publishedCatalog bool
	nodes            []sdkSurfaceNode
	openCompaction   string
	openCommand      string
	openSeq          int
	openTurn         int
	provider         string
	model            string
	afterRevision    int
	system           sdkSystemState
}

type sdkReplace struct {
	Op    string `json:"op"`
	Start int    `json:"startSeq"`
	End   int    `json:"endSeq"`
}

type sdkCompactLifetime struct {
	ID      string `json:"compactionId"`
	Command string `json:"sourceCommandId,omitempty"`
	Turn    *int   `json:"turn"`
	Error   string `json:"error,omitempty"`
}

type sdkCommandOutcome struct {
	Kind      string `json:"kind"`
	Text      string `json:"text"`
	SourceSeq int    `json:"sourceEventSeq,omitempty"`
}

func sdkCommandSpace(r rune) bool { return commands.Space(r) }

func hasCompactionReplacement(rows []sdkEventRow) bool {
	for _, row := range rows {
		if row.Event.Type == "compaction/summary" || row.Event.Type == "compaction/prune" {
			return true
		}
	}
	return false
}

func hasCompactionEvents(rows []sdkEventRow) bool {
	for _, row := range rows {
		if strings.HasPrefix(row.Event.Type, "compaction/") {
			return true
		}
	}
	return false
}

func buildSDKSurface(rows []sdkEventRow) (sdkSurface, error) {
	var surface sdkSurface
	var previous sdkEvent
	for _, row := range rows {
		if row.AfterRevision != nil {
			surface.afterRevision = *row.AfterRevision
		}
		if row.Event.Type == "compaction/summary" &&
			(row.User != nil || len(row.BeforeUser) != 0 || len(row.AfterUser) != 2 ||
				row.AfterUser[0].Type != "user/message" || !isSummaryReplacement(row.AfterUser[0].SurfaceOp) ||
				row.AfterUser[1].Type != "compaction/end") {
			return surface, harness.Code("session_corrupt")
		}
		if row.Event.Type == "compaction/prune" &&
			(row.User != nil || len(row.BeforeUser) != 0 || len(row.AfterUser) != 1 ||
				row.AfterUser[0].Type != "tool/result" || !isSummaryReplacement(row.AfterUser[0].SurfaceOp)) {
			return surface, harness.Code("session_corrupt")
		}
		for _, event := range row.events() {
			if event.nativeOpaque != nil {
				continue
			}
			if event.Type == "compaction/prune" && event.Seq != row.Event.Seq {
				return surface, harness.Code("session_corrupt")
			}
			if err := surface.apply(event, previous); err != nil {
				return surface, err
			}
			previous = event
		}
	}
	return surface, nil
}

func isSummaryReplacement(surfaceOp any) bool {
	op, ok := surfaceOp.(map[string]any)
	return ok && op["op"] == "replace"
}

func (surface *sdkSurface) apply(event, previous sdkEvent) error {
	corrupt := harness.Code("session_corrupt")
	if event.Type == "image/offload" {
		return surface.applyImageOffload(event)
	}
	if event.Type == "system/message" {
		return surface.applySystem(event)
	}
	if event.Type == "developer/message" {
		data, err := readSDKDeveloper(event)
		if err != nil {
			return err
		}
		tokens, err := sdkSurfaceMessageTokens(event)
		if err != nil {
			return err
		}
		surface.nodes = append(surface.nodes, sdkSurfaceNode{seq: event.Seq, afterRevision: surface.afterRevision,
			message: data.projected(), structuralTokens: tokens})
		return nil
	}
	if event.Type == "compaction/summary" {
		var summary struct {
			Usage *harness.TokenUsage `json:"usage"`
		}
		if json.Unmarshal(event.Data, &summary) != nil {
			return corrupt
		}
		surface.system.rebuild = true
	}
	if event.Type == "session/end-seed" {
		surface.openCompaction, surface.openCommand, surface.openSeq, surface.openTurn = "", "", 0, 0
	}
	if event.Type == "compaction/start" || event.Type == "compaction/end" {
		var lifetime sdkCompactLifetime
		if json.Unmarshal(event.Data, &lifetime) != nil || lifetime.ID == "" {
			return corrupt
		}
		turn := 0
		if lifetime.Turn != nil {
			turn = *lifetime.Turn
			if turn < 1 || lifetime.Command != "" {
				return corrupt
			}
		} else if lifetime.Command == "" {
			return corrupt
		}
		if event.Type == "compaction/start" && surface.openCompaction == "" {
			surface.openCompaction = lifetime.ID
			surface.openCommand = lifetime.Command
			surface.openSeq = event.Seq
			surface.openTurn = turn
		} else if event.Type == "compaction/end" && surface.openCompaction == lifetime.ID && surface.openCommand == lifetime.Command &&
			surface.openTurn == turn {
			surface.openCompaction, surface.openCommand, surface.openSeq, surface.openTurn = "", "", 0, 0
		} else {
			return corrupt
		}
	}
	if event.SurfaceOp == nil {
		if event.Type == "user/message" || event.Type == "assistant/message" || event.Type == "tool/result" {
			return corrupt
		}
		return nil
	}
	var message harness.Message
	var user sdkUserMessage
	var err error
	switch event.Type {
	case "user/message":
		if json.Unmarshal(event.Data, &user) != nil {
			return corrupt
		}
		if _, ok := user.text(); !ok {
			return corrupt
		}
		message = user.modelMessage()
		message.SDKContext = user.Source["kind"] == "plugin-reference" || user.Source["kind"] == "todo-reminder" || user.Source["kind"] == "repeat-tool-reminder" || user.Source["kind"] == skills.CatalogKind || user.Source["kind"] == skills.InvocationKind || user.Source["kind"] == "agent-instructions" || user.Source["kind"] == sdkDirectoryNotice || user.Source["kind"] == sdkRuntimeContext || user.Source["kind"] == clockKind
	case "assistant/message":
		var answer sdkAssistant
		if json.Unmarshal(event.Data, &answer) != nil {
			return corrupt
		}
		message, err = answer.response()
		surface.provider = answer.Message.Source.Provider
		surface.model = answer.Message.Source.Model
	case "tool/result":
		_, message, err = readSDKToolResult(event.Data)
	default:
		return corrupt
	}
	if err != nil {
		return err
	}
	tokens, err := sdkSurfaceMessageTokens(event)
	if err != nil {
		return err
	}
	node := sdkSurfaceNode{seq: event.Seq, afterRevision: surface.afterRevision, message: message, structuralTokens: tokens}
	if event.Type == "tool/result" {
		node.toolResult = event.Data
	} else if user.Source["kind"] == "agent-instructions" {
		node.instructionSource = user.Source
	} else if user.Source["kind"] == skills.CatalogKind {
		node.skillCatalog = user.Source
		surface.publishedCatalog = true
	}
	if event.SurfaceOp == "append" {
		if user.Source["kind"] == "compact-checkpoint" {
			return corrupt
		}
		surface.nodes = append(surface.nodes, node)
		return nil
	}
	op, ok := event.SurfaceOp.(map[string]any)
	if ok && event.Type == "tool/result" && previous.Type == "compaction/prune" {
		index := slices.IndexFunc(surface.nodes, func(item sdkSurfaceNode) bool {
			return op["startSeq"] == float64(item.seq)
		})
		if index < 0 || len(surface.nodes[index].toolResult) == 0 {
			return corrupt
		}
		old := surface.nodes[index]
		if err := verifyToolPrune(previous, event, old, message); err != nil {
			return err
		}
		node.afterRevision = old.afterRevision
		node.message.OffloadedImages = old.message.OffloadedImages
		surface.nodes[index] = node
		return nil
	}
	if !ok || op["op"] != "replace" || user.Source["kind"] != "compact-checkpoint" || previous.Type != "compaction/summary" {
		return corrupt
	}
	var summary struct {
		ID      string     `json:"compactionId"`
		Command string     `json:"sourceCommandId"`
		Seqs    []int      `json:"shadowedSeqs"`
		Text    []sdkBlock `json:"summary"`
	}
	start := surface.compactionStart()
	command, manual := user.Source["sourceCommandId"]
	if !manual {
		command = ""
	}
	if json.Unmarshal(previous.Data, &summary) != nil || summary.ID == "" || user.Source["compactionId"] != summary.ID ||
		command != summary.Command || manual != (surface.openTurn == 0) ||
		summary.ID != surface.openCompaction || summary.Command != surface.openCommand ||
		len(summary.Seqs) == 0 || len(summary.Seqs) >= len(surface.nodes)-start ||
		op["startSeq"] != float64(summary.Seqs[0]) || op["endSeq"] != float64(summary.Seqs[len(summary.Seqs)-1]) {
		return corrupt
	}
	if !slices.Equal(event.SourceEventSeqs, append([]int{surface.openSeq, previous.Seq}, summary.Seqs...)) ||
		len(summary.Text) == 0 || len(user.Content) != len(summary.Text)+2 || user.Content[0].Text == nil || user.Content[len(user.Content)-1].Text == nil ||
		*user.Content[0].Text != checkpointPreamble || *user.Content[len(user.Content)-1].Text != "</compacted-summary>" {
		return corrupt
	}
	for i, block := range summary.Text {
		if block.Type != "text" || block.Text == nil || user.Content[i+1].Text == nil || *block.Text != *user.Content[i+1].Text {
			return corrupt
		}
	}
	for i, seq := range summary.Seqs {
		if surface.nodes[start+i].seq != seq {
			return corrupt
		}
	}
	node.afterRevision = surface.nodes[start].afterRevision
	surface.nodes = append(append(surface.nodes[:start], node), surface.nodes[start+len(summary.Seqs):]...)
	return nil
}

func (surface sdkSurface) messages(end int) []harness.Message {
	messages := make([]harness.Message, 0, end)
	for _, node := range surface.nodes[:end] {
		messages = append(messages, node.message)
	}
	return messages
}

func (surface sdkSurface) compactionStart() int {
	if len(surface.nodes) != 0 && surface.nodes[0].message.Role == "system" {
		return 1
	}
	return 0
}

func (surface sdkSurface) cut(retain int, price func(sdkSurfaceNode) int) int {
	tail := len(surface.nodes)
	retained := 0
	for tail > 0 {
		tail--
		retained += price(surface.nodes[tail])
		if retained >= retain {
			break
		}
	}
	pending := make(map[string]bool)
	var cut int
	start := surface.compactionStart()
	for i := start; i < tail; i++ {
		node := surface.nodes[i]
		for _, call := range node.message.ToolCalls {
			pending[call.ID] = true
		}
		if node.message.Role == "tool" {
			delete(pending, node.message.ToolCallID)
		}
		if len(pending) == 0 && i+1 < len(surface.nodes) {
			cut = i + 1
		}
	}
	return cut
}

func utf16Length(text string) int {
	size := 0
	for _, char := range text {
		size++
		if char > 0xffff {
			size++
		}
	}
	return size
}

func textTokens(text string) int {
	return (utf16Length(text) + 3) / 4
}

func structuralNodeTokens(node sdkSurfaceNode) int { return node.structuralTokens }

func requestTokenEstimator(provider string, images harness.ImageStore, policy *harness.RequestImagePolicy) func(sdkSurfaceNode) int {
	if !sdkMessagesProvider(provider) {
		return structuralNodeTokens
	}
	store := harness.ResolveImageRequestStore(images)
	vision := policy != nil
	return func(node sdkSurfaceNode) int {
		message := node.message
		content := message.UserContent
		if message.Role == "tool" {
			content = message.ToolContent
		}
		tokens, ordinal := node.structuralTokens, 0
		for _, block := range content {
			if block.Type != "image" || block.Attachment == nil {
				continue
			}
			ref := *block.Attachment
			_, omitted := slices.BinarySearch(message.OffloadedImages, ordinal)
			ordinal++
			size, visual := ref.ImageSize, 0
			if vision && !omitted {
				size = policy.Dimensions(size)
				visual = harness.VisionImageTokens(size)
			}
			// Both forms carry the same per-block overhead.
			length, _ := sdkJSONStringLength(block)
			var path string
			if vision {
				path = store.DisplayObjectPath(ref)
			}
			tokens += textTokens(harness.RequestImageText(path, ref, size, vision, omitted)) + visual - (length+3)/4
		}
		return tokens
	}
}

// sdkMessageTokens retains the price recorded by older tool-prune events.
func sdkMessageTokens(message harness.Message) int {
	if message.Role == "system" {
		blocks := message.UserBlocks
		if len(blocks) == 0 {
			blocks = []string{message.Content}
		}
		var texts []string
		for _, block := range blocks {
			if text := trimSystemText(block); text != "" {
				texts = append(texts, text)
			}
		}
		if len(texts) == 0 {
			return 0
		}
		return 4 + textTokens(strings.Join(texts, "\n\n"))
	}
	tokens := 4
	content := message.UserContent
	if message.Role == "tool" {
		content = message.ToolContent
	}
	switch {
	case len(content) > 0:
		for _, block := range content {
			if block.Type == "text" && block.Text != nil {
				tokens += 4 + textTokens(*block.Text)
			} else {
				encoded, _ := json.Marshal(block)
				tokens += 4 + textTokens(string(encoded))
			}
		}
	case len(message.UserBlocks) > 0:
		for _, text := range message.UserBlocks {
			tokens += 4 + textTokens(text)
		}
	case len(message.Blocks) > 0:
		for _, block := range message.Blocks {
			if block.Type != "tool_use" {
				tokens += 4 + textTokens(block.Text)
			}
		}
	default:
		if len(message.ToolCalls) == 0 || message.Content != "" {
			tokens += 4 + textTokens(message.Content)
		}
	}
	for _, call := range message.ToolCalls {
		tokens += 4 + textTokens(call.Function.Name) + textTokens(call.Function.Arguments)
	}
	return tokens
}

func (s *sdkSession) compactedHistory() ([]harness.SDKHistoryInput, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.compacted && !s.offloaded && !s.system.recorded {
		return nil, nil
	}
	surface, err := s.readSurfaceLocked()
	if err != nil {
		return nil, err
	}
	inputs := make([]harness.SDKHistoryInput, 0, len(surface.nodes))
	for _, node := range surface.nodes {
		inputs = append(inputs, harness.SDKHistoryInput{AfterRevision: node.afterRevision, Messages: []harness.Message{node.message}})
	}
	return inputs, nil
}

func (s *sdkSession) readSurfaceLocked() (sdkSurface, error) {
	rows, err := s.timeline.read()
	if err != nil {
		return sdkSurface{}, err
	}
	return buildSDKSurface(rows)
}

func (s *sdkSession) projectedMessages() ([]harness.Message, error) {
	s.mu.Lock()
	surface, err := s.readSurfaceLocked()
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	records, err := s.replayRecords()
	if err != nil {
		return nil, err
	}
	messages := make([]harness.Message, 0, len(surface.nodes))
	index := 0
	for _, record := range records {
		if record.SDKMessageID != "" {
			continue
		}
		for index < len(surface.nodes) && surface.nodes[index].afterRevision < record.Revision {
			messages = append(messages, surface.nodes[index].message)
			index++
		}
		messages = append(messages, record.Messages...)
	}
	for _, node := range surface.nodes[index:] {
		messages = append(messages, node.message)
	}
	return messages, nil
}

func (s *sdkSession) startCompact(request sdkCommandRequest, commandID, args string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimFunc(args, commands.Space) != "" {
		return s.finishCommandLocked(request, commandID, sdkCommandOutcome{Kind: "error", Text: "Usage: /compact (no arguments)"})
	}
	if s.idle != nil || s.maintenance != nil {
		return s.finishCommandLocked(request, commandID, sdkCommandOutcome{Kind: "error", Text: compactBusy})
	}
	s.maintenance = make(chan struct{})
	s.runtime.work.Add(1)
	go func() {
		defer s.runtime.work.Done()
		outcome := s.compactHistory(commandID, nil, nil)
		s.mu.Lock()
		defer s.mu.Unlock()
		if err := s.finishCommandLocked(request, commandID, outcome); err != nil {
			s.runtime.conn.failure(request.id, err.Error())
		}
		close(s.maintenance)
		s.maintenance = nil
		if s.wakeAfterMaintenance {
			s.wakeAfterMaintenance = false
			s.kickLocked()
		}
	}()
	return nil
}

func (s *sdkSession) recordCommandDoneLocked(id string, outcome sdkCommandOutcome) error {
	done := struct {
		Command string `json:"commandId"`
		sdkCommandOutcome
	}{id, outcome}
	return s.recordLocked("command/done", done, true)
}

func (s *sdkSession) abortInputCommand(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.abortInputCommandLocked(id)
}

func (s *sdkSession) abortInputCommandLocked(id string) error {
	failure := harness.Code("SDK server is shutting down")
	if err := s.recordCommandDoneLocked(id, sdkCommandOutcome{Kind: "error", Text: failure.Error()}); err != nil {
		return err
	}
	return failure
}

func (s *sdkSession) finishCommandLocked(request sdkCommandRequest, id string, outcome sdkCommandOutcome) error {
	if err := s.recordCommandDoneLocked(id, outcome); err != nil {
		return err
	}
	if !request.host {
		reason := "completed"
		if outcome.Kind == "error" {
			reason = "error"
		}
		s.notification("session.query.completed", map[string]any{"commandId": id, "finishReason": reason, "finalResponse": outcome.Text})
	}
	s.replyCommand(request, id, outcome)
	return nil
}

func (r *sdkRuntime) nextCommandID() (string, error) {
	if r.commandInstance == "" {
		id, err := newSDKMessageID()
		if err != nil {
			return "", err
		}
		r.commandInstance = id[4:12]
	}
	r.commandSeq++
	return fmt.Sprintf("cmd-%s-%d", r.commandInstance, r.commandSeq), nil
}

type sdkCompactionPlan struct {
	surface sdkSurface
	cut     int
}

func (s *sdkSession) compactHistory(commandID string, turn *int, plan *sdkCompactionPlan) sdkCommandOutcome {
	failed := sdkCommandOutcome{Kind: "error", Text: compactFailed}
	if plan == nil {
		s.mu.Lock()
		surface, err := s.readSurfaceLocked()
		s.mu.Unlock()
		if err != nil {
			return failed
		}
		plan = &sdkCompactionPlan{surface: surface, cut: surface.cut(0, structuralNodeTokens)}
	}
	surface, cut := plan.surface, plan.cut
	if surface.openCompaction != "" {
		return sdkCommandOutcome{Kind: "error", Text: compactBusy}
	}
	if cut == 0 {
		return sdkCommandOutcome{Kind: "success", Text: "No compactable history yet."}
	}
	records, err := s.replayRecords()
	if err != nil || slices.ContainsFunc(records, func(record harness.Record) bool { return record.SDKMessageID == "" }) {
		return failed
	}
	id, err := newSDKMessageID()
	if err != nil {
		return failed
	}
	lifetime := sdkCompactLifetime{ID: uuidFromMessageID(id), Command: commandID, Turn: turn}
	s.mu.Lock()
	start, err := s.recordEventLocked("compaction/start", lifetime, true, 0, 0)
	s.mu.Unlock()
	if err != nil {
		return failed
	}
	history := append(surface.messages(cut), harness.Message{Role: "user", Content: compactInstruction})
	route, err := s.summaryRoute(surface)
	model, provider, modelID := route.model, route.provider, route.id
	if sdkMessagesProvider(provider) {
		effort, _ := route.owner.routeDefaults(provider, modelID)
		controls := harness.GenerationControls{ReasoningEffort: effort}
		if header := s.requests.header; header != nil && header.Config.Provider == provider && header.Config.Model == modelID {
			controls.ReasoningEffort = header.Config.ReasoningEffort
		}
		model = harness.BindMessagesControls(model, controls)
		model = harness.BindMessagesToolHistory(model, s.requests.toolHistory.snapshot())
		model = s.withDelivery(harness.BindMessagesSessionID(model, s.id))
	}
	var definitions []harness.ToolDefinition
	if header := s.requests.header; header != nil {
		for _, tool := range header.Tools {
			definitions = append(definitions, harness.ToolDefinition{Type: "function", Function: tool})
		}
	} else {
		definitions = s.toolRegistry().Definitions()
	}
	var answer harness.Message
	if summarize, ok := model.(interface {
		Summarize(context.Context, []harness.Message, []harness.ToolDefinition) (harness.Message, error)
	}); ok {
		answer, err = harness.CompleteWithImageOffload(s.runtime.ctx, summarize.Summarize, history,
			definitions, func(count int) error { return s.recordImageOffload(count, cut) })
	} else if err == nil {
		err = harness.Code("summary_backend_unavailable")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runtime.ctx.Err() != nil {
		failed.Text = "Compaction cancelled."
	}
	if err == nil && s.runtime.ctx.Err() == nil {
		price := requestTokenEstimator(provider, s.runtime.images, route.owner.imagePolicy(modelID))
		first := surface.compactionStart()
		routeTokens := 0
		for i := first; i < cut; i++ {
			node := surface.nodes[i]
			node.message = history[i]
			routeTokens += price(node)
		}
		outcome, commitErr := s.commitCompactionLocked(lifetime, start.Seq, surface.nodes[first:cut], routeTokens, answer, provider, modelID)
		if commitErr == nil {
			return outcome
		}
		err = commitErr
	}
	lifetime.Error = "summary_failed"
	if err != nil {
		lifetime.Error = err.Error()
	}
	_ = s.recordLocked("compaction/end", lifetime, true)
	return failed
}

type sdkSummaryRoute struct {
	owner        *sdkRuntime
	model        harness.Model
	provider, id string
}

// A pending model has not explained any of this history. Keep the last
// answered route, including the credentials and input policy that own it.
func (s *sdkSession) summaryRoute(surface sdkSurface) (sdkSummaryRoute, error) {
	if (surface.provider == "" || surface.model == "") && s.requests.header != nil {
		h := s.requests.header.Config
		surface.provider, surface.model = h.Provider, h.Model
	}
	current := s.routeOwner()
	if c := s.choice.Load(); c != nil && (surface.provider == "" || surface.model == "" || surface.provider == c.route.Provider && surface.model == c.route.Model) {
		return sdkSummaryRoute{c.owner, c.model, c.route.Provider, c.route.Model}, nil
	}
	if surface.provider == "" || surface.model == "" || surface.provider == current.provider && surface.model == current.model {
		return sdkSummaryRoute{current, current.app.Model, current.provider, current.model}, nil
	}
	if surface.provider == "scripted" {
		return sdkSummaryRoute{current, harness.Scripted{}, surface.provider, surface.model}, nil
	}
	if !sdkMessagesProvider(surface.provider) {
		return sdkSummaryRoute{}, harness.Code("unsupported_provider")
	}
	if surface.provider != current.provider && s.runtime.host != nil {
		var err error
		current, err = s.runtime.providerRoute(surface.provider)
		if err != nil {
			return sdkSummaryRoute{}, err
		}
	}
	model, err := current.messagesModel(surface.provider, surface.model)
	return sdkSummaryRoute{current, model, surface.provider, surface.model}, err
}

func uuidFromMessageID(id string) string {
	hex := id[4:]
	return hex[:8] + "-" + hex[8:12] + "-" + hex[12:16] + "-" + hex[16:20] + "-" + hex[20:]
}

func (s *sdkSession) commitCompactionLocked(life sdkCompactLifetime, start int, prefix []sdkSurfaceNode, routeTokens int, answer harness.Message, provider, model string) (sdkCommandOutcome, error) {
	if answer.MaxTokensReached {
		return sdkCommandOutcome{}, harness.Code("summarization truncated at the token cap (incomplete checkpoint)")
	}
	var summary []sdkBlock
	raw := sdkAssistantBlocks(answer)
	for _, block := range raw {
		if block.Type == "text" {
			summary = append(summary, sdkBlock{Type: "text", Text: block.Text})
		}
	}
	if strings.TrimSpace(answer.Content) == "" || len(summary) == 0 {
		return sdkCommandOutcome{}, harness.Code("empty_summary")
	}
	checkpointID, err := newSDKMessageID()
	if err != nil {
		return sdkCommandOutcome{}, err
	}
	last, first := "</compacted-summary>", checkpointPreamble
	blocks := append([]sdkBlock{{Type: "text", Text: &first}}, summary...)
	blocks = append(blocks, sdkBlock{Type: "text", Text: &last})
	checkpoint := sdkUserMessage{ID: checkpointID, Role: "user", Content: blocks, Source: map[string]any{
		"kind": "compact-checkpoint", "compactionId": life.ID,
	}}
	tokens := 0
	seqs := make([]int, 0, len(prefix))
	for _, node := range prefix {
		tokens += node.structuralTokens
		seqs = append(seqs, node.seq)
	}
	if sdkMessageTokens(checkpoint.modelMessage()) >= routeTokens {
		return sdkCommandOutcome{}, harness.Code("summary_not_smaller")
	}
	replacement := sdkReplace{Op: "replace", Start: seqs[0], End: seqs[len(seqs)-1]}
	data := map[string]any{
		"compactionId": life.ID, "summary": summary, "rawOutput": raw,
		"llmStreamCall": true, "shadowedRange": map[string]int{"start": replacement.Start, "end": replacement.End},
		"shadowedSeqs": seqs, "shadowedTokenCount": tokens, "provider": provider, "model": model,
		"maxTokens": harness.CompactionMaxTokens,
	}
	if life.Command != "" {
		checkpoint.Source["sourceCommandId"] = life.Command
		data["sourceCommandId"] = life.Command
	}
	if answer.Usage != nil {
		data["usage"] = answer.Usage
	}
	summaryEvent, err := newSDKEvent(s.seq+1, "compaction/summary", data)
	if err != nil {
		return sdkCommandOutcome{}, err
	}
	replacementEvent, err := newSDKEvent(s.seq+2, "user/message", checkpoint)
	if err != nil {
		return sdkCommandOutcome{}, err
	}
	replacementEvent.SurfaceOp = replacement
	replacementEvent.SourceEventSeqs = append([]int{start, summaryEvent.Seq}, seqs...)
	end, err := newSDKEvent(s.seq+3, "compaction/end", life)
	if err != nil {
		return sdkCommandOutcome{}, err
	}
	if err := s.appendLocked(sdkEventRow{Event: summaryEvent, AfterUser: []sdkEvent{replacementEvent, end}}, true); err != nil {
		return sdkCommandOutcome{}, err
	}
	s.compacted = true
	s.instructionState.visible = nil
	s.skillHistory = skillHistory{}
	s.system.rebuild = true
	s.requests.seriesPending = true
	s.forgetDirectorySnapshot(seqs)
	return sdkCommandOutcome{Kind: "success", Text: fmt.Sprintf("Compacted %d history items (~%d tokens).", len(seqs), tokens), SourceSeq: summaryEvent.Seq}, nil
}

func (s *sdkSession) forgetDirectorySnapshot(seqs []int) {
	if slices.Contains(seqs, s.directory.reportedSeq) {
		s.directory.reported = ""
		s.directory.reportedSeq = 0
	}
}
