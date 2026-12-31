package discovery

import (
	"encoding/json"
	"slices"
)

type Overrides map[string]map[string]any
type Catalog struct {
	Offered        []Model
	Resolution     []Model
	Refusals       map[string]string
	Badges         map[string]Badge
	OverrideErrors []string
}

func (c Catalog) Find(id string) Model {
	for _, m := range c.Resolution {
		if m.ID == id {
			m.InputModalities = slices.Clone(m.InputModalities)
			return m
		}
	}
	return Model{ID: id, Name: id, InputModalities: []string{"text"}}
}
func (c Catalog) Refusal(id string) string { return c.Refusals[id] }

// setInput removes obsolete image budgets when a layer switches back to text.
func setInput(m *Model, inputs []string) {
	m.InputModalities = slices.Clone(inputs)
	if !slices.Contains(inputs, "image") {
		m.ImagePixelBudget = nil
		m.ImageTargetBytes = 0
	} else if m.ImageTargetBytes == 0 {
		m.ImageTargetBytes = DefaultImageTarget
	}
}
func listed(base, facts Model, limit int64) Model {
	base.ID = facts.ID
	if facts.Name != "" {
		base.Name = facts.Name
	}
	if facts.ContextWindow != 0 {
		base.ContextWindow = facts.ContextWindow
	}
	if facts.MaxTokens != 0 {
		base.MaxTokens = min(facts.MaxTokens, limit)
	}
	apply := func(target *string, update string) {
		if update == "leading-only" {
			*target = ""
		} else if update != "" {
			*target = update
		}
	}
	apply(&base.SystemPromptUpdate, facts.SystemPromptUpdate)
	apply(&base.ToolUpdate, facts.ToolUpdate)
	setInput(&base, facts.InputModalities)
	return base
}
func applyOverride(original Model, fields map[string]any) (Model, bool) {
	m := original
	if value, ok := fields["inputModalities"]; ok {
		items, ok := value.([]any)
		if !ok {
			return original, false
		}
		var inputs []string
		for _, v := range items {
			kind := flag(v)
			if kind != "text" && kind != "image" || slices.Contains(inputs, kind) {
				return original, false
			}
			inputs = append(inputs, kind)
		}
		if len(inputs) > 0 {
			setInput(&m, inputs)
		}
	}
	images := slices.Contains(m.InputModalities, "image")
	for field, value := range fields {
		switch field {
		case "inputModalities":
			continue
		case "name":
			if flag(value) == "" {
				return original, false
			}
			m.Name = flag(value)
		case "description":
			v, ok := value.(string)
			if !ok {
				return original, false
			}
			m.Description = v
		case "contextWindow", "maxTokens", "imageTargetBytes":
			n, ok := capacity(value)
			if !ok {
				return original, false
			}
			switch field {
			case "contextWindow":
				m.ContextWindow = n
			case "maxTokens":
				m.MaxTokens = n
			case "imageTargetBytes":
				if !images || n > 32<<20 {
					return original, false
				}
				m.ImageTargetBytes = n
			}
		case "imagePixelBudget":
			if !images {
				return original, false
			}
			if n, ok := capacity(value); ok {
				m.ImagePixelBudget = n
			} else if value == "low" {
				m.ImagePixelBudget = "low"
			} else {
				return original, false
			}
		case "systemPromptUpdate":
			if value != "in-history" {
				return original, false
			}
			m.SystemPromptUpdate = flag(value)
		case "toolUpdate":
			if value != "in-history" && value != "addition-only" {
				return original, false
			}
			m.ToolUpdate = flag(value)
		default:
			return original, false
		}
	}
	return m, true
}

// Normalize JSON numbers at the configuration boundary, independent of the
// YAML library. Image budgets are validated once before and once after merging.
func ParseOverrides(input any) (Overrides, error) {
	raw, e := json.Marshal(input)
	var values Overrides
	if e != nil || json.Unmarshal(raw, &values) != nil || values == nil {
		return nil, ErrConfig
	}
	for id, entry := range values {
		if id == "" || entry == nil {
			return nil, ErrConfig
		}
		if _, ok := applyOverride(Model{ID: id, InputModalities: []string{"text", "image"}}, entry); !ok {
			return nil, ErrConfig
		}
	}
	return values, nil
}
func Resolve(listing *Listing, supported []Model, overrides Overrides, routeLimit int64, version string) Catalog {
	known := map[string]Model{}
	for _, m := range supported {
		known[m.ID] = m
	}
	result := Catalog{Offered: []Model{}, Resolution: []Model{}, Refusals: map[string]string{}, Badges: map[string]Badge{}}
	use := func(m Model) Model {
		candidate, ok := applyOverride(m, overrides[m.ID])
		if !ok {
			result.OverrideErrors = append(result.OverrideErrors, m.ID)
		}
		return candidate
	}
	if listing == nil {
		for _, m := range supported {
			result.Offered = append(result.Offered, use(m))
		}
		result.Resolution = slices.Clone(result.Offered)
		return result
	}
	seen, offered := map[string]bool{}, map[string]bool{}
	for _, e := range listing.Entries {
		seen[e.ID] = true
		base, knownID := known[e.ID]
		reason := gateOf(e.Requirement, knownID, version)
		if reason == "" && !e.Usable {
			reason = Unsupported
		}
		if reason != "" {
			result.Refusals[e.ID] = reason
			continue
		}
		result.Offered = append(result.Offered, use(listed(base, e.Facts, routeLimit)))
		offered[e.ID] = true
		if e.Badge != nil {
			result.Badges[e.ID] = *e.Badge
		}
	}
	for id := range overrides {
		if _, ok := known[id]; !ok && !seen[id] {
			result.OverrideErrors = append(result.OverrideErrors, id)
		}
	}
	result.Resolution = slices.Clone(result.Offered)
	for _, m := range supported {
		if !offered[m.ID] {
			result.Resolution = append(result.Resolution, use(m))
		}
	}
	slices.Sort(result.OverrideErrors)
	return result
}
