package harness

import (
	"encoding/json"
	"math"
)

const maxTokenCount = 1<<53 - 1

// TokenUsage is provider accounting for one response, including cache reads and writes.
type TokenUsage struct {
	InputTokens      int64  `json:"inputTokens"`
	OutputTokens     int64  `json:"outputTokens"`
	CacheReadTokens  *int64 `json:"cacheReadTokens,omitempty"`
	CacheWriteTokens *int64 `json:"cacheWriteTokens,omitempty"`
	TotalTokens      int64  `json:"totalTokens"`
}

func decodedTokenCount(raw json.RawMessage) (int64, bool) {
	var value *float64
	if json.Unmarshal(raw, &value) != nil || value == nil || *value < 0 || *value > maxTokenCount || math.Trunc(*value) != *value {
		return 0, false
	}
	return int64(*value), true
}

func (usage *TokenUsage) updateMessages(raw json.RawMessage) error {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return &ProviderError{Code: "MALFORMED_RESPONSE", Detail: "DeepSeek Messages expected a JSON object"}
	}
	for _, key := range []string{"input_tokens", "output_tokens", "cache_read_input_tokens", "cache_creation_input_tokens"} {
		if value, present := fields[key]; present {
			count, ok := decodedTokenCount(value)
			if !ok {
				return &ProviderError{Code: "MALFORMED_RESPONSE", Detail: "DeepSeek Messages stream: invalid " + key}
			}
			switch key {
			case "input_tokens":
				usage.InputTokens = count
			case "output_tokens":
				usage.OutputTokens = count
			case "cache_read_input_tokens":
				usage.CacheReadTokens = &count
			case "cache_creation_input_tokens":
				usage.CacheWriteTokens = &count
			}
		}
	}
	return nil
}

func (usage TokenUsage) total() int64 {
	// Match JavaScript's arithmetic order for the normalized Messages total.
	total := float64(usage.InputTokens) + float64(usage.OutputTokens)
	if usage.CacheReadTokens != nil {
		total += float64(*usage.CacheReadTokens)
	}
	if usage.CacheWriteTokens != nil {
		total += float64(*usage.CacheWriteTokens)
	}
	return int64(total)
}

func (usage *TokenUsage) UnmarshalJSON(raw []byte) error {
	var fields map[string]json.RawMessage
	corrupt := Code("session_corrupt")
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return corrupt
	}
	var decoded TokenUsage
	input, validInput := decodedTokenCount(fields["inputTokens"])
	output, validOutput := decodedTokenCount(fields["outputTokens"])
	if !validInput || !validOutput || json.Unmarshal(fields["totalTokens"], &decoded.TotalTokens) != nil || string(fields["totalTokens"]) == "null" {
		return corrupt
	}
	decoded.InputTokens, decoded.OutputTokens = input, output
	for _, field := range []struct {
		name   string
		target **int64
	}{{"cacheReadTokens", &decoded.CacheReadTokens}, {"cacheWriteTokens", &decoded.CacheWriteTokens}} {
		if value, present := fields[field.name]; present {
			count, ok := decodedTokenCount(value)
			if !ok {
				return corrupt
			}
			*field.target = &count
		}
	}
	if decoded.TotalTokens != decoded.total() {
		return corrupt
	}
	*usage = decoded
	return nil
}
