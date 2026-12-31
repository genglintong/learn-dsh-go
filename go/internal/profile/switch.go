package profile

import (
	"slices"

	"go.yaml.in/yaml/v3"
)

// PatchRows decodes data using the same non-executing policy as the editor.
func PatchRows(raw []byte) ([]Row, error) { _, rows, e := documentOf(raw); return rows, e }

// Flatten returns rows in parent-before-children order for detached snapshots.
func Flatten(items []Row) []Row { return flattened(items) }

// SwitchPatch edits the last override for this identity. To know whether
// an override is redundant we must recompose without it, not invert it.
func SwitchPatch(raw []byte, base []Row, id, name string, enabled bool) ([]byte, bool, error) {
	doc, patches, e := documentOf(raw)
	if e != nil || id == "" || name == "" {
		return nil, false, ErrInvalid
	}
	at := -1
	for i := len(patches) - 1; i >= 0; i-- {
		p := patches[i]
		if _, add := p["insert"]; add || identity(p) != id || text(p["name"]) != "" && p["name"] != name {
			continue
		}
		at = i
		break
	}
	implied := func() bool {
		rest := patches
		if at >= 0 {
			rest = slices.Delete(slices.Clone(patches), at, at+1)
		}
		rows, _ := Compose(base, rest)
		all := flattened(rows)
		for i := len(all) - 1; i >= 0; i-- {
			row := all[i]
			if identity(row) != id {
				continue
			}
			v := row["disabled"]
			if v == nil {
				v = false
			}
			return v == !enabled
		}
		return false
	}
	if at < 0 {
		if implied() {
			return raw, false, nil
		}
		n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{encodeNode("id"), encodeNode(id), encodeNode("disabled"), encodeNode(!enabled)}}
		doc.seq.Content = append(doc.seq.Content, n)
	} else {
		n := doc.seq.Content[at]
		only := true
		for i := 0; i < len(n.Content); i += 2 {
			key, val := n.Content[i], n.Content[i+1]
			if (key.Value != "id" && key.Value != "disabled") || val.Kind != yaml.ScalarNode {
				only = false
				break
			}
		}
		if only && implied() {
			doc.drop(at)
		} else if patches[at]["disabled"] == !enabled {
			return raw, false, nil
		} else if _, value := field(n, "disabled"); value != nil {
			next := encodeNode(!enabled)
			next.LineComment, next.HeadComment, next.FootComment = value.LineComment, value.HeadComment, value.FootComment
			*value = *next
		} else {
			n.Content = append(n.Content, encodeNode("disabled"), encodeNode(!enabled))
		}
	}
	data, e := doc.render()
	return data, e == nil, e
}
