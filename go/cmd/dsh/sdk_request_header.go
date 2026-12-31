package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"dsh-lesson/harness"
)

type sdkCallConfig struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	harness.GenerationControls
}

type sdkCallDefaults struct {
	ReasoningEffort bool `json:"reasoningEffort,omitempty"`
	MaxTokens       bool `json:"maxTokens,omitempty"`
}

type sdkRequestHeader struct {
	Config          sdkCallConfig        `json:"config"`
	AdapterDefaults *sdkCallDefaults     `json:"adapterDefaults,omitempty"`
	Tools           []harness.ToolSchema `json:"tools,omitempty"`
}

type sdkHeaderEvent struct {
	Header       sdkRequestHeader `json:"header"`
	Reason       string           `json:"reason"`
	StartsSeries *bool            `json:"startsSeries,omitempty"`
}

type sdkRequestContext struct {
	Provider           string `json:"provider"`
	Model              string `json:"model"`
	ContextWindow      int64  `json:"contextWindow,omitempty"`
	SystemPromptUpdate string `json:"systemPromptUpdate,omitempty"`
}

type sdkRequestState struct {
	header        *sdkRequestHeader
	pendingModel  *sdkModelSelection
	context       *sdkRequestContext
	emitted       bool
	seriesPending bool
	toolHistory   sdkToolHistory
}

type sdkModelSelection struct {
	Provider        string `json:"provider"`
	Model           string `json:"model"`
	ReasoningEffort string `json:"reasoningEffort,omitempty"`
}

func selectionOfSDKHeader(header *sdkRequestHeader) sdkModelSelection {
	if header == nil {
		return sdkModelSelection{}
	}
	config := header.Config
	effort := config.ReasoningEffort
	if defaults := header.AdapterDefaults; defaults != nil && defaults.ReasoningEffort {
		effort = ""
	}
	return sdkModelSelection{Provider: config.Provider, Model: config.Model, ReasoningEffort: effort}
}

func (state *sdkRequestState) currentSelection() sdkModelSelection {
	if state.pendingModel != nil {
		return *state.pendingModel
	}
	return selectionOfSDKHeader(state.header)
}

func (state *sdkRequestState) acceptHeader(header *sdkRequestHeader) {
	state.header = header
	if state.pendingModel != nil && *state.pendingModel == selectionOfSDKHeader(header) {
		state.pendingModel = nil
	}
}

func (state *sdkRequestState) restoreModelSelection(event sdkEvent) error {
	var data struct {
		Provider        string          `json:"provider"`
		Model           string          `json:"model"`
		ReasoningEffort json.RawMessage `json:"reasoningEffort"`
	}
	decoder := json.NewDecoder(bytes.NewReader(event.Data))
	decoder.DisallowUnknownFields()
	if event.SurfaceOp != nil || len(event.SourceEventSeqs) != 0 || decoder.Decode(&data) != nil || data.Provider == "" || data.Model == "" {
		return harness.Code("session_corrupt")
	}
	var effort string
	if data.ReasoningEffort != nil && (json.Unmarshal(data.ReasoningEffort, &effort) != nil || effort == "") {
		return harness.Code("session_corrupt")
	}
	state.pendingModel = &sdkModelSelection{Provider: data.Provider, Model: data.Model, ReasoningEffort: effort}
	return nil
}

const maxSafeSDKInteger = 1<<53 - 1

func sdkPositiveInteger(number float64) bool {
	return number >= 1 && number <= maxSafeSDKInteger && math.Trunc(number) == number
}

func supportedEffort(effort string) bool {
	switch effort {
	case "off", "low", "high", "max":
		return true
	default:
		return false
	}
}

