package harness

import "encoding/json"

// SessionTokenUsage contains the four disjoint provider counters in the original session view.
type SessionTokenUsage struct {
	UncachedInputTokens int64 `json:"uncachedInputTokens"`
	OutputTokens        int64 `json:"outputTokens"`
	CacheReadTokens     int64 `json:"cacheReadTokens"`
	CacheWriteTokens    int64 `json:"cacheWriteTokens"`
}

type sessionUsageAttempt struct {
	turn    int64
	step    int64
	buckets SessionTokenUsage
}

// SessionUsageProjection folds settled usage in log order, including an open turn.
type SessionUsageProjection struct {
	totals SessionTokenUsage
	last   *sessionUsageAttempt
}

func (p *SessionUsageProjection) Totals() SessionTokenUsage { return p.totals }

func (p *SessionUsageProjection) Apply(event TurnUsageEvent) error {
	switch event.Type {
	case "assistant/message", "assistant/attempt", "llm/retry-started":
	default:
		return nil
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(event.Data, &fields) != nil || fields == nil {
		return Code("session_corrupt")
	}
	turn, haveTurn := decodedTokenCount(fields["turn"])
	step, haveStep := decodedTokenCount(fields["step"])
	matches := haveTurn && haveStep && p.last != nil && p.last.turn == turn && p.last.step == step
	if event.Type == "llm/retry-started" {
		if matches {
			p.last = nil
		}
		return nil
	}
	sample := reportedUsageSample(event.Type, fields)
	if sample == nil {
		return nil
	}
	buckets, valid := sessionUsageBuckets(sample)
	if !valid || !haveTurn || !haveStep {
		return Code("session_corrupt")
	}
	var previous SessionTokenUsage
	if matches {
		previous = p.last.buckets
	}
	next := SessionTokenUsage{
		UncachedInputTokens: p.totals.UncachedInputTokens - previous.UncachedInputTokens + buckets.UncachedInputTokens,
		OutputTokens:        p.totals.OutputTokens - previous.OutputTokens + buckets.OutputTokens,
		CacheReadTokens:     p.totals.CacheReadTokens - previous.CacheReadTokens + buckets.CacheReadTokens,
		CacheWriteTokens:    p.totals.CacheWriteTokens - previous.CacheWriteTokens + buckets.CacheWriteTokens,
	}
	for _, count := range []int64{next.UncachedInputTokens, next.OutputTokens, next.CacheReadTokens, next.CacheWriteTokens} {
		if count < 0 || count > maxTokenCount {
			return Code("session_corrupt")
		}
	}
	p.totals = next
	p.last = &sessionUsageAttempt{turn: turn, step: step, buckets: buckets}
	return nil
}

func reportedUsageSample(eventType string, fields map[string]json.RawMessage) json.RawMessage {
	if eventType == "assistant/message" && fields["usage"] != nil {
		return fields["usage"]
	}
	return lastStreamUsage(fields["stream"])
}

// ReportedPromptPressure reads the last assistant sample without including its output.
func ReportedPromptPressure(event TurnUsageEvent) (*int64, error) {
	if event.Type != "assistant/message" && event.Type != "assistant/attempt" {
		return nil, nil
	}
	var data, fields map[string]json.RawMessage
	if json.Unmarshal(event.Data, &data) != nil || data == nil {
		return nil, Code("session_corrupt")
	}
	raw := reportedUsageSample(event.Type, data)
	if raw == nil {
		return nil, nil
	}
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return nil, Code("session_corrupt")
	}
	input, valid := decodedTokenCount(fields["inputTokens"])
	if !valid {
		return nil, Code("session_corrupt")
	}
	for _, name := range []string{"cacheReadTokens", "cacheWriteTokens"} {
		if value := fields[name]; value != nil && string(value) != "null" {
			count, valid := decodedTokenCount(value)
			if !valid || input+count > maxTokenCount {
				return nil, Code("session_corrupt")
			}
			input += count
		}
	}
	return &input, nil
}

func sessionUsageBuckets(raw json.RawMessage) (SessionTokenUsage, bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return SessionTokenUsage{}, false
	}
	var buckets SessionTokenUsage
	for _, bucket := range []struct {
		key      string
		field    *int64
		optional bool
	}{
		{"inputTokens", &buckets.UncachedInputTokens, false},
		{"outputTokens", &buckets.OutputTokens, false},
		{"cacheReadTokens", &buckets.CacheReadTokens, true},
		{"cacheWriteTokens", &buckets.CacheWriteTokens, true},
	} {
		raw := fields[bucket.key]
		if bucket.optional && (raw == nil || string(raw) == "null") {
			continue
		}
		count, valid := decodedTokenCount(raw)
		if !valid {
			return SessionTokenUsage{}, false
		}
		*bucket.field = count
	}
	return buckets, true
}
