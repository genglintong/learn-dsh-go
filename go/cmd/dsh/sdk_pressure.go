package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"

	"dsh-lesson/harness"
)

type sdkPressurePolicy struct {
	ratio  float64
	retain *int
}

var pressureRatioSyntax = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)
var pressureRetainSyntax = regexp.MustCompile(`^[0-9]+$`)

func readPressurePolicy() (sdkPressurePolicy, error) {
	policy := sdkPressurePolicy{ratio: 0.8}
	if raw, configured := os.LookupEnv("DSH_COMPACTION_THRESHOLD_RATIO"); configured {
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil || !pressureRatioSyntax.MatchString(raw) || !(value > 0 && value <= 1) {
			return policy, harness.Code("invalid_config")
		}
		policy.ratio = value
	}
	if raw, configured := os.LookupEnv("DSH_COMPACTION_RETAIN_TOKENS"); configured {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || !pressureRetainSyntax.MatchString(raw) || value > 1<<53-1 {
			return policy, harness.Code("invalid_config")
		}
		retain := int(value)
		policy.retain = &retain
	} else if policy.ratio <= 0.16 {
		return policy, harness.Code("invalid_config")
	}
	return policy, nil
}

func (policy sdkPressurePolicy) budget(capacity, maxTokens int64) (threshold int64, retain int, valid bool) {
	inputBudget := capacity - maxTokens
	threshold = int64(math.Floor(math.Min(float64(capacity)*policy.ratio, float64(inputBudget-65536))))
	retain = int(math.Floor(float64(inputBudget) * 0.16))
	if policy.retain != nil {
		retain = *policy.retain
	}
	return threshold, retain, threshold > 0 && int64(retain) < threshold
}

func estimateSurfaceTokens(nodes []sdkSurfaceNode, price func(sdkSurfaceNode) int) int64 {
	var total int64
	for _, node := range nodes {
		total += int64(price(node))
	}
	return total
}

func lastEventRow(rows []sdkEventRow, kind string) int {
	for index := len(rows) - 1; index >= 0; index-- {
		if rows[index].Event.Type == kind {
			return index
		}
	}
	return -1
}

func measurePressure(rows []sdkEventRow, header sdkRequestHeader, surface sdkSurface, price func(sdkSurfaceNode) int) (int64, error) {
	var toolTokens int64
	if len(header.Tools) > 0 {
		length, err := sdkJSONStringLength(header.Tools)
		if err != nil {
			return 0, err
		}
		toolTokens = 4 + int64((length+3)/4)
	}
	current := toolTokens + estimateSurfaceTokens(surface.nodes, price)
	last := lastEventRow(rows, "assistant/message")
	if last < 0 {
		return current, nil
	}
	prefix := rows[:last]
	index := lastEventRow(prefix, "request/header")
	if index < 0 {
		return current, nil
	}
	var request sdkHeaderEvent
	if err := json.Unmarshal(prefix[index].Event.Data, &request); err != nil {
		return 0, harness.Code("session_corrupt")
	}
	if !sameRequestHeader(&request.Header, &header) {
		return current, nil
	}
	var assistant struct {
		Usage  *harness.TokenUsage `json:"usage"`
		Stream []sdkAnchorRecord   `json:"stream"`
	}
	if json.Unmarshal(rows[last].Event.Data, &assistant) != nil {
		return 0, harness.Code("session_corrupt")
	}
	if assistant.Usage == nil {
		return current, nil
	}
	streamTokens, err := sdkAssistantStreamTokens(assistant.Stream)
	if err != nil {
		return 0, err
	}
	before, err := buildSDKSurface(prefix)
	if err != nil {
		return 0, err
	}
	// The baseline prices the request before the assistant and the original provider reply.
	// Its difference from the current surface includes rewrites of that same reply.
	anchor := toolTokens + estimateSurfaceTokens(before.nodes, price) + int64(streamTokens)
	return current + max(0, assistant.Usage.TotalTokens-anchor), nil
}

func (s *sdkSession) compactBeforeStep(turn int) ([]harness.Message, error) {
	previous := s.requests.header
	context := s.activeContext()
	if previous == nil || context.ContextWindow == 0 {
		return nil, nil
	}
	header := *previous
	switching := header.Config.Provider != context.Provider || header.Config.Model != context.Model
	if switching {
		header.AdapterDefaults = nil
		header.Config = sdkCallConfig{Provider: context.Provider, Model: context.Model, GenerationControls: s.controls}
		if header.Config.MaxTokens == 0 {
			_, header.Config.MaxTokens = s.routeOwner().routeDefaults(context.Provider, context.Model)
			if previous.Config.MaxTokens != 0 && (previous.AdapterDefaults == nil || !previous.AdapterDefaults.MaxTokens) {
				header.Config.MaxTokens = previous.Config.MaxTokens
			}
		}
	}
	unavailable := func(detail string) error {
		if !switching {
			return nil
		}
		return &harness.ProviderError{Code: "MODEL_SWITCH_COMPACTION_FAILED", Detail: fmt.Sprintf(
			"Cannot switch to %s/%s: context compaction failed: %s. The previous request model is preserved.",
			context.Provider, context.Model, detail)}
	}
	threshold, retain, valid := s.runtime.pressure.budget(context.ContextWindow, header.Config.MaxTokens)
	if !valid {
		return nil, unavailable("invalid context budget")
	}
	changed := false
	pruningChecked := false
	price := requestTokenEstimator(header.Config.Provider, s.runtime.images, s.routeOwner().imagePolicy(header.Config.Model))
	for attempt := 0; ; {
		s.mu.Lock()
		rows, err := s.timeline.read()
		s.mu.Unlock()
		if err != nil {
			return nil, err
		}
		surface, err := buildSDKSurface(rows)
		if err != nil {
			return nil, err
		}
		total, err := measurePressure(rows, header, surface, price)
		if err != nil {
			return nil, err
		}
		if total < threshold {
			break
		}
		if !pruningChecked {
			pruningChecked = true
			s.mu.Lock()
			pruned, err := s.pruneResultsLocked(surface)
			s.mu.Unlock()
			if err != nil {
				return nil, err
			}
			if pruned {
				changed = true
				continue
			}
		}
		if attempt == 2 {
			if err := unavailable("context still exceeds the threshold after two summaries"); err != nil {
				return nil, err
			}
			break
		}
		cut := surface.cut(retain, price)
		if cut == 0 {
			if err := unavailable("no safe compaction range"); err != nil {
				return nil, err
			}
			break
		}
		result := s.compactHistory("", &turn, &sdkCompactionPlan{surface: surface, cut: cut})
		attempt++
		if err := s.runtime.ctx.Err(); err != nil {
			return nil, err
		}
		if result.SourceSeq == 0 {
			if err := unavailable("summary did not produce a usable checkpoint"); err != nil {
				return nil, err
			}
			break
		}
		changed = true
	}
	if err := s.runtime.ctx.Err(); err != nil {
		return nil, err
	}
	if !changed {
		return nil, nil
	}
	return s.projectedMessages()
}
