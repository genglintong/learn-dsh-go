package acp

import (
	"fmt"

	"dsh-lesson/internal/profile"
	"dsh-lesson/internal/wiretext"
)

var efforts = []struct{ value, name, description string }{
	{"off", "Off", "Use for simple tasks that do not need reasoning."},
	{"low", "Low", "Prefer for routine or latency-sensitive tasks."},
	{"high", "High", "The default balance for most tasks."},
	{"max", "Max", "Reserve for the hardest quality-first tasks."},
}

func option(provider, model string) string { return wiretext.JSON([]string{provider, model}) }

// The opaque model option names a provider/model pair. The default route
// may still be routable after it has disappeared from the public directory.
func Options(current profile.Selection, models []Fields, offOnly bool) []Fields {
	value := option(current.Provider, current.Model)
	found := false
	entries := []Fields{}
	for _, item := range models {
		id, ok := item["id"].(string)
		if !ok || id == "" {
			continue
		}
		found = found || id == current.Model
		row := Fields{"value": option(current.Provider, id), "name": item["name"]}
		if description, ok := item["description"].(string); ok {
			row["description"] = description
		}
		entries = append(entries, row)
	}
	if !found {
		entries = append([]Fields{{"name": current.Model, "value": value}}, entries...)
	}
	name := "DeepSeek API"
	if current.Provider != "deepseek-official" {
		name = "DeepSeek Account"
	}
	groups := []Fields{{"group": current.Provider, "name": name, "options": entries}}
	levels := []Fields{}
	for _, effort := range efforts {
		if offOnly && effort.value != "off" {
			continue
		}
		levels = append(levels, Fields{"value": effort.value, "name": effort.name, "description": effort.description})
	}
	selected := current.ReasoningEffort
	if selected == "" {
		selected = "high"
	}
	if offOnly {
		selected = "off"
	}
	return []Fields{
		{"id": "model", "name": "Model", "category": "model", "type": "select", "currentValue": value, "options": groups},
		{"id": "reasoning_effort", "name": "Reasoning effort", "category": "thought_level", "type": "select", "currentValue": selected, "options": levels},
	}
}

func Select(current profile.Selection, models []Fields, offOnly bool, key, value string) (profile.Selection, error) {
	switch key {
	case "model":
		for _, item := range append(models[:len(models):len(models)], Fields{"id": current.Model}) {
			if id, ok := item["id"].(string); ok && id != "" && option(current.Provider, id) == value {
				return profile.Selection{Provider: current.Provider, Model: id}, nil
			}
		}
		return current, Invalid("unknown model option: " + value)
	case "reasoning_effort":
		for _, item := range efforts {
			if value == item.value && (!offOnly || value == "off") {
				current.ReasoningEffort = value
				return current, nil
			}
		}
		return current, Invalid(fmt.Sprintf("unknown reasoning effort for %s/%s: %s", current.Provider, current.Model, value))
	default:
		return current, Invalid("unknown session config option: " + key)
	}
}
