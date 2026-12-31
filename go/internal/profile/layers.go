package profile

import (
	"bytes"
	"io"

	"go.yaml.in/yaml/v3"
)

// LayerRows is more permissive than the editor. An anonymous insertion is
// readable even though the editor cannot address it by identity later.
func LayerRows(raw []byte) ([]Row, error) {
	d := yaml.NewDecoder(bytes.NewReader(raw))
	var root, rest yaml.Node
	if d.Decode(&root) != nil || d.Decode(&rest) != io.EOF || len(root.Content) != 1 || root.Content[0].Kind != yaml.SequenceNode {
		return nil, ErrInvalid
	}
	list := root.Content[0]
	v, e := decodeNode(list, 0)
	out := rows(v)
	if e != nil || len(out) != len(list.Content) {
		return nil, ErrInvalid
	}
	for _, m := range out {
		if insert, ok := m["insert"]; ok {
			if a, isList := insert.([]any); !isList || len(rows(a)) != len(a) {
				return nil, ErrInvalid
			}
		}
	}
	return out, nil
}

func MarshalRows(items []Row) (string, error) {
	var buf bytes.Buffer
	writer := yaml.NewEncoder(&buf)
	writer.SetIndent(2)
	if writer.Encode(encodeNode(items)) != nil || writer.Close() != nil {
		return "", ErrInvalid
	}
	return buf.String(), nil
}
