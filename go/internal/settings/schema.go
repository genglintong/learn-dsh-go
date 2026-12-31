// Package settings derives editable forms from schemas owned by registered
// plugins. The profile editor is the only owner of configuration writes.
package settings

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
)

type Fields = map[string]any

var ErrRejected = errors.New("settings/rejected")

type Schema struct {
	Type  string             `json:"type"`
	Meta  Fields             `json:"meta"`
	Dict  map[string]*Schema `json:"dict,omitempty"`
	Inner *Schema            `json:"inner,omitempty"`
	SKey  *Schema            `json:"sKey,omitempty"`
	List  []*Schema          `json:"list,omitempty"`
}
type Wire struct {
	UID  int            `json:"uid"`
	Refs map[int]Fields `json:"refs"`
}

func copyJSON[T any](value T) (T, error) {
	var out T
	raw, e := json.Marshal(value)
	if e != nil || json.Unmarshal(raw, &out) != nil {
		return out, ErrRejected
	}
	return out, nil
}

func object(v any) Fields { m, _ := v.(Fields); return m }
func fields(v any) Fields {
	if m := object(v); m != nil {
		return m
	}
	return Fields{}
}
func keys[T any](m map[string]T) []string { return slices.Sorted(maps.Keys(m)) }
func (n *Schema) child(key string) *Schema {
	if n == nil {
		return nil
	}
	if child := n.Dict[key]; child != nil {
		return child
	}
	return n.Inner
}

// Form returns a new schema. A volatile container admits its descendants,
// but its defaults can themselves contain write-only fields.
func Form(n *Schema) *Schema {
	if n == nil {
		return nil
	}
	if n.Meta["volatile"] == true {
		out, err := copyJSON(n)
		if err != nil {
			return nil
		}
		scrubDefaults(out)
		return out
	}
	if n.Type != "object" {
		return nil
	}
	dict := map[string]*Schema{}
	for k, child := range n.Dict {
		if field := Form(child); field != nil {
			dict[k] = field
		}
	}
	if len(dict) == 0 {
		return nil
	}
	return &Schema{Type: "object", Meta: Fields{"default": Fields{}}, Dict: dict}
}
func scrubDefaults(n *Schema) {
	if n == nil {
		return
	}
	if n.Meta == nil {
		n.Meta = Fields{}
	}
	delete(n.Meta, "volatile")
	if n.Meta["role"] == "secret" {
		delete(n.Meta, "default")
		delete(n.Meta, "required")
	} else if v, ok := n.Meta["default"]; ok {
		safe, _ := RedactSecrets(n, v)
		n.Meta["default"] = safe
	}
	for _, child := range n.Dict {
		scrubDefaults(child)
	}
	scrubDefaults(n.Inner)
	scrubDefaults(n.SKey)
	for _, child := range n.List {
		scrubDefaults(child)
	}
}
func (n *Schema) wire() Wire {
	refs := map[int]Fields{}
	var add func(*Schema) int
	add = func(node *Schema) int {
		row := Fields{"type": node.Type, "meta": fields(node.Meta)}
		if node.Type == "object" {
			dict := map[string]int{}
			for _, k := range keys(node.Dict) {
				dict[k] = add(node.Dict[k])
			}
			row["dict"] = dict
		}
		if node.Inner != nil {
			row["inner"] = add(node.Inner)
		}
		if node.SKey != nil {
			row["sKey"] = add(node.SKey)
		}
		if len(node.List) > 0 {
			list := []int{}
			for _, child := range node.List {
				list = append(list, add(child))
			}
			row["list"] = list
		}
		id := len(refs) + 1
		refs[id] = row
		return id
	}
	return Wire{UID: add(n), Refs: refs}
}
func LivePath(schema *Schema, path []string) bool {
	for schema != nil {
		if schema.Meta["volatile"] == true {
			return true
		}
		if len(path) == 0 {
			return false
		}
		schema, path = schema.Dict[path[0]], path[1:]
	}
	return false
}
func expression(v Fields) bool { _, ok := v["__jsExpr"].(string); return ok && len(v) == 1 }
func Project(n *Schema, v any) any {
	input := object(v)
	if n == nil || n.Type != "object" || input == nil || expression(input) {
		return v
	}
	out := Fields{}
	for k, node := range n.Dict {
		if x, ok := input[k]; ok {
			out[k] = Project(node, x)
		}
	}
	return out
}