func parseSDKControls(raw map[string]json.RawMessage, provider, model string, disabled bool) (harness.GenerationControls, error) {
	var config harness.GenerationControls
	if value, present := raw["maxTokens"]; present {
		var parsed float64
		if json.Unmarshal(value, &parsed) != nil || !sdkPositiveInteger(parsed) {
			return config, harness.Code("initialize maxTokens must be a positive safe integer")
		}
		config.MaxTokens = int64(parsed)
	}
	if value, present := raw["reasoningEffort"]; present {
		effort, ok := nonemptyString(value)
		if !ok {
			return config, harness.Code("initialize reasoningEffort must be a non-empty string")
		}
		if !sdkMessagesProvider(provider) || !supportedEffort(effort) || disabled && effort != "off" {
			return config, harness.Code(fmt.Sprintf("provider %q model %q does not support reasoning effort %q", provider, model, effort))
		}
		config.ReasoningEffort = effort
	}
	return config, nil
}

func requestContext(provider, model string) (sdkRequestContext, error) {
	value := sdkRequestContext{Provider: provider, Model: model}
	if !sdkMessagesProvider(provider) {
		return value, nil
	}
	value.ContextWindow = 1_000_000
	if raw, found := os.LookupEnv("DSH_CONTEXT_WINDOW"); found {
		window, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if err != nil || !sdkPositiveInteger(window) {
			return value, harness.Code("invalid_config")
		}
		value.ContextWindow = int64(window)
	}
	if model == "deepseek-flash" || model == "deepseek-v4-pro" {
		value.ContextWindow = 1_048_576
	}
	if model == "deepseek-flash" {
		value.SystemPromptUpdate = "in-history"
	}
	return value, nil
}

func (s *sdkSession) requestHeader(definitions []harness.ToolDefinition) sdkRequestHeader {
	config := sdkCallConfig{Provider: s.routeOwner().provider, Model: s.activeModel(), GenerationControls: s.controls}
	var header sdkRequestHeader
	if sdkMessagesProvider(config.Provider) {
		defaults := sdkCallDefaults{ReasoningEffort: config.ReasoningEffort == "", MaxTokens: config.MaxTokens == 0}
		effort, limit := s.routeOwner().routeDefaults(config.Provider, config.Model)
		if defaults.ReasoningEffort {
			config.ReasoningEffort = effort
		}
		if defaults.MaxTokens {
			config.MaxTokens = limit
		}
		if defaults.ReasoningEffort || defaults.MaxTokens {
			header.AdapterDefaults = &defaults
		}
	}
	header.Config = config
	for _, definition := range definitions {
		header.Tools = append(header.Tools, definition.Function)
	}
	return header
}

func sameRequestHeader(a, b *sdkRequestHeader) bool {
	if a == nil || b == nil {
		return a == b
	}
	left, errA := json.Marshal(a)
	right, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(left, right)
}

func (state sdkRequestState) reasonFor(header *sdkRequestHeader) string {
	switch {
	case state.header == nil:
		return "initial"
	case !state.emitted:
		return "resume"
	case !sameRequestHeader(state.header, header):
		return "change"
	case state.seriesPending:
		return "series"
	default:
		return ""
	}
}

