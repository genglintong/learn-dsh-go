package main

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"dsh-lesson/internal/projection"
)

type cellObject = map[string]any

func cellMap(v any) cellObject { m, _ := v.(cellObject); return m }
func cellArray(v any) []any    { xs, _ := v.([]any); return xs }
func cellInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	}
	return 0
}
func cellNatural(v any) bool {
	if n, ok := v.(float64); ok {
		return sdkTokenCount(n)
	}
	_, ok := v.(int)
	return ok && cellInt(v) >= 0
}
func cellNonempty(v any) bool { s, ok := v.(string); return ok && s != "" }
func cellFields(v any, keys ...string) bool {
	obj := cellMap(v)
	if obj == nil {
		return false
	}
	for _, key := range keys {
		if _, ok := obj[key]; !ok {
			return false
		}
	}
	return true
}
func cellList(v any) bool        { _, ok := v.([]any); return ok }
func cellBool(v any) bool        { _, ok := v.(bool); return ok }
func cellStringOrNil(v any) bool { return v == nil || cellNonempty(v) }
func cellRoute(v any) bool {
	return v == nil || cellNonempty(cellMap(v)["model"]) && cellNonempty(cellMap(v)["provider"])
}
func cellValue(v any) any { return v }
func cellInitial(makeValue func() any) func(projection.Header) any {
	return func(projection.Header) any { return makeValue() }
}
func cellNil(projection.Header) any { return nil }

func sdkProjectionUnits() projection.Registry {
	return projection.Registry{
		{Key: "workingDirectory", Version: 3,
			Init: func(h projection.Header) any {
				if h.CWD == "" {
					return nil
				}
				return h.CWD
			},
			Valid: func(v any) bool {
				if v == nil {
					return true
				}
				s, ok := v.(string)
				return ok && filepath.IsAbs(s)
			},
			Apply: assignField("workspace-root/change", "cwd"), View: cellValue},
		{Key: "title", Version: 1, Init: cellNil, Valid: cellStringOrNil, Apply: assignField("session/title", "title"), View: cellValue},
		{Key: "sandboxMode", Version: 1, Init: cellNil, Valid: validSandboxMode, Apply: assignField("sandbox/mode", "mode")},
		{Key: "turnBoundary", Version: 2,
			Init: cellInitial(func() any {
				return cellObject{"openTurnStartSeq": nil, "lastStepStartSeq": nil, "lastStepBoundary": nil, "lastTurn": 0}
			}),
			Valid: validBoundary, Apply: foldBoundary},
		{Key: "titleInput", Version: 3,
			Init:  cellInitial(func() any { return cellObject{"first": nil, "count": 0, "lastSeq": nil} }),
			Valid: validTitleInput, Apply: foldTitleInput},
		{Key: "modelSelection", Version: 3,
			Init: cellInitial(func() any { return cellObject{"lastUsed": nil, "pending": nil} }),
			Valid: func(v any) bool {
				return cellFields(v, "lastUsed", "pending") && cellRoute(cellMap(v)["lastUsed"]) && cellRoute(cellMap(v)["pending"])
			},
			Apply: foldSelection, View: func(v any) any {
				current := cellMap(v)
				next := current["pending"]
				if next == nil {
					next = current["lastUsed"]
				}
				return cellObject{"lastUsed": current["lastUsed"], "next": next}
			}},
		{Key: "compactionAnsweredRoute", Version: 1, Init: cellNil, Valid: cellRoute, Apply: func(v any, e projection.Event) (any, error) {
			if e.Type != "assistant/message" {
				return v, nil
			}
			src := cellMap(cellMap(e.Data["message"])["source"])
			if !cellRoute(src) {
				return nil, projection.ErrState
			}
			return cellObject{"provider": src["provider"], "model": src["model"]}, nil
		}},
		{Key: "llmRetry", Version: 1, Init: cellInitial(func() any { return cellObject{} }),
			Valid: validRetryState, Apply: foldRetry},
		{Key: "systemSections", Version: 4,
			Init:  cellInitial(func() any { return cellObject{"sections": []any{}, "complete": false, "needsRebuild": false} }),
			Valid: validSections,
			Apply: foldSections},
		{Key: "inbox", Version: 3, Init: cellInitial(emptyInboxCheckpoint), Valid: validInboxCheckpoint, Apply: foldCheckpointInbox,
			View: func(v any) any { return cellMap(v)["queues"] }},
		usageUnit(), pressureUnit(), breakdownUnit(), measurementUnit(),
	}
}
func assignField(kind, key string) func(any, projection.Event) (any, error) {
	return func(v any, e projection.Event) (any, error) {
		if e.Type == kind {
			return e.Data[key], nil
		}
		return v, nil
	}
}
func validBoundary(v any) bool {
	if !cellFields(v, "openTurnStartSeq", "lastStepStartSeq", "lastStepBoundary", "lastTurn") {
		return false
	}
	s := cellMap(v)
	for _, k := range []string{"openTurnStartSeq", "lastStepStartSeq"} {
		if s[k] != nil && !cellNatural(s[k]) {
			return false
		}
	}
	if b := s["lastStepBoundary"]; b != nil {
		item := cellMap(b)
		if !cellNatural(item["seq"]) || item["kind"] != "start" && item["kind"] != "end" {
			return false
		}
	}
	return cellNatural(s["lastTurn"])
}
func foldBoundary(v any, e projection.Event) (any, error) {
	state := cellMap(v)
	switch e.Type {
	case "turn/start":
		state["openTurnStartSeq"] = e.Seq
		state["lastTurn"] = e.Data["turn"]
	case "turn/end":
		state["openTurnStartSeq"] = nil
	case "step/start":
		state["lastStepStartSeq"] = e.Seq
		state["lastStepBoundary"] = cellObject{"kind": "start", "seq": e.Seq}
	case "step/end":
		state["lastStepBoundary"] = cellObject{"kind": "end", "seq": e.Seq}
	}
	return state, nil
}
func validTitleInput(v any) bool {
	s := cellMap(v)
	if !cellFields(v, "first", "count", "lastSeq") || !cellNatural(s["count"]) || s["lastSeq"] != nil && !cellNatural(s["lastSeq"]) {
		return false
	}
	first := cellMap(s["first"])
	return s["first"] == nil || cellNatural(first["seq"]) && cellNonempty(first["text"])
}
func foldTitleInput(v any, e projection.Event) (any, error) {
	if e.Type != "user/message" || cellMap(e.Data["source"])["kind"] != "user" {
		return v, nil
	}
	var parts []string
	for _, block := range cellArray(e.Data["content"]) {
		obj := cellMap(block)
		if text, ok := obj["text"].(string); ok && obj["type"] == "text" {
			parts = append(parts, text)
		}
	}
	text := strings.Join(parts, "\n")
	if strings.TrimSpace(text) == "" {
		return v, nil
	}
	s := cellMap(v)
	if s["first"] == nil {
		s["first"] = cellObject{"seq": e.Seq, "text": text}
	}
	s["count"] = cellInt(s["count"]) + 1
	s["lastSeq"] = e.Seq
	return s, nil
}
func foldSelection(v any, e projection.Event) (any, error) {
	state := cellMap(v)
	switch e.Type {
	case "model/selection":
		state["pending"] = e.Data
	case "request/header":
		header := cellMap(e.Data["header"])
		config := cellMap(header["config"])
		route := cellObject{"provider": config["provider"], "model": config["model"]}
		if effort, ok := config["reasoningEffort"].(string); ok && cellMap(header["adapterDefaults"])["reasoningEffort"] != true {
			route["reasoningEffort"] = effort
		}
		if !cellRoute(route) {
			return nil, projection.ErrState
		}
		state["lastUsed"] = route
		if reflect.DeepEqual(state["pending"], route) {
			state["pending"] = nil
		}
	}
	return state, nil
}
func validSandboxMode(v any) bool {
	if v == nil {
		return true
	}
	mode, ok := v.(string)
	return ok && (mode == "read-only" || mode == "workspace-write" || mode == "danger-full-access")
}
func validRetryState(v any) bool {
	entries := cellMap(v)
	if entries == nil {
		return false
	}
	for _, entry := range entries {
		fields := cellMap(entry)
		if _, ok := fields["retryId"].(string); !ok || !cellNatural(fields["retry"]) {
			return false
		}
	}
	return true
}
func validSections(v any) bool {
	state := cellMap(v)
	if !cellList(state["sections"]) || !cellBool(state["complete"]) || !cellBool(state["needsRebuild"]) {
		return false
	}
	for _, raw := range cellArray(state["sections"]) {
		section := cellMap(raw)
		_, name := section["name"].(string)
		_, text := section["text"].(string)
		switch section["order"].(type) {
		case float64, int, int64:
		default:
			return false
		}
		if !name || !text {
			return false
		}
	}
	return true
}

