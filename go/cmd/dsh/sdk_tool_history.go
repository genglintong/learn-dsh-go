package main

import (
	"bytes"
	"encoding/json"
	"slices"

	"dsh-lesson/harness"
)

type sdkDeveloperData struct {
	sdkStepBoundary
	HeaderSeq *int                `json:"headerSeq,omitempty"`
	Message   sdkDeveloperMessage `json:"message"`
}

type sdkDeveloperMessage struct {
	ID      string               `json:"id"`
	Role    string               `json:"role"`
	Content []harness.ToolChange `json:"content"`
	Source  sdkDeveloperSource   `json:"source"`
}

type sdkDeveloperSource struct {
	Kind string `json:"kind"`
}

func readSDKDeveloper(event sdkEvent) (sdkDeveloperData, error) {
	var data sdkDeveloperData
	decoder := json.NewDecoder(bytes.NewReader(event.Data))
	decoder.DisallowUnknownFields()
	corrupt := harness.Code("session_corrupt")
	if decoder.Decode(&data) != nil || data.Turn < 1 || data.Step < 1 ||
		data.HeaderSeq != nil && *data.HeaderSeq < 1 || event.SurfaceOp != "append" || len(event.SourceEventSeqs) != 0 ||
		data.Message.Role != "developer" || !sdkUserID.MatchString(data.Message.ID) ||
		data.Message.Source.Kind != "tool-registry" || len(data.Message.Content) == 0 {
		return data, corrupt
	}
	seen := make(map[string]bool, len(data.Message.Content))
	for _, change := range data.Message.Content {
		if change.ToolName == "" || seen[change.ToolName] || change.Type != "tool-addition" && change.Type != "tool-removal" {
			return data, corrupt
		}
		seen[change.ToolName] = true
	}
	return data, nil
}

func (data sdkDeveloperData) projected() harness.Message {
	return harness.Message{Role: "developer", Developer: &harness.DeveloperMessage{ID: data.Message.ID, Changes: data.Message.Content}}
}

func toolChanges(previous, current []harness.ToolSchema) []harness.ToolChange {
	before, after := map[string]bool{}, map[string]bool{}
	for _, tool := range previous {
		before[tool.Name] = true
	}
	for _, tool := range current {
		after[tool.Name] = true
	}
	var changes []harness.ToolChange
	for _, tool := range current {
		if !before[tool.Name] {
			changes = append(changes, harness.ToolChange{Type: "tool-addition", ToolName: tool.Name})
		}
	}
	for _, tool := range previous {
		if !after[tool.Name] {
			changes = append(changes, harness.ToolChange{Type: "tool-removal", ToolName: tool.Name})
		}
	}
	return changes
}

type sdkToolHistory struct {
	headerSeq int
	active    []harness.ToolSchema
	expected  []harness.ToolChange
	declared  map[string]harness.ToolSchema
	available map[string]bool
	history   harness.ToolHistory
}

func (state *sdkToolHistory) header(seq int, tools []harness.ToolSchema, reset bool) {
	if state.headerSeq == 0 {
		reset = true
	} else {
		state.expected = toolChanges(state.active, tools)
	}
	for _, tool := range tools {
		if before, found := state.declared[tool.Name]; found {
			prior, _ := json.Marshal(before)
			next, _ := json.Marshal(tool)
			if !bytes.Equal(prior, next) {
				reset = true
				break
			}
		}
	}
	if reset {
		state.declared = make(map[string]harness.ToolSchema, len(tools))
		state.available = make(map[string]bool, len(tools))
		state.history = harness.ToolHistory{Tools: tools}
		for _, tool := range tools {
			state.declared[tool.Name] = tool
			state.available[tool.Name] = true
		}
	}
	state.headerSeq, state.active = seq, tools
}

func (state *sdkToolHistory) admit(seq int, data sdkDeveloperData) error {
	corrupt := harness.Code("session_corrupt")
	changes := data.Message.Content
	adds := slices.ContainsFunc(changes, func(change harness.ToolChange) bool { return change.Type == "tool-addition" })
	if seq != state.headerSeq+1 || !slices.Equal(changes, state.expected) ||
		adds != (data.HeaderSeq != nil) || adds && *data.HeaderSeq != state.headerSeq {
		return corrupt
	}
	update := harness.ToolUpdate{ID: data.Message.ID}
	for _, change := range changes {
		if change.Type == "tool-removal" {
			delete(state.available, change.ToolName)
			continue
		}
		index := slices.IndexFunc(state.active, func(tool harness.ToolSchema) bool { return tool.Name == change.ToolName })
		if index < 0 {
			return corrupt
		}
		tool := state.active[index]
		state.declared[tool.Name], state.available[tool.Name] = tool, true
		update.Additions = append(update.Additions, tool)
	}
	state.history.Updates = append(state.history.Updates, update)
	return nil
}

func (state *sdkToolHistory) snapshot() harness.ToolHistory {
	if len(state.active) != len(state.available) || slices.ContainsFunc(state.active, func(tool harness.ToolSchema) bool {
		return !state.available[tool.Name]
	}) {
		return harness.ToolHistory{Tools: state.active}
	}
	return state.history
}
