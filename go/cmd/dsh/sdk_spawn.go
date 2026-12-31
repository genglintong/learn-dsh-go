package main

import (
	"context"
	"encoding/json"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/agenttree"
)

type sdkChildOptions struct {
	depth       agenttree.Policy
	team        *sdkTeamConfig
	spawn, fork bool
	limit       int
	query       bool
	control     bool
	interrupt   bool
}

// Catalog entries survive completion. The live pointer belongs to just one
// activation and must never be reconstructed from the catalog alone.
type sdkChildEntry struct {
	owner, issue string
	ID           string `json:"childId"`
	CreatedAt    int64  `json:"childCreatedAt"`
	Name         string `json:"name"`
	Label        string `json:"label"`
	Mode         string `json:"mode"`
	live         *sdkSession
}

// The lead's mutex guards the counts and idle barrier. The dispatcher owns
// runtime.sessions, so a worker never registers a child as a new SDK root.
type sdkChildren struct {
	names   harness.ChildNames
	catalog []*sdkChildEntry
	active  int
	idle    chan struct{}
}

type sdkChild struct {
	flow          *workflowMember
	root          *sdkSession
	parentID      string
	provider      string
	descriptorSeq int
	resumed       bool
	parent        *sdkSession
	name          string
	label         string
	settled       chan struct{}
	omitClosing   bool
	reason        string
	answer        string
}

func (c *sdkChildren) restore(data json.RawMessage) {
	var catalog sdkChildEntry
	if json.Unmarshal(data, &catalog) == nil && catalog.Name != "" {
		if _, finish, code := c.names.Reserve(&catalog.Name); code == "" {
			finish(true)
			c.catalog = append(c.catalog, &catalog)
		}
	}
}

func validChildSource(source map[string]any) bool {
	id, _ := source["senderSessionId"].(string)
	if id == "" {
		return false
	}
	switch source["kind"] {
	case "agent-message":
		return len(source) == 3 && source["form"] == "relay"
	case "subagent-settled":
		summary, _ := source["summary"].(string)
		reason, ok := source["stopReason"].(string)
		return source["form"] == "notice" && summary != "" && (len(source) == 4 && source["stopReason"] == nil || len(source) == 5 && ok && reason != "")
	}
	return false
}

func childMessage(source map[string]any, texts ...string) (sdkJob, error) {
	id, err := newSDKMessageID()
	if err != nil {
		return sdkJob{}, err
	}
	message := sdkUserMessage{ID: id, Role: "user", Source: source}
	for _, text := range texts {
		message.Content = append(message.Content, sdkBlock{Type: "text", Text: &text})
	}
	return sdkJob{message: message, prompt: strings.Join(texts, "")}, nil
}

func (s *sdkSession) spawnChild(ctx context.Context, task harness.ChildTask, provider string) harness.ToolOutput {
	return s.spawnOwned(ctx, task, provider, nil)
}
func (s *sdkSession) spawnOwned(ctx context.Context, task harness.ChildTask, provider string, flow *workflowMember) harness.ToolOutput {
	fail := func(code harness.Code) harness.ToolOutput { return harness.ToolOutput{Text: string(code), Code: code} }
	depth := s.agentDepth()
	policy := s.runtime.childOptions.depth
	if policy.Exceeded(provider, depth) {
		return subagentFailure("DEPTH_EXCEEDED", "subagent depth %d exceeds maxDepth %d", depth+1, policy.Max(provider))
	}
	name, finish, code := s.children.names.Reserve(task.Name)
	if code != "" {
		return fail(code)
	}
	defer finish(false)
	root := s.lead()
	root.mu.Lock()
	defer root.mu.Unlock()
	if s != root {
		if root.activeSessionLocked(s.id) != s {
			return subagentFailure("UNAUTHORIZED", "inactive sender")
		}
		s.mu.Lock()
		defer s.mu.Unlock()
	}
	path := agenttree.ChildPath(s.agentPath(), name)
	if why := s.checkChildSlotLocked(); why != nil {
		return *why
	}
	if ctx.Err() != nil || s.runtime.ctx.Err() != nil {
		return fail("ABORTED")
	}

	delegated := s.delegationSettings()
	// Each worker owns its lease, registry, queue and cancellation. Only
	// the fork provider can import completed conversation events.
	job, err := childMessage(map[string]any{"kind": "agent-message", "form": "relay", "senderSessionId": s.id},
		"Agent "+s.agentPath()+" sent a message: ", task.Prompt, sdkChildGuidance)
	if err != nil {
		return fail("subagent_start_failed")
	}
	id := sdkRequestUUID()
	r := s.runtime
	log, err := r.sessionStorage.open(r.app.Journal.Root, id, s.directory.current, false)
	if err != nil {
		return fail("subagent_start_failed")
	}
	started := false
	defer func() {
		if !started {
			_ = log.close()
		}
	}()
	if !log.native {
		return fail("subagent_start_failed")
	}
	log.nativeParent = s.id
	log.nativeDepth = depth + 1
	child := &sdkSession{id: id, runtime: r, timeline: log, replay: make(map[int][]harness.AssistantReplay),
		child: &sdkChild{flow: flow, root: root, parentID: s.id, parent: s, provider: provider, name: path, label: task.Label, settled: make(chan struct{})}}
	if child.inheritPreset(s) != nil {
		return fail("subagent_start_failed")
	}
	child.choice.Store(s.choice.Load())
	first, err := child.prepareChildLocked()
	if err != nil {
		return fail("subagent_start_failed")
	}
	selected, err := child.recordEventLocked("model/selection", map[string]string{"provider": child.routeOwner().provider, "model": child.activeModel()}, false, 0, 0)
	if err != nil {
		return fail("subagent_start_failed")
	}
	// The descriptor is the first event owned by the child. Seed permission
	// facts once, after model selection and before the first user input.
	seed := []sdkEvent{first, selected}
	for _, setting := range delegated {
		event, err := child.recordEventLocked(setting.kind, setting.data, false, 0, 0)
		if err != nil || child.permissions.fold(event, true) != nil {
			return fail("subagent_start_failed")
		}
		seed = append(seed, event)
	}
	input, err := child.recordEventLocked("agent/inbox/spliced", nextTurnSplice(0, 0, job.message), false, 0, 0)
	if err != nil {
		return fail("subagent_start_failed")
	}
	catalog := map[string]any{"version": 3, "childId": id, "childCreatedAt": log.createdAt, "mode": "continuable", "name": name, "label": task.Label}
	entry, err := s.recordEventLocked("subagent/catalog", catalog, false, 0, 0)
	if err != nil {
		return fail("subagent_start_failed")
	}
	finish(true)
	entryState := &sdkChildEntry{owner: s.id, ID: id, CreatedAt: log.createdAt, Name: path, Label: task.Label, Mode: "continuable"}
	root.children.catalog = append(root.children.catalog, entryState)
	r.conn.frame(map[string]any{"jsonrpc": "2.0", "method": "subagent.started", "params": map[string]string{
		"parentSessionId": s.id, "childSessionId": id}}, true)
	for _, event := range seed {
		if child.publishEventLocked(event) != nil {
			return fail("subagent_start_failed")
		}
	}
	if s.publishEventLocked(entry) != nil || child.publishEventLocked(input) != nil {
		return fail("subagent_start_failed")
	}
	child.queue = append(child.queue, job)
	if flow != nil {
		flow.child = child
	}
	started = root.activateChildLocked(entryState, child)
	if !started {
		return fail("ABORTED")
	}
	return harness.ToolOutput{Text: "started subagent " + path, Activation: &harness.Activation{Kind: "activation", Name: path}}
}

