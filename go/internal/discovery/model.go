// Package discovery separates a provider's offered models from the facts used
// to resume persisted selections. Only explicit refusals block a request.
package discovery

import (
	"errors"
	"maps"
	"slices"
)

const (
	Product            = "deepseek-harness"
	Version            = "0.2.3-alpha.3"
	DefaultMaxTokens   = 256000
	DefaultImageTarget = 2 << 20
	Unsupported        = "MODEL_UNSUPPORTED"
	Upgrade            = "CLIENT_UPGRADE_REQUIRED"
)

var ErrInvalid = errors.New("INVALID_RESPONSE")
var ErrConfig = errors.New("invalid_config")

type Model struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name,omitempty"`
	Description        string   `json:"description,omitempty"`
	ContextWindow      int64    `json:"contextWindow,omitempty"`
	MaxTokens          int64    `json:"maxTokens,omitempty"`
	InputModalities    []string `json:"inputModalities"`
	SystemPromptUpdate string   `json:"systemPromptUpdate,omitempty"`
	ToolUpdate         string   `json:"toolUpdate,omitempty"`
	ImagePixelBudget   any      `json:"imagePixelBudget,omitempty"`
	ImageTargetBytes   int64    `json:"imageTargetBytes,omitempty"`
}
type Badge struct {
	Text any    `json:"text"`
	Tone string `json:"tone"`
}
type Requirement struct {
	Minimum string
	Invalid bool
}
type Entry struct {
	ID, Name    string
	Badge       *Badge
	BadBadge    bool
	Requirement Requirement
	Usable      bool
	Facts       Model
}
type Listing struct {
	Entries []Entry
	Skipped int
}

func (l *Listing) clone() *Listing {
	if l == nil {
		return nil
	}
	out := &Listing{Entries: slices.Clone(l.Entries), Skipped: l.Skipped}
	for i := range out.Entries {
		row := &out.Entries[i]
		row.Facts.InputModalities = slices.Clone(row.Facts.InputModalities)
		if row.Badge != nil {
			b := *row.Badge
			if local, ok := b.Text.(map[string]string); ok {
				b.Text = maps.Clone(local)
			}
			row.Badge = &b
		}
	}
	return out
}

func Builtin() []Model {
	return []Model{
		{ID: "deepseek-flash", Name: "DeepSeek-V4.1-Flash", ContextWindow: 1048576, InputModalities: []string{"text", "image"}, SystemPromptUpdate: "in-history", ToolUpdate: "addition-only", ImageTargetBytes: DefaultImageTarget},
		{ID: "deepseek-v4-pro", Name: "DeepSeek-V4-Pro", Description: "Stronger agentic coding, knowledge, and difficult reasoning; suited to complex or quality-critical tasks at higher cost.", ContextWindow: 1048576, InputModalities: []string{"text"}},
	}
}
