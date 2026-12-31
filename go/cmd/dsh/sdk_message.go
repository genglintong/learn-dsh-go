package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"

	"dsh-lesson/harness"
)

func matchesSpawnDescriptor(rows []sdkEventRow, label string) bool {
	if len(rows) == 0 || rows[0].Event.Type != "subagent/descriptor" {
		return false
	}
	var descriptor struct {
		Version               int
		Mode, Provider, Label string
	}
	return json.Unmarshal(rows[0].Event.Data, &descriptor) == nil && descriptor.Version == 3 &&
		descriptor.Mode == "continuable" && descriptor.Provider == "spawn" && descriptor.Label == label
}

func (s *sdkSession) activateChildLocked(entry *sdkChildEntry, child *sdkSession) bool {
	child.mu.Lock()
	defer child.mu.Unlock()
	child.kickLocked()
	if child.idle == nil {
		return false
	}
	if s.children.active == 0 {
		s.children.idle = make(chan struct{})
	}
	entry.live = child
	s.children.active++
	return true
}

func (s *sdkSession) sendMessage(ctx context.Context, args map[string]any) harness.ToolOutput {
	address, addressOK := args["agent"].(string)
	text, textOK := args["message"].(string)
	if len(args) != 2 || !addressOK || !textOK {
		return harness.ToolOutput{Code: "invalid_arguments", Text: "invalid_arguments"}
	}
	name := "lead"
	if s.child != nil {
		name = s.child.name
	}
	input, err := childMessage(map[string]any{"kind": "agent-message", "form": "relay", "senderSessionId": s.id},
		"Agent "+name+" sent a message: ", text)
	if err != nil {
		return subagentFailure("NOT_RESUMABLE", "message unavailable")
	}
	root := s.lead()
	for {
		root.mu.Lock()
		result, closing := root.deliverMessageLocked(ctx, s, address, input)
		root.mu.Unlock()
		if closing == nil {
			if result.Code == "" {
				result.Text = "message delivered to agent " + address
			}
			return result
		}
		// A drained activation owns its writer lease until finishChild.
		// Do not hold the root lock while waiting for that handoff.
		select {
		case <-closing:
		case <-ctx.Done():
			return harness.ToolOutput{Text: "Error: tool call aborted", Code: harness.ToolAborted}
		}
	}
}

// The root owns membership and slot accounting. If a child lock is also
// needed, always acquire the root first, including for a sibling message.
func (root *sdkSession) deliverMessageLocked(ctx context.Context, sender *sdkSession, address string, input sdkJob) (harness.ToolOutput, <-chan struct{}) {
	if ctx.Err() != nil || root.runtime.ctx.Err() != nil {
		return harness.ToolOutput{Text: "Error: tool call aborted", Code: harness.ToolAborted}, nil
	}
	if sender != root {
		caller := root.children.find(sender.id)
		if caller == nil || caller.live != sender {
			return subagentFailure("UNAUTHORIZED", "inactive sender"), nil
		}
	}
	if address != "lead" && !root.runtime.childOptions.query {
		return queryUnavailable(), nil
	}
	self := subagentFailure("UNAUTHORIZED", "send_message requires another agent in the subagent tree")
	if address == "lead" || address == root.id {
		if sender == root {
			return self, nil
		}
		if err := root.queueStepInputLocked(input.message); err != nil {
			return subagentFailure("NOT_RESUMABLE", "message unavailable"), nil
		}
		sender.child.omitClosing = sender.child.parentID == root.id
		if root.maintenance != nil {
			root.wakeAfterMaintenance = true
		}
		root.kickLocked()
		return harness.ToolOutput{}, nil
	}
	member := root.children.find(address)
	if member == nil {
		if strings.Contains(address, "/") {
			return subagentFailure("AGENT_NAME_NOT_FOUND", "agent name %q was not found in this subagent tree; use list_agents to see the names", address), nil
		}
		return subagentFailure("NOT_RESUMABLE", "subagent %q is unavailable", address), nil
	}
	if member.issue != "" {
		return subagentFailure("NOT_RESUMABLE", "subagent %q is unavailable", member.ID), nil
	}
	if member.ID == sender.id {
		return self, nil
	}
	if child := member.live; child != nil {
		child.mu.Lock()
		defer child.mu.Unlock()
		if child.idle == nil {
			return harness.ToolOutput{}, child.child.settled
		}
		if err := child.queueStepInputLocked(input.message); err != nil {
			return subagentFailure("NOT_RESUMABLE", "message unavailable"), nil
		}
		if sender.child != nil && sender.child.parentID == member.ID {
			sender.child.omitClosing = true
		}
		return harness.ToolOutput{}, nil
	}
	result := root.reopenChildLocked(ctx, member, input.message)
	if result.Code == "" && sender.child != nil && sender.child.parentID == member.ID {
		sender.child.omitClosing = true
	}
	return result, nil
}

// Resume the exact V4 generation. The public session/resume route continues
// to reject child IDs. Neither the descriptor nor the catalog is republished.
func (root *sdkSession) reopenChildLocked(ctx context.Context, entry *sdkChildEntry, message sdkUserMessage) harness.ToolOutput {
	unavailable := subagentFailure("NOT_RESUMABLE", "subagent %q is unavailable", entry.ID)
	storage := root.runtime.sessionStorage
	if entry.ID == root.id || entry.ID == "" || !storage.validID(entry.ID) || entry.Mode != "continuable" || entry.CreatedAt <= 0 {
		return unavailable
	}
	if why := root.checkChildSlotLocked(); why != nil {
		return *why
	}
	zipped := storage.compression == "zstd"
	path, err := findNativeSDKLog(storage.root, entry.ID, zipped)
	if err != nil || filepath.Base(path) != nativeSessionFilename(zipped) {
		return unavailable
	}
	log, err := openNativeSDKTimeline(storage.root, path, entry.ID, zipped)
	if err != nil {
		return unavailable
	}
	started := false
	defer func() {
		if !started {
			_ = log.close()
		}
	}()
	owner := entry.owner
	if owner == "" {
		owner = root.id
	}
	parent := root.activeSessionLocked(owner)
	if parent == nil {
		parent = root
	}
	log.nativeParent, log.createdAt, log.nativeDepth = owner, entry.CreatedAt, strings.Count(entry.Name, "/")+1
	child := &sdkSession{id: entry.ID, runtime: root.runtime, timeline: log, replay: make(map[int][]harness.AssistantReplay),
		child: &sdkChild{root: root, parentID: owner, parent: parent, resumed: true, name: entry.Name, label: entry.Label, settled: make(chan struct{})}}
	if child.restore(true, "") != nil {
		return unavailable
	}
	if ctx.Err() != nil || root.runtime.ctx.Err() != nil {
		return harness.ToolOutput{Text: "Error: tool call aborted", Code: harness.ToolAborted}
	}
	event, err := child.recordEventLocked("agent/inbox/spliced", nextStepSplice(len(child.directory.notices), 0, message), false, 0, 0)
	if err != nil {
		return unavailable
	}
	child.appendStepInputLocked(message)
	root.runtime.conn.frame(map[string]any{"jsonrpc": "2.0", "method": "subagent.started", "params": map[string]string{"parentSessionId": owner, "childSessionId": entry.ID}}, true)
	if child.publishEventLocked(event) != nil {
		return unavailable
	}
	started = root.activateChildLocked(entry, child)
	if !started {
		return unavailable
	}
	return harness.ToolOutput{}
}