func foldRetry(v any, e projection.Event) (any, error) {
	switch e.Type {
	case "step/start", "turn/end":
		return cellObject{}, nil
	case "llm/retry":
		key, _ := json.Marshal([]any{e.Data["provider"], e.Data["policyKey"]})
		cellMap(v)[string(key)] = cellObject{"retry": e.Data["retry"], "retryId": e.Data["retryId"]}
	}
	return v, nil
}
func foldSections(v any, e projection.Event) (any, error) {
	state := cellMap(v)
	if e.Type == "compaction/summary" {
		state["needsRebuild"] = true
	}
	if e.Type != "system/message" {
		return state, nil
	}
	m := cellMap(e.Data["message"])
	src := cellMap(m["source"])
	if src["sections"] == nil {
		return cellObject{"sections": []any{}, "complete": false, "needsRebuild": true}, nil
	}
	entries := cellArray(src["sections"])
	if src["reset"] != true && len(entries) == 0 {
		return state, nil
	}
	sections := cellArray(state["sections"])
	if src["reset"] == true {
		sections = []any{}
		state["needsRebuild"] = false
	}
	for _, raw := range entries {
		item := cellMap(raw)
		name, ok := item["name"].(string)
		if !ok {
			return nil, projection.ErrState
		}
		index := slices.IndexFunc(sections, func(x any) bool { return cellMap(x)["name"] == name })
		if item["state"] == "retired" {
			if index >= 0 {
				sections = slices.Delete(sections, index, index+1)
			}
			continue
		}
		content := cellArray(m["content"])
		i := cellInt(item["contentIndex"])
		if i < 0 || i >= len(content) {
			return nil, projection.ErrState
		}
		section := cellObject{"name": item["name"], "order": item["order"], "text": cellMap(content[i])["text"]}
		if index < 0 {
			sections = append(sections, section)
		} else {
			sections[index] = section
		}
	}
	state["sections"] = sections
	state["complete"] = src["complete"] == true
	return state, nil
}