// resolve is deliberately data-only. Extra plugin checks belong to
// profile.Options.Validate. No expression is evaluated by the form.
func resolve(n *Schema, v any, present bool) (any, bool, error) {
	if n == nil {
		return v, present, nil
	}
	if !present {
		if n.Meta["required"] == true {
			return nil, false, ErrRejected
		}
		v, present = n.Meta["default"]
		if !present {
			return nil, false, nil
		}
	}
	if expression(object(v)) {
		return v, true, nil
	}
	switch n.Type {
	case "object", "dict":
		base := object(v)
		if base == nil {
			return nil, false, ErrRejected
		}
		out := maps.Clone(base)
		if n.Type == "dict" {
			for k, x := range base {
				if _, _, e := resolve(n.SKey, k, true); e != nil {
					return nil, false, e
				}
				y, _, e := resolve(n.Inner, x, true)
				if e != nil {
					return nil, false, e
				}
				out[k] = y
			}
		} else {
			for k, child := range n.Dict {
				x, ok := base[k]
				y, set, err := resolve(child, x, ok)
				if err != nil {
					return nil, false, err
				}
				if set {
					out[k] = y
				}
			}
		}
		return out, true, nil
	case "array":
		items, ok := v.([]any)
		if !ok {
			return nil, false, ErrRejected
		}
		out := make([]any, len(items))
		for i, x := range items {
			y, _, err := resolve(n.Inner, x, true)
			if err != nil {
				return nil, false, err
			}
			out[i] = y
		}
		return out, true, nil
	case "union":
		for _, child := range n.List {
			if y, ok, e := resolve(child, v, true); e == nil {
				return y, ok, nil
			}
		}
		return nil, false, ErrRejected
	case "intersect":
		for _, child := range n.List {
			y, _, e := resolve(child, v, true)
			if e != nil {
				return nil, false, e
			}
			v = y
		}
	case "transform":
		return resolve(n.Inner, v, true)
	case "string":
		if _, ok := v.(string); !ok {
			return nil, false, ErrRejected
		}
	case "number":
		x, ok := v.(float64)
		if !ok {
			return nil, false, ErrRejected
		}
		if lo, ok := n.Meta["min"].(float64); ok && x < lo {
			return nil, false, ErrRejected
		}
		if hi, ok := n.Meta["max"].(float64); ok && x > hi {
			return nil, false, ErrRejected
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return nil, false, ErrRejected
		}
	case "any":
	default:
		return nil, false, ErrRejected
	}
	return v, true, nil
}

type Secret struct {
	Path []string `json:"path"`
	Set  bool     `json:"set"`
}
type redactor struct {
	slots []Secret
	index map[string]int
}

func RedactSecrets(n *Schema, v any) (any, []Secret) {
	r := redactor{[]Secret{}, map[string]int{}}
	data, e := copyJSON(v)
	if e != nil {
		return nil, []Secret{}
	}
	out, _ := r.walk(n, data, true, []string{})
	return out, r.slots
}
func (r *redactor) walk(n *Schema, v any, present bool, path []string) (any, bool) {
	if n == nil {
		return v, present
	}
	if n.Meta["role"] == "secret" {
		key, _ := json.Marshal(path)
		if i, ok := r.index[string(key)]; ok {
			r.slots[i].Set = r.slots[i].Set || present
		} else {
			r.index[string(key)] = len(r.slots)
			r.slots = append(r.slots, Secret{Path: slices.Clone(path), Set: present})
		}
		return nil, false
	}
	switch n.Type {
	case "object":
		src := object(v)
		out := maps.Clone(fields(src))
		for _, k := range keys(n.Dict) {
			x, ok := src[k]
			y, keep := r.walk(n.Dict[k], x, ok, append(path, k))
			if keep {
				out[k] = y
			} else {
				delete(out, k)
			}
		}
		if src != nil || len(out) > 0 {
			return out, true
		}
	case "dict":
		if m := object(v); m != nil {
			out := Fields{}
			for _, k := range keys(m) {
				if y, keep := r.walk(n.Inner, m[k], true, append(path, k)); keep {
					out[k] = y
				}
			}
			return out, true
		}
	case "array":
		if a, ok := v.([]any); ok {
			out := make([]any, len(a))
			for i, x := range a {
				out[i], _ = r.walk(n.Inner, x, true, append(path, strconv.Itoa(i)))
			}
			return out, true
		}
	case "union", "intersect":
		for _, child := range n.List {
			v, present = r.walk(child, v, present, path)
		}
	case "transform":
		return r.walk(n.Inner, v, present, path)
	}
	return v, present
}