func (c sdkChild) notice(id string) (sdkJob, error) {
	summary := "Background subagent " + c.name
	switch c.reason {
	case "completed":
		summary += " finished and will do no further work unless you send it more."
	case "max-tokens":
		summary += " ran out of room before it finished."
	case "aborted":
		summary += " was stopped before it finished."
	default:
		summary += " failed before it finished."
	}
	texts := []string{summary}
	if c.omitClosing {
		texts = append(texts, "It sent you a message just before finishing, so its closing message is omitted.")
	} else if c.answer == "" {
		texts = append(texts, "It left no closing message.")
	} else {
		texts = append(texts, "Its closing message:", c.answer)
	}
	return childMessage(map[string]any{"kind": "subagent-settled", "form": "notice", "summary": summary, "senderSessionId": id, "stopReason": c.reason}, texts...)
}

// Slot accounting belongs to the root. The closing notice belongs only
// to the direct parent, and only while that parent's activation is online.
func (s *sdkSession) finishChild() {
	s.runtime.mcp.Forget(s.id)
	c := s.child
	closeErr := s.timeline.close()
	s.childHook(subagentStop)
	if s.failure != nil || closeErr != nil || c.reason == "" {
		c.reason, c.answer = "error", ""
	}
	root := s.lead()
	root.mu.Lock()
	defer root.mu.Unlock()
	if s.runtime.ctx.Err() == nil {
		parent := root.activeSessionLocked(c.parentID)
		if parent != nil && c.flow == nil {
			if parent != root {
				parent.mu.Lock()
			}
			if parent == root || parent.idle != nil {
				job, err := c.notice(s.id)
				if err == nil {
					if parent.idle != nil {
						err = parent.queueStepInputLocked(job.message)
					} else {
						err = parent.enqueueSDKJobLocked(job)
					}
				}
				if err != nil {
					parent.failure = err
				} else {
					if parent.maintenance != nil {
						parent.wakeAfterMaintenance = true
					}
					parent.kickLocked()
				}
			}
			if parent != root {
				parent.mu.Unlock()
			}
		}
		params := map[string]any{"provider": c.provider, "agentId": s.id, "parentSessionId": c.parentID,
			"childSessionId": s.id, "status": "error", "stopReason": c.reason}
		if c.reason == "completed" {
			params["status"] = "ok"
		}
		if c.answer != "" {
			params["lastAssistantMessage"] = []harness.ClosingBlock{{Type: "text", Text: c.answer}}
		}
		s.runtime.conn.frame(map[string]any{"jsonrpc": "2.0", "method": "subagent.finished", "params": params}, true)
	}
	if member := root.children.find(s.id); member != nil && member.live == s {
		member.live = nil
	}
	close(c.settled)
	root.children.active--
	if root.children.active == 0 {
		close(root.children.idle)
		root.children.idle = nil
	}
}