func (s *sdkSession) recordRequestBoundary(header sdkRequestHeader, at sdkStepBoundary) (harness.SDKRequestInput, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var input harness.SDKRequestInput
	if err := s.runtime.ctx.Err(); err != nil {
		return input, err
	}
	if reason := s.requests.reasonFor(&header); reason != "" {
		data := sdkHeaderEvent{Header: header, Reason: reason}
		if s.requests.seriesPending && reason != "series" {
			data.StartsSeries = &s.requests.seriesPending
		}
		event, err := newSDKEvent(s.seq+1, "request/header", data)
		if err != nil {
			return input, err
		}
		row := sdkEventRow{Event: event}
		var update sdkDeveloperData
		if previous := s.requests.header; previous != nil {
			if changes := toolChanges(previous.Tools, header.Tools); len(changes) > 0 {
				id, err := newSDKMessageID()
				if err != nil {
					return input, err
				}
				update = sdkDeveloperData{sdkStepBoundary: at, Message: sdkDeveloperMessage{
					ID: id, Role: "developer", Content: changes, Source: sdkDeveloperSource{Kind: "tool-registry"},
				}}
				if changes[0].Type == "tool-addition" {
					update.HeaderSeq = &event.Seq
				}
				developer, err := newSDKEvent(event.Seq+1, "developer/message", update)
				if err != nil {
					return input, err
				}
				row.AfterUser = []sdkEvent{developer}
			}
		}
		if err := s.appendLocked(row, true); err != nil {
			return input, err
		}
		s.requests.toolHistory.header(event.Seq, header.Tools, s.requests.seriesPending)
		s.requests.acceptHeader(&header)
		if len(row.AfterUser) > 0 {
			if err := s.requests.toolHistory.admit(row.AfterUser[0].Seq, update); err != nil {
				return input, err
			}
			message := update.projected()
			input.Developer = &message
		}
	}
	context := s.activeContext()
	if s.requests.context == nil || *s.requests.context != context {
		if err := s.recordLocked("request/context", context, true); err != nil {
			return input, err
		}
		s.requests.context = &context
	}
	if err := s.ensureTitleLocked(header.Config); err != nil {
		return input, err
	}
	s.requests.emitted = true
	s.requests.seriesPending = false
	input.ToolHistory = s.requests.toolHistory.snapshot()
	return input, nil
}

func (p *sdkProjection) requestEvent(event sdkEvent) error {
	corrupt := harness.Code("session_corrupt")
	if !p.open.stepActive || p.open.answered || event.SurfaceOp != nil || len(event.SourceEventSeqs) != 0 {
		return corrupt
	}
	state := &p.session.requests
	decoder := json.NewDecoder(bytes.NewReader(event.Data))
	decoder.DisallowUnknownFields()
	if event.Type == "request/context" {
		var data sdkRequestContext
		if decoder.Decode(&data) != nil || state.header == nil ||
			data.Provider != state.header.Config.Provider || data.Model != state.header.Config.Model ||
			data.ContextWindow < 0 || data.ContextWindow > maxSafeSDKInteger ||
			data.SystemPromptUpdate != "" && data.SystemPromptUpdate != "in-history" ||
			state.context != nil && *state.context == data {
			return corrupt
		}
		state.context = &data
		return nil
	}
	var data sdkHeaderEvent
	if decoder.Decode(&data) != nil || !data.Header.valid() ||
		data.StartsSeries != nil && (!*data.StartsSeries || data.Reason == "series") {
		return corrupt
	}
	switch data.Reason {
	case "initial":
		if state.header != nil {
			return corrupt
		}
	case "resume", "change", "series":
		if state.header == nil {
			return corrupt
		}
		same := sameRequestHeader(state.header, &data.Header)
		if data.Reason == "series" && !same || data.Reason == "change" && same {
			return corrupt
		}
	default:
		return corrupt
	}
	state.acceptHeader(&data.Header)
	state.seriesPending = false
	state.toolHistory.header(event.Seq, data.Header.Tools, data.Reason == "series" || data.StartsSeries != nil)
	return nil
}

func (header sdkRequestHeader) valid() bool {
	config := header.Config
	if config.Provider == "" || config.Model == "" || config.MaxTokens < 0 || config.MaxTokens > maxSafeSDKInteger ||
		config.ReasoningEffort != "" && !supportedEffort(config.ReasoningEffort) {
		return false
	}
	if defaults := header.AdapterDefaults; defaults != nil {
		if !(defaults.ReasoningEffort || defaults.MaxTokens) ||
			defaults.ReasoningEffort && config.ReasoningEffort == "" || defaults.MaxTokens && config.MaxTokens == 0 {
			return false
		}
	}
	seen := make(map[string]bool, len(header.Tools))
	for _, tool := range header.Tools {
		if tool.Name == "" || tool.Parameters == nil || seen[tool.Name] {
			return false
		}
		seen[tool.Name] = true
	}
	return true
}
