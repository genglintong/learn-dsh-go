// Package profile composes ordered DSH patch layers and updates the one
// document owned by the active profile. It never evaluates YAML expressions.
package profile

import (
	"encoding/json"
	"errors"
)

var (
	ErrInvalid     = errors.New("invalid_config")
	ErrUnavailable = errors.New("profile/entry-unavailable")
	ErrConflict    = errors.New("profile/overridden")
	ErrExists      = errors.New("profile/entry-exists")
	ErrInherited   = errors.New("profile/not-inserted")
	ErrInactive    = errors.New("profile/inactive")
	ErrIO          = errors.New("profile/io")
	ErrActivation  = errors.New("profile/activation")
	ErrRollback    = errors.New("profile/rollback")
	ErrBusy        = errors.New("FILE_LOCK_TIMEOUT")
)

type Row = map[string]any

func text(v any) string { out, _ := v.(string); return out }
func object(v any) Row  { out, _ := v.(Row); return out }
func config(v any) Row {
	if m := object(v); m != nil {
		return m
	}
	return Row{}
}
func clone[T any](v T) T {
	// The boundary accepts JSON data and symbolic expressions only.
	var out T
	raw, e := json.Marshal(v)
	if e == nil {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}
func rows(v any) []Row {
	if typed, ok := v.([]Row); ok {
		return typed
	}
	list, _ := v.([]any)
	out := make([]Row, 0, len(list))
	for _, child := range list {
		if m := object(child); m != nil {
			out = append(out, m)
		}
	}
	return out
}
func flattened(items []Row) []Row {
	var out []Row
	for _, m := range items {
		out = append(out, m)
		if m["group"] == true {
			out = append(out, flattened(rows(m["config"]))...)
		}
	}
	return out
}
func identity(m Row) string { return text(m["id"]) }

// Compose works on detached rows. Replacing a config replaces the whole
// field, while fields on the outer entry survive unless explicitly changed.
func Compose(layers ...[]Row) ([]Row, int) {
	warnings := 0
	result := Observe(layers, nil, func(_ int, _ string) { warnings++ })
	return result, warnings
}

// Observe applies the same editor patches in one pass. The observer borrows
// the live tree only until it returns. Helpers keep snapshots, never aliases.
func Observe(layers [][]Row, after func(int, []Row), warn func(int, string)) []Row {
	result := []Row{}
	names := map[string]Row{}
	remember := func() {
		clear(names)
		for _, m := range flattened(result) {
			if id := identity(m); id != "" {
				names[id] = m
			}
		}
	}
	for i, layer := range clone(layers) {
		for _, patch := range layer {
			id := identity(patch)
			target := names[id]
			if value, add := patch["insert"]; add {
				incoming := rows(value)
				if id == "" {
					result = append(result, incoming...)
				} else if target != nil && target["group"] == true {
					previous, _ := target["config"].([]any)
					for _, child := range incoming {
						previous = append(previous, child)
					}
					target["config"] = previous
				} else {
					warn(i, "patch insert: entry not found or not a group")
					continue
				}
				remember()
				continue
			}
			if target == nil {
				if id == "" {
					warn(i, "patch: id is required for non-insert patches")
				} else {
					warn(i, "patch: entry not found")
				}
				continue
			}
			if text(patch["name"]) != "" && patch["name"] != target["name"] {
				warn(i, "patch: name mismatch, skipping")
				continue
			}
			for k, v := range patch {
				if k != "id" && k != "name" {
					target[k] = v
				}
			}
			if target["group"] == true || patch["group"] != nil {
				remember()
			}
		}
		if after != nil {
			after(i, result)
		}
	}
	return result
}

func unique(items []Row) map[string]Row {
	one := map[string]Row{}
	for _, m := range flattened(items) {
		id := identity(m)
		if id == "" {
			continue
		}
		if _, exists := one[id]; exists {
			one[id] = nil
		} else {
			one[id] = m
		}
	}
	return one
}
