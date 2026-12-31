package settings

import (
	"maps"
	"slices"
	"strconv"
)

type Op struct {
	Op    string   `json:"op"`
	Path  []string `json:"path"`
	Value any      `json:"value,omitempty"`
}

func Merge(under, over Fields) Fields {
	out := maps.Clone(fields(under))
	for k, v := range over {
		if base, patch := object(out[k]), object(v); base != nil && patch != nil {
			out[k] = Merge(base, patch)
		} else {
			out[k] = v
		}
	}
	return out
}

// The decimal spelling is part of the protocol. In particular "01" must
// not address item 1. Only a direct set may append at length.
func arrayIndex(key string, length int, appendOK bool) (int, bool) {
	i, e := strconv.Atoi(key)
	return i, e == nil && i >= 0 && strconv.Itoa(i) == key && (i < length || appendOK && i == length)
}
func at(node any, path []string) (any, bool) {
	for _, k := range path {
		switch v := node.(type) {
		case Fields:
			x, ok := v[k]
			if !ok {
				return nil, false
			}
			node = x
		case []any:
			i, ok := arrayIndex(k, len(v), false)
			if !ok {
				return nil, false
			}
			node = v[i]
		default:
			return nil, false
		}
	}
	return node, true
}
func editPath(node *Schema, v any, exists bool, op Op) (any, bool, error) {
	if len(op.Path) == 0 {
		return op.Value, op.Op == "set", nil
	}
	head := op.Path[0]
	op.Path = op.Path[1:]
	if !exists && node != nil {
		v = node.Meta["default"]
	}
	if items, ok := v.([]any); ok {
		i, valid := arrayIndex(head, len(items), len(op.Path) == 0 && op.Op == "set")
		if !valid {
			return nil, false, ErrRejected
		}
		out := slices.Clone(items)
		if i == len(items) {
			return append(out, op.Value), true, nil
		}
		if len(op.Path) == 0 && op.Op == "unset" {
			return slices.Delete(out, i, i+1), true, nil
		}
		child, _, e := editPath(node.child(head), items[i], true, op)
		if e != nil {
			return nil, false, e
		}
		out[i] = child
		return out, true, nil
	}
	out := maps.Clone(fields(v))
	x, found := out[head]
	child, keep, e := editPath(node.child(head), x, found, op)
	if e != nil {
		return nil, false, e
	}
	if keep {
		out[head] = child
	} else {
		delete(out, head)
	}
	return out, true, nil
}
func ApplyPathOp(schema *Schema, current, base Fields, op Op) (Fields, error) {
	if op.Op != "set" && op.Op != "unset" || op.Path == nil {
		return nil, ErrRejected
	}
	if len(op.Path) > 0 && !LivePath(schema, op.Path) {
		return nil, ErrRejected
	}
	if op.Op == "unset" {
		var parent any
		if len(op.Path) > 0 {
			parent, _ = at(current, op.Path[:len(op.Path)-1])
		}
		if _, array := parent.([]any); !array {
			if v, ok := at(base, op.Path); ok {
				op.Op = "set"
				op.Value = v
			}
		}
	}
	v, _, e := editPath(schema, current, true, op)
	if e != nil || object(v) == nil {
		return nil, ErrRejected
	}
	return object(v), nil
}

// Allowed payloads can include a partial object above a live child.
// They may not replace its uneditable siblings, even with an unset.
func permitted(n *Schema, value Fields) bool {
	if n == nil {
		return false
	}
	if n.Meta["volatile"] == true {
		return true
	}
	for k, v := range value {
		child := n.Dict[k]
		if child == nil {
			return false
		}
		if child.Meta["volatile"] == true {
			continue
		}
		if object(v) == nil || Form(child) == nil || !permitted(child, object(v)) {
			return false
		}
	}
	return true
}
func Strip(n *Schema, raw Fields) Fields {
	if n.Meta["volatile"] == true {
		return Fields{}
	}
	out := maps.Clone(fields(raw))
	for k, child := range n.Dict {
		if child.Meta["volatile"] == true {
			delete(out, k)
		} else if m := object(out[k]); m != nil && Form(child) != nil {
			out[k] = Strip(child, m)
		}
	}
	return out
}
