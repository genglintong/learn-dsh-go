package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/nativev4"
)

type sdkStepBoundary struct {
	Turn int `json:"turn"`
	Step int `json:"step"`
}

type sdkToolCall struct {
	sdkStepBoundary
	CallID    string `json:"callId"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type sdkToolError struct {
	Name   string `json:"name"`
	Code   string `json:"code"`
	Reason string `json:"reason,omitempty"`
}

var (
	sdkNotStarted     = sdkToolError{Name: "ToolNotStartedError", Code: "TOOL_NOT_STARTED"}
	sdkOutcomeUnknown = sdkToolError{Name: "ToolOutcomeUnknownError", Code: "TOOL_OUTCOME_UNKNOWN"}
)

type sdkToolResult struct {
	sdkStepBoundary
	Message struct {
		ID         string     `json:"id"`
		Role       string     `json:"role"`
		Content    []sdkBlock `json:"content"`
		ToolCallID string     `json:"toolCallId"`
		IsError    bool       `json:"isError"`
		Source     struct {
			Kind   string `json:"kind"`
			CallID string `json:"callId"`
		} `json:"source"`
	} `json:"message"`
	Error *sdkToolError `json:"error,omitempty"`
	Meta  any           `json:"meta,omitempty"`
}

type sdkToolMeta struct {
	Path string `json:"path,omitempty"`
	*harness.Activation
}

type sdkAssistantBlock struct {
	Type      string  `json:"type"`
	Text      *string `json:"text,omitempty"`
	ID        string  `json:"id,omitempty"`
	Name      string  `json:"name,omitempty"`
	Arguments *string `json:"arguments,omitempty"`
}

type sdkAssistantSource struct {
	Kind        string          `json:"kind"`
	Provider    string          `json:"provider"`
	Model       string          `json:"model"`
	ReplayState json.RawMessage `json:"replayState,omitempty"`
}

type sdkAssistantReplay struct {
	Response struct {
		Kind    string `json:"kind"`
		Version int    `json:"version"`
		Model   string `json:"model"`
	} `json:"response"`
	Blocks []sdkReplayBlock `json:"blocks"`
}

type sdkReplayBlock struct {
	Type      string          `json:"type"`
	Signature json.RawMessage `json:"signature,omitempty"`
}

type sdkAssistant struct {
	sdkStepBoundary
	Stream      []harness.AssistantStreamRecord `json:"stream"`
	Usage       *harness.TokenUsage             `json:"usage,omitempty"`
	Interrupted bool                            `json:"interrupted,omitempty"`
	Message     struct {
		ID      string              `json:"id"`
		Role    string              `json:"role"`
		Content []sdkAssistantBlock `json:"content"`
		Source  sdkAssistantSource  `json:"source"`
	} `json:"message"`
}

func (s *sdkSession) writeAssistant(at sdkStepBoundary, response harness.Message, interrupted bool) error {
	id, err := newSDKMessageID()
	if err != nil {
		return err
	}
	data := sdkAssistant{sdkStepBoundary: at, Stream: response.Stream, Usage: response.Usage, Interrupted: interrupted}
	if data.Stream == nil {
		data.Stream = []harness.AssistantStreamRecord{}
	}
	data.Message.ID, data.Message.Role = id, "assistant"
	data.Message.Source = sdkAssistantSource{Kind: "model", Provider: s.routeOwner().provider, Model: s.activeModel()}
	data.Message.Content = sdkAssistantBlocks(response)
	if response.ReplayModel == s.activeModel() && response.ReplayModel != "" {
		data.Message.Source.ReplayState, err = encodeSDKReplay(response, data.Message.Content)
		if err != nil {
			return err
		}
	}
	return s.event("assistant/message", data)
}

func (s *sdkSession) writeAssistantAttempt(at sdkStepBoundary, stream []harness.AssistantStreamRecord) error {
	return s.event("assistant/attempt", struct {
		sdkStepBoundary
		Stream []harness.AssistantStreamRecord `json:"stream"`
	}{at, stream})
}

func encodeSDKReplay(message harness.Message, content []sdkAssistantBlock) (json.RawMessage, error) {
	state := sdkAssistantReplay{Blocks: make([]sdkReplayBlock, len(content))}
	state.Response.Kind, state.Response.Version, state.Response.Model = "deepseek-messages", 1, message.ReplayModel
	for i, block := range content {
		state.Blocks[i].Type = block.Type
		if block.Type == "reasoning" && message.Blocks[i].Signature != nil {
			signature, err := json.Marshal(message.Blocks[i].Signature)
			if err != nil {
				return nil, err
			}
			state.Blocks[i].Signature = signature
		}
	}
	return json.Marshal(state)
}

func sdkAssistantBlocks(response harness.Message) []sdkAssistantBlock {
	blocks := make([]sdkAssistantBlock, 0, len(response.Blocks)+1)
	byID := make(map[string]sdkAssistantBlock, len(response.ToolCalls))
	for _, call := range response.ToolCalls {
		arguments := call.Function.Arguments
		byID[call.ID] = sdkAssistantBlock{Type: "tool-call", ID: call.ID, Name: call.Function.Name, Arguments: &arguments}
	}
	if response.Blocks != nil {
		for _, block := range response.Blocks {
			if block.Type == "text" || block.Type == "reasoning" {
				text := block.Text
				blocks = append(blocks, sdkAssistantBlock{Type: block.Type, Text: &text})
			} else {
				blocks = append(blocks, byID[block.CallID])
			}
		}
		return blocks
	}
	if response.Content != "" || len(response.ToolCalls) == 0 {
		blocks = append(blocks, sdkAssistantBlock{Type: "text", Text: &response.Content})
	}
	for _, call := range response.ToolCalls {
		blocks = append(blocks, byID[call.ID])
	}
	return blocks
}

func (data sdkAssistant) response() (harness.Message, error) {
	if data.Message.Role != "assistant" || data.Message.Content == nil || data.Stream == nil {
		return harness.Message{}, harness.Code("session_corrupt")
	}
	response := harness.Message{Role: "assistant"}
	var text strings.Builder
	seen := make(map[string]bool)
	for _, block := range data.Message.Content {
		switch {
		case block.Type == "text" && block.Text != nil:
			text.WriteString(*block.Text)
			response.Blocks = append(response.Blocks, harness.AssistantBlock{Type: "text", Text: *block.Text})
		case block.Type == "reasoning" && block.Text != nil:
			response.Blocks = append(response.Blocks, harness.AssistantBlock{Type: "reasoning", Text: *block.Text})
		case !data.Interrupted && block.Type == "tool-call" && block.ID != "" && !seen[block.ID] && block.Name != "" && block.Arguments != nil:
			seen[block.ID] = true
			call := harness.ToolCall{ID: block.ID, Type: "function", Function: harness.ToolFunction{Name: block.Name, Arguments: *block.Arguments}}
			response.ToolCalls = append(response.ToolCalls, call)
			response.Blocks = append(response.Blocks, harness.AssistantBlock{Type: "tool_use", CallID: block.ID})
		default:
			return harness.Message{}, harness.Code("session_corrupt")
		}
	}
	response.Content = text.String()
	data.restoreReplay(&response)
	return response, nil
}

func (data sdkAssistant) restoreReplay(message *harness.Message) {
	source := data.Message.Source
	var state sdkAssistantReplay
	if source.Kind != "model" || source.Model == "" || json.Unmarshal(source.ReplayState, &state) != nil ||
		state.Response.Kind != "deepseek-messages" || state.Response.Version != 1 || state.Response.Model != source.Model ||
		len(state.Blocks) != len(data.Message.Content) {
		return
	}
	// Validate the whole envelope before using any provider-specific signature.
	signatures := make([]*string, len(state.Blocks))
	for i, block := range state.Blocks {
		if block.Type != data.Message.Content[i].Type {
			return
		}
		if len(block.Signature) > 0 && (block.Type != "reasoning" || json.Unmarshal(block.Signature, &signatures[i]) != nil || signatures[i] == nil) {
			return
		}
	}
	message.ReplayModel = source.Model
	for i := range message.Blocks {
		message.Blocks[i].Signature = signatures[i]
	}
}

type sdkPendingCall struct {
	call    harness.ToolCall
	started int
	settled bool
}

type sdkStepTools []sdkPendingCall

func newSDKStepTools(calls []harness.ToolCall) sdkStepTools {
	steps := make(sdkStepTools, len(calls))
	for i, call := range calls {
		steps[i].call = call
	}
	return steps
}

func (tools sdkStepTools) pending(id string) *sdkPendingCall {
	for i := range tools {
		if tools[i].call.ID == id && !tools[i].settled {
			return &tools[i]
		}
	}
	return nil
}

func (tools sdkStepTools) unsettled() bool {
	for _, call := range tools {
		if !call.settled {
			return true
		}
	}
	return false
}

func (call sdkPendingCall) acceptsResult(source []int, failure *sdkToolError) bool {
	if call.started == 0 {
		return len(source) == 0 && failure != nil && *failure == sdkNotStarted
	}
	if len(source) != 1 || source[0] != call.started {
		return false
	}
	if failure == nil {
		return true
	}
	synthetic := failure.Code == sdkNotStarted.Code || failure.Code == sdkOutcomeUnknown.Code ||
		failure.Name == sdkNotStarted.Name || failure.Name == sdkOutcomeUnknown.Name
	return !synthetic || *failure == sdkOutcomeUnknown
}

func (s *sdkSession) writeToolStart(at sdkStepBoundary, call *sdkPendingCall) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data := sdkToolCall{at, call.call.ID, call.call.Function.Name, call.call.Function.Arguments}
	entry, err := s.recordEventLocked("tool/call", data, true, 0, 0)
	if err == nil {
		call.started = entry.Seq
	}
	return err
}

type sdkSettledTool struct {
	meta       map[string]any
	activation *harness.Activation
	call       *sdkPendingCall
	message    harness.Message
	failure    *sdkToolError
	synthetic  bool
	path       string
}

func (s *sdkSession) writeToolResult(at sdkStepBoundary, result sdkSettledTool, time int64, publish bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var id string
	if result.synthetic {
		id = fmt.Sprintf("interrupted-tool-result-%s-%d", result.call.call.ID, s.seq+1)
	} else {
		var err error
		id, err = newSDKMessageID()
		if err != nil {
			return err
		}
	}
	data := sdkToolResult{sdkStepBoundary: at, Error: result.failure}
	data.Message.ID, data.Message.Role = id, "tool"
	data.Message.ToolCallID = result.call.call.ID
	data.Message.Source.Kind, data.Message.Source.CallID = "tool", data.Message.ToolCallID
	data.Message.IsError = result.message.IsError
	if result.call.call.Function.Name == "present" && result.meta != nil {
		if files := result.meta["presented"]; files != nil && !result.message.IsError && result.failure == nil && !result.synthetic {
			if err := s.recordLocked("deliverables/presented", map[string]any{"turn": at.Turn, "callId": data.Message.ToolCallID, "files": files}, publish); err != nil {
				return err
			}
		}
		result.meta = nil
	}
	data.Message.Content = []sdkBlock{{Type: "text", Text: &result.message.Content}}
	if len(result.message.ToolContent) != 0 {
		data.Message.Content = result.message.ToolContent
	}
	if result.meta != nil {
		data.Meta = result.meta
	} else if result.path != "" {
		data.Meta = &sdkToolMeta{Path: result.path}
	} else if result.activation != nil {
		data.Meta = &sdkToolMeta{Activation: result.activation}
	}
	_, err := s.recordEventLocked("tool/result", data, publish, time, result.call.started)
	if err == nil {
		if result.call.call.Function.Name == "skill" && result.failure == nil && !result.message.IsError && !result.synthetic {
			var args struct {
				Name string `json:"name"`
			}
			if json.Unmarshal([]byte(result.call.call.Function.Arguments), &args) == nil && args.Name == "office" {
				s.officeActive.Store(true)
			}
		}
		result.call.settled = true
	}
	return err
}

// The provider sees the pinned DSH recovery wording for each durable boundary.
func (s *sdkSession) repairToolResults(at sdkStepBoundary, tools sdkStepTools, time int64, publish bool) ([]harness.Message, error) {
	var history []harness.Message
	for i := range tools {
		call := &tools[i]
		if call.settled {
			continue
		}
		failure := &sdkNotStarted
		text := nativev4.NotStarted
		if call.started != 0 {
			failure = &sdkOutcomeUnknown
			text = nativev4.OutcomeUnknown
		}
		message := harness.Message{Role: "tool", ToolCallID: call.call.ID, Content: text, IsError: true}
		if err := s.writeToolResult(at, sdkSettledTool{call: call, message: message, failure: failure, synthetic: true}, time, publish); err != nil {
			return history, err
		}
		history = append(history, message)
	}
	return history, nil
}

func readSDKToolResult(raw json.RawMessage) (sdkToolResult, harness.Message, error) {
	var data sdkToolResult
	if json.Unmarshal(raw, &data) != nil || data.Message.Role != "tool" || data.Message.ToolCallID == "" ||
		data.Message.Source.Kind != "tool" || data.Message.Source.CallID != data.Message.ToolCallID ||
		len(data.Message.Content) == 0 ||
		data.Error != nil && !data.Message.IsError {
		return data, harness.Message{}, harness.Code("session_corrupt")
	}
	message := harness.Message{Role: "tool", ToolCallID: data.Message.ToolCallID, IsError: data.Message.IsError}
	blocks := data.Message.Content
	if len(blocks) == 1 && blocks[0].Type == "text" && blocks[0].Text != nil && blocks[0].Attachment == nil {
		message.Content = *blocks[0].Text
		return data, message, nil
	}
	text, hasImage, valid := harness.UserContentText(blocks)
	if !valid || !hasImage && len(blocks) < 2 || message.IsError {
		return data, harness.Message{}, harness.Code("session_corrupt")
	}
	message.Content = text
	message.ToolContent = blocks
	return data, message, nil
}
