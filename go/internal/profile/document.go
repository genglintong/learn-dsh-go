package profile

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"strings"

	"go.yaml.in/yaml/v3"
)

type document struct {
	root *yaml.Node
	seq  *yaml.Node
}

const template = "[]\n"

func documentOf(raw []byte) (*document, []Row, error) {
	var root, extra yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	if decoder.Decode(&root) != nil || decoder.Decode(&extra) != io.EOF || len(root.Content) != 1 || root.Content[0].Kind != yaml.SequenceNode {
		return nil, nil, ErrInvalid
	}
	seq := root.Content[0]
	list, err := rowsOf(seq)
	if err != nil {
		return nil, nil, err
	}
	return &document{&root, seq}, list, nil
}
func field(n *yaml.Node, key string) (int, *yaml.Node) {
	if n == nil || n.Kind != yaml.MappingNode {
		return -1, nil
	}
	for i := 0; i < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return i, n.Content[i+1]
		}
	}
	return -1, nil
}
func scalar(n *yaml.Node, key string) string {
	_, v := field(n, key)
	if v == nil {
		return ""
	}
	return v.Value
}

// Read expressions as symbols. In particular, a profile edit must never run
// a script just to find the effective value of an unrelated field.
func decodeNode(n *yaml.Node, depth int) (any, error) {
	if n == nil || depth > 96 || n.Anchor != "" {
		return nil, ErrInvalid
	}
	switch n.Kind {
	case yaml.SequenceNode:
		list := make([]any, 0, len(n.Content))
		for _, node := range n.Content {
			item, e := decodeNode(node, depth+1)
			if e != nil {
				return nil, e
			}
			list = append(list, item)
		}
		return list, nil
	case yaml.MappingNode:
		m := Row{}
		for i := 0; i < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind != yaml.ScalarNode || k.ShortTag() != "!!str" {
				return nil, ErrInvalid
			}
			if _, duplicate := m[k.Value]; duplicate {
				return nil, ErrInvalid
			}
			value, e := decodeNode(n.Content[i+1], depth+1)
			if e != nil {
				return nil, e
			}
			m[k.Value] = value
		}
		return m, nil
	case yaml.ScalarNode:
		switch n.ShortTag() {
		case "!!js":
			return Row{"__jsExpr": n.Value}, nil
		case "!!str", "!!timestamp":
			return n.Value, nil
		case "!!null":
			return nil, nil
		case "!!bool", "!!int", "!!float":
			var v any
			if n.Decode(&v) != nil {
				return nil, ErrInvalid
			}
			b, e := json.Marshal(v)
			if e != nil || json.Unmarshal(b, &v) != nil {
				return nil, ErrInvalid
			}
			return v, nil
		}
	}
	return nil, ErrInvalid
}
func rowsOf(seq *yaml.Node) ([]Row, error) {
	tree, e := decodeNode(seq, 0)
	if e != nil {
		return nil, e
	}
	items := rows(tree)
	if len(items) != len(seq.Content) {
		return nil, ErrInvalid
	}
	for _, m := range items {
		if value, ok := m["insert"]; ok {
			list, ok := value.([]any)
			if !ok || len(rows(list)) != len(list) {
				return nil, ErrInvalid
			}
			for _, entry := range rows(list) {
				if identity(entry) == "" {
					return nil, ErrInvalid
				}
			}
		} else if identity(m) == "" {
			return nil, ErrInvalid
		}
	}
	return items, nil
}
func encodeNode(v any) *yaml.Node {
	var n yaml.Node
	_ = n.Encode(v)
	var visit func(*yaml.Node)
	visit = func(node *yaml.Node) {
		if node.Kind == yaml.MappingNode && len(node.Content) == 2 && node.Content[0].Value == "__jsExpr" && node.Content[1].ShortTag() == "!!str" {
			*node = yaml.Node{Kind: yaml.ScalarNode, Tag: "!!js", Value: node.Content[1].Value, Style: yaml.TaggedStyle}
			return
		}
		for _, c := range node.Content {
			visit(c)
		}
	}
	visit(&n)
	return &n
}
func (d *document) render() ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if len(d.seq.Content) == 0 {
		d.seq.Style = yaml.FlowStyle
	} else {
		d.seq.Style = 0
	}
	if enc.Encode(d.root) != nil || enc.Close() != nil {
		return nil, ErrInvalid
	}
	return buf.Bytes(), nil
}
func (d *document) drop(i int) {
	list := d.seq.Content
	item := list[i]
	comment := item.HeadComment
	if len(item.Content) != 0 && item.Content[0].HeadComment != "" {
		comment = strings.TrimSpace(comment + "\n" + item.Content[0].HeadComment)
	}
	d.seq.Content = append(list[:i], list[i+1:]...)
	if comment == "" {
		return
	}
	if i < len(d.seq.Content) {
		next := d.seq.Content[i]
		next.HeadComment = strings.TrimSpace(comment + "\n" + next.HeadComment)
	} else if len(d.seq.Content) == 0 {
		d.seq.HeadComment = strings.TrimSpace(d.seq.HeadComment + "\n" + comment)
	} else {
		d.seq.FootComment = strings.TrimSpace(d.seq.FootComment + "\n" + comment)
	}
}
func (d *document) replace(id, name string, next, inherited Row) {
	reset := reflect.DeepEqual(next, inherited)
	for i := len(d.seq.Content) - 1; i >= 0; i-- {
		item := d.seq.Content[i]
		if _, v := field(item, "insert"); v != nil || scalar(item, "id") != id {
			continue
		}
		index, existing := field(item, "config")
		if reset {
			if existing != nil {
				item.Content = append(item.Content[:index], item.Content[index+2:]...)
			}
			if len(item.Content) == 2 || len(item.Content) == 4 && scalar(item, "name") != "" {
				d.drop(i)
			}
			continue
		}
		if other := scalar(item, "name"); other != "" && other != name {
			continue
		}
		if existing == nil {
			item.Content = append(item.Content, encodeNode("config"), encodeNode(next))
		} else {
			item.Content[index+1] = encodeNode(next)
		}
		return
	}
	if !reset {
		d.seq.Content = append(d.seq.Content, encodeNode(Row{"id": id, "name": name, "config": next}))
	}
}
func (d *document) insert(row Row) {
	if n := len(d.seq.Content); n > 0 {
		last := d.seq.Content[n-1]
		_, list := field(last, "insert")
		if list != nil && list.Kind == yaml.SequenceNode && scalar(last, "id") == "" {
			list.Content = append(list.Content, encodeNode(row))
			return
		}
	}
	d.seq.Content = append(d.seq.Content, encodeNode(Row{"insert": []Row{row}}))
}
func (d *document) remove(id string) error {
	found := false
	for i := len(d.seq.Content) - 1; i >= 0; i-- {
		item := d.seq.Content[i]
		if _, list := field(item, "insert"); list != nil {
			for j, child := range list.Content {
				if scalar(child, "id") != id {
					continue
				}
				found = true
				list.Content = append(list.Content[:j], list.Content[j+1:]...)
				if len(list.Content) == 0 {
					d.drop(i)
				}
				break
			}
		} else if scalar(item, "id") == id {
			d.drop(i)
		}
	}
	if !found {
		return ErrInherited
	}
	return nil
}
