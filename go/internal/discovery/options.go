package discovery

import (
	"encoding/json"
	"math"
	"time"
)

// Options belongs to a connection. Model fields override its defaults,
// and explicitly selected controls override both.
type Options struct {
	MaxTokens, DefaultContextWindow int64
	Thinking, ReasoningEffort       string
	Timeout, MaxAge                 time.Duration
	FileQuotaCleanupBatch           int
}

func ParseOptions(fields map[string]any) (Options, error) {
	o := Options{MaxTokens: DefaultMaxTokens, DefaultContextWindow: 1000000, ReasoningEffort: "high", Timeout: 5 * time.Second, MaxAge: 10 * time.Minute}
	for k, v := range fields {
		switch k {
		case "thinking":
			o.Thinking = flag(v)
			if o.Thinking != "enabled" && o.Thinking != "disabled" {
				return Options{}, ErrConfig
			}
			continue
		case "reasoningEffort":
			o.ReasoningEffort = flag(v)
			switch o.ReasoningEffort {
			case "off", "low", "high", "max":
			default:
				return Options{}, ErrConfig
			}
			continue
		}
		b, err := json.Marshal(v)
		var n float64
		if err != nil || v == nil || json.Unmarshal(b, &n) != nil || n < 0 || n > maxSafeInteger || k != "modelsTimeoutMs" && n != math.Trunc(n) {
			return Options{}, ErrConfig
		}
		switch k {
		case "modelsTimeoutMs":
			if n <= 0 || n > math.MaxInt32 {
				return Options{}, ErrConfig
			}
			o.Timeout = max(time.Nanosecond, time.Duration(n*float64(time.Millisecond)))
		case "modelsMaxAgeMs":
			if n > float64(math.MaxInt64/int64(time.Millisecond)) {
				return Options{}, ErrConfig
			}
			o.MaxAge = time.Duration(n) * time.Millisecond
		case "maxTokens", "defaultContextWindow":
			if n < 1 {
				return Options{}, ErrConfig
			}
			if k == "maxTokens" {
				o.MaxTokens = int64(n)
			} else {
				o.DefaultContextWindow = int64(n)
			}
		case "fileQuotaCleanupBatch":
			if n < 1 || n > 1000 {
				return Options{}, ErrConfig
			}
			o.FileQuotaCleanupBatch = int(n)
		default:
			return Options{}, ErrConfig
		}
	}
	if o.Thinking == "disabled" {
		if _, explicit := fields["reasoningEffort"]; explicit && o.ReasoningEffort != "off" {
			return Options{}, ErrConfig
		}
		o.ReasoningEffort = "off"
	}
	return o, nil
}
func (o Options) DefaultMaxTokens(m Model) int64 {
	if m.MaxTokens > 0 {
		return m.MaxTokens
	}
	return o.MaxTokens
}
func (o Options) Window(m Model) int64 {
	if m.ContextWindow > 0 {
		return m.ContextWindow
	}
	return o.DefaultContextWindow
}
func (o Options) Directory(provider string, c Catalog) []map[string]any {
	out := make([]map[string]any, 0, len(c.Offered))
	for _, m := range c.Offered {
		name := m.Name
		if name == "" {
			name = m.ID
		}
		item := map[string]any{"provider": provider, "id": m.ID, "name": name, "inputModalities": m.InputModalities,
			"context": map[string]int64{"contextWindow": o.Window(m)}, "defaultMaxTokens": o.DefaultMaxTokens(m),
			"defaultReasoningEffort": o.ReasoningEffort}
		if m.Description != "" {
			item["description"] = m.Description
		}
		if badge, ok := c.Badges[m.ID]; ok {
			item["badge"] = badge
		}
		if m.ToolUpdate != "" {
			item["toolUpdate"] = m.ToolUpdate
		}
		if m.SystemPromptUpdate != "" {
			item["systemPromptUpdate"] = m.SystemPromptUpdate
		}
		out = append(out, item)
	}
	return out
}
