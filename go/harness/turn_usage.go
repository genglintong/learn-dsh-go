package harness

import "encoding/json"

type TurnUsageEvent struct {
	Type string
	Data json.RawMessage
}

type TurnUsageRoute struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type TurnTokenUsage struct {
	UncachedInputTokens int64            `json:"uncachedInputTokens"`
	OutputTokens        int64            `json:"outputTokens"`
	TotalTokens         int64            `json:"totalTokens"`
	CacheReadTokens     *int64           `json:"cacheReadTokens,omitempty"`
	CacheWriteTokens    *int64           `json:"cacheWriteTokens,omitempty"`
	ReasoningTokens     *int64           `json:"reasoningTokens,omitempty"`
	Routes              []TurnUsageRoute `json:"routes,omitempty"`
}

func lastStreamUsage(raw json.RawMessage) json.RawMessage {
	var stream []struct {
		Type  string `json:"type"`
		Chunk struct {
			Type  string          `json:"type"`
			Usage json.RawMessage `json:"usage"`
		} `json:"chunk"`
	}
	if json.Unmarshal(raw, &stream) != nil {
		return nil
	}
	for index := len(stream) - 1; index >= 0; index-- {
		if record := stream[index]; record.Type == "chunk" && record.Chunk.Type == "usage" {
			return record.Chunk.Usage
		}
	}
	return nil
}

func turnUsageRoute(raw json.RawMessage) []TurnUsageRoute {
	var message struct {
		Source TurnUsageRoute `json:"source"`
	}
	if json.Unmarshal(raw, &message) == nil && message.Source.Provider != "" && message.Source.Model != "" {
		return []TurnUsageRoute{message.Source}
	}
	return nil
}

func accountTurnAttempt(raw json.RawMessage) (TurnTokenUsage, bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return TurnTokenUsage{}, false
	}
	input, haveInput := decodedTokenCount(fields["inputTokens"])
	output, haveOutput := decodedTokenCount(fields["outputTokens"])
	if !haveInput || !haveOutput {
		return TurnTokenUsage{}, false
	}
	attempt := TurnTokenUsage{UncachedInputTokens: input, OutputTokens: output}
	for _, field := range []struct {
		name   string
		target **int64
	}{{"cacheReadTokens", &attempt.CacheReadTokens}, {"cacheWriteTokens", &attempt.CacheWriteTokens},
		{"reasoningTokens", &attempt.ReasoningTokens}} {
		if value, present := fields[field.name]; present {
			count, ok := decodedTokenCount(value)
			if !ok {
				return TurnTokenUsage{}, false
			}
			*field.target = &count
		}
	}
	if attempt.ReasoningTokens != nil && *attempt.ReasoningTokens > output {
		return TurnTokenUsage{}, false
	}
	knownInput := input
	for _, count := range []*int64{attempt.CacheReadTokens, attempt.CacheWriteTokens} {
		if count != nil {
			knownInput += *count
		}
	}
	bothCaches := attempt.CacheReadTokens != nil && attempt.CacheWriteTokens != nil
	if total, present := fields["totalTokens"]; present {
		count, ok := decodedTokenCount(total)
		if !ok || count-output < knownInput || (bothCaches && count-output != knownInput) {
			return TurnTokenUsage{}, false
		}
		attempt.TotalTokens = count
	} else if bothCaches && knownInput+output <= maxTokenCount {
		attempt.TotalTokens = knownInput + output
	} else {
		return TurnTokenUsage{}, false
	}
	return attempt, true
}

func optionalTurnSum(sum, count *int64) *int64 {
	if sum == nil || count == nil {
		return nil
	}
	next := *sum + *count
	return &next
}

func aggregateTurnUsage(attempts []TurnTokenUsage) *TurnTokenUsage {
	if len(attempts) == 0 {
		return nil
	}
	var zero int64
	totals := TurnTokenUsage{CacheReadTokens: &zero, CacheWriteTokens: &zero, ReasoningTokens: &zero}
	seen := make(map[string]bool)
	allAttributed := true
	for _, attempt := range attempts {
		totals.TotalTokens += attempt.TotalTokens
		if totals.TotalTokens > maxTokenCount {
			return nil
		}
		// The exact total bounds every summed component.
		totals.UncachedInputTokens += attempt.UncachedInputTokens
		totals.OutputTokens += attempt.OutputTokens
		totals.CacheReadTokens = optionalTurnSum(totals.CacheReadTokens, attempt.CacheReadTokens)
		totals.CacheWriteTokens = optionalTurnSum(totals.CacheWriteTokens, attempt.CacheWriteTokens)
		totals.ReasoningTokens = optionalTurnSum(totals.ReasoningTokens, attempt.ReasoningTokens)
		if len(attempt.Routes) == 0 {
			allAttributed = false
			continue
		}
		route := attempt.Routes[0]
		key := route.Provider + "\x00" + route.Model
		if !seen[key] {
			seen[key] = true
			totals.Routes = append(totals.Routes, route)
		}
	}
	if !allAttributed {
		totals.Routes = nil
	}
	return &totals
}

// DeriveTurnTokenUsage projects exact usage from the complete durable event slice for one turn.
func DeriveTurnTokenUsage(events []TurnUsageEvent) *TurnTokenUsage {
	if len(events) == 0 || events[0].Type != "turn/start" {
		return nil
	}
	var start map[string]json.RawMessage
	if json.Unmarshal(events[0].Data, &start) != nil {
		return nil
	}
	turn, valid := decodedTokenCount(start["turn"])
	if !valid || turn == 0 {
		return nil
	}
	const (
		idle = iota
		open
		failed
		answered
		retry
	)
	state := idle
	var step int64
	var attempts []TurnTokenUsage
	for index, event := range events[1:] {
		switch event.Type {
		case "turn/start":
			return nil
		case "turn/end", "step/start", "step/end", "assistant/message", "assistant/attempt", "llm/retry", "llm/retry-started":
		default:
			continue
		}
		var data map[string]json.RawMessage
		if json.Unmarshal(event.Data, &data) != nil {
			return nil
		}
		currentTurn, valid := decodedTokenCount(data["turn"])
		if !valid || currentTurn != turn {
			return nil
		}
		if event.Type == "turn/end" {
			if state == idle && index == len(events)-2 {
				return aggregateTurnUsage(attempts)
			}
			return nil
		}
		currentStep, valid := decodedTokenCount(data["step"])
		if !valid || currentStep == 0 || (event.Type != "step/start" && currentStep != step) {
			return nil
		}
		switch event.Type {
		case "step/start":
			if state != idle {
				return nil
			}
			step, state = currentStep, open
		case "assistant/message", "assistant/attempt":
			if state != open {
				return nil
			}
			final := event.Type == "assistant/message"
			sample := data["usage"]
			if !final || len(sample) == 0 || string(sample) == "null" {
				sample = lastStreamUsage(data["stream"])
			}
			attempt, valid := accountTurnAttempt(sample)
			if !valid {
				return nil
			}
			state = failed
			if final {
				attempt.Routes = turnUsageRoute(data["message"])
				state = answered
			}
			attempts = append(attempts, attempt)
		case "llm/retry":
			if state != failed {
				return nil
			}
			state = retry
		case "llm/retry-started":
			if state != retry {
				return nil
			}
			state = open
		case "step/end":
			if state == idle || state == open {
				return nil
			}
			state = idle
		}
	}
	return nil
}
