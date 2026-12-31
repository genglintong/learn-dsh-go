// Package preset binds agents to revisions of named plugin compositions.
// Modules are registered by the host, never resolved from arbitrary paths.
package preset

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type Fields = map[string]any
type Defaults struct {
	Default         string `json:"default,omitempty"`
	SelectedDefault string `json:"selectedDefault,omitempty"`
}
type Definition struct {
	ID          string   `json:"id"`
	Name        string   `json:"name,omitempty"`
	Description string   `json:"description,omitempty"`
	Order       *float64 `json:"order,omitempty"`
	Plugins     []any    `json:"plugins"`
}
type Metadata struct {
	ID          string   `json:"id"`
	Name        string   `json:"name,omitempty"`
	Description string   `json:"description,omitempty"`
	Order       *float64 `json:"order,omitempty"`
	Broken      string   `json:"broken,omitempty"`
	IsDefault   bool     `json:"isDefault"`
}
type Document struct {
	AgentPreset string `json:"agentPreset"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Content     string `json:"content"`
}
type Event struct {
	Type string `json:"type"`
	Data Fields `json:"data"`
}

const Selected = "agent-preset/selected"

func Project(previous string, event Event) string {
	if event.Type == Selected {
		if id, ok := event.Data["agentPreset"].(string); ok {
			return id
		}
	}
	return previous
}

var (
	ErrNoDefault = errors.New("agent-preset/no-default")
	ErrNotFound  = errors.New("agent-preset/not-found")
	ErrInvalid   = errors.New("agent-preset/invalid")
	ErrLocked    = errors.New("agent-preset/locked")
	ErrConflict  = errors.New("agent-preset/conflict")
)

func text(v any) string   { s, _ := v.(string); return s }
func object(v any) Fields { o, _ := v.(Fields); return o }
func duplicate[T any](v T) (T, error) {
	var out T
	data, e := json.Marshal(v)
	if e != nil || json.Unmarshal(data, &out) != nil {
		return out, ErrInvalid
	}
	return out, nil
}
func EntryListProblem(rows any) string { return problemAt(rows, "") }
func problemAt(input any, at string) string {
	list, ok := input.([]any)
	if !ok || list == nil {
		if at == "" {
			return "the composition must be a top-level list of plugin rows"
		}
		return "group " + at + " must hold a list of plugin rows"
	}
	for i, item := range list {
		label := strings.TrimSpace(fmt.Sprintf("%s row %d", at, i+1))
		row := object(item)
		if row == nil {
			return label + ` is not a plugin row (expected a map with a "name")`
		}
		if text(row["name"]) == "" {
			return label + ` names no plugin (a "name" string is required)`
		}
		if row["group"] == true {
			if p := problemAt(row["config"], label); p != "" {
				return p
			}
		}
	}
	return ""
}
func Display(row Metadata, translate func(string) string) (string, string) {
	key := map[string]string{"minimal": "Minimal", "standard": "Standard", "ptc": "Ptc", "cordis": "Cordis"}[row.ID]
	if row.Name == "" && key != "" && translate != nil {
		return translate("preset" + key + "Name"), translate("preset" + key + "Description")
	}
	if row.Name != "" {
		return row.Name, row.Description
	}
	return row.ID, row.Description
}

type View struct {
	EntryID    *string `json:"entryId"`
	ModuleName string  `json:"moduleName"`
	Enabled    any     `json:"enabled"`
	Condition  string  `json:"condition,omitempty"`
	FiberState int     `json:"fiberState,omitempty"`
}
type Composition struct {
	ID          string `json:"id"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	IsDefault   bool   `json:"isDefault"`
	Broken      string `json:"broken,omitempty"`
	Rows        []View `json:"rows"`
}
type Inspection struct {
	ID      string
	Modules []string
}

type entry struct {
	view     View
	config   Fields
	isolated map[string]bool
}

func inheritedEnabled(parent any, disabled any) any {
	if parent == false || disabled == true {
		return false
	}
	if parent == "conditional" || object(disabled) != nil {
		return "conditional"
	}
	return true
}
func flattenRows(list []any, parent any, isolate map[string]bool, out *[]entry) {
	for _, v := range list {
		item := object(v)
		state := inheritedEnabled(parent, item["disabled"])
		scopes := map[string]bool{}
		for name, ok := range isolate {
			scopes[name] = ok
		}
		for name, flag := range object(item["isolate"]) {
			scopes[name] = flag == true
		}
		if item["group"] == true {
			children, _ := item["config"].([]any)
			flattenRows(children, state, scopes, out)
			continue
		}
		row := View{ModuleName: text(item["name"]), Enabled: state, Condition: text(object(item["disabled"])["__jsExpr"])}
		if id := text(item["id"]); id != "" {
			row.EntryID = &id
		}
		*out = append(*out, entry{row, object(item["config"]), scopes})
	}
}
func Flatten(rows []any) []View {
	views := []View{}
	if EntryListProblem(rows) != "" {
		return views
	}
	var items []entry
	flattenRows(rows, true, nil, &items)
	for _, e := range items {
		views = append(views, e.view)
	}
	return views
}
