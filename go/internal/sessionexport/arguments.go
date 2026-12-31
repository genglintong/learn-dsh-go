package sessionexport

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"dsh-lesson/internal/wiretext"
)

// A map alone cannot recover insertion order. Keep a separate list of keys:
// assigning the same property twice changes the value but not the slot.
type argument struct {
	literal  string
	form     json.Delim
	keys     []string
	children []*argument
}

func indexOf(key string) uint64 {
	const last = 1<<32 - 1
	n, err := strconv.ParseUint(key, 10, 32)
	if err != nil || strconv.FormatUint(n, 10) != key {
		return last
	}
	return n
}
func readArgument(dec *json.Decoder, depth int) (*argument, error) {
	if depth > 128 {
		return nil, invalid
	}
	raw, err := dec.Token()
	if err != nil {
		return nil, err
	}
	node := new(argument)
	switch token := raw.(type) {
	case json.Delim:
		node.form = token
		if token == '[' {
			for dec.More() {
				child, err := readArgument(dec, depth+1)
				if err != nil {
					return nil, err
				}
				node.children = append(node.children, child)
			}
		} else {
			values := map[string]*argument{}
			for dec.More() {
				k, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, ok := k.(string)
				if !ok {
					return nil, invalid
				}
				value, err := readArgument(dec, depth+1)
				if err != nil {
					return nil, err
				}
				if values[key] == nil {
					node.keys = append(node.keys, key)
				}
				values[key] = value
			}
			slices.SortStableFunc(node.keys, func(a, b string) int {
				i, j := indexOf(a), indexOf(b)
				if i < j {
					return -1
				}
				if i > j {
					return 1
				}
				return 0
			})
			for _, key := range node.keys {
				node.children = append(node.children, values[key])
			}
		}
		_, err = dec.Token()
		return node, err
	case json.Number:
		value, err := token.Float64()
		switch {
		case err != nil:
			node.literal = "null"
		case value == 0:
			node.literal = "0"
		default:
			node.literal = wiretext.JSON(value)
		}
	default:
		node.literal = wiretext.JSON(token)
	}
	return node, nil
}
func (n *argument) write(buf *bytes.Buffer) {
	if n.form == 0 {
		buf.WriteString(n.literal)
		return
	}
	buf.WriteByte(byte(n.form))
	for i, child := range n.children {
		if i > 0 {
			buf.WriteByte(',')
		}
		if n.form == '{' {
			buf.WriteString(wiretext.JSON(n.keys[i]))
			buf.WriteByte(':')
		}
		child.write(buf)
	}
	if n.form == '{' {
		buf.WriteByte('}')
	} else {
		buf.WriteByte(']')
	}
}
func pretty(s string) string {
	if !json.Valid([]byte(s)) {
		return s
	}
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	node, err := readArgument(dec, 0)
	if err != nil {
		return s
	}
	var raw, out bytes.Buffer
	node.write(&raw)
	if json.Indent(&out, raw.Bytes(), "", "  ") != nil {
		return s
	}
	return out.String()
}
