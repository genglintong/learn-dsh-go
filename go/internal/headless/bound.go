package headless

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

const MaxStringBytes = 8 << 10
const MaxEventBytes = 32 << 10
const maxDepth = 64

type Fields = map[string]any

func cut(s string, maxBytes int, truncated *bool) string {
	if len(s) <= maxBytes {
		return s
	}
	*truncated = true
	for maxBytes > 0 && !utf8.RuneStart(s[maxBytes]) {
		maxBytes--
	}
	return strings.TrimSuffix(s[:maxBytes], "\uFFFD")
}
func bounded(value any, limit, depth int, truncated *bool) any {
	switch v := value.(type) {
	case string:
		return cut(v, limit, truncated)
	case []any:
		if depth >= maxDepth {
			*truncated = true
			return "[truncated: depth]"
		}
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = bounded(item, limit, depth+1, truncated)
		}
		return out
	case Fields:
		if depth >= maxDepth {
			*truncated = true
			return "[truncated: depth]"
		}
		out := make(Fields, len(v))
		for k, item := range v {
			out[cut(k, limit, truncated)] = bounded(item, limit, depth+1, truncated)
		}
		return out
	}
	return value
}
func encode(value any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(value)
	return b.Bytes(), err
}

// BoundLine includes the newline in the transport budget. Final answers use
// a separate unbounded path. The second pass keeps top-level scalar fields.
func BoundLine(event Fields) ([]byte, error) {
	changed := false
	row := bounded(event, MaxStringBytes, 0, &changed).(Fields)
	if changed {
		row["truncated"] = true
	}
	raw, e := encode(row)
	if e != nil || len(raw) <= MaxEventBytes {
		return raw, e
	}
	scalars := Fields{"truncated": true}
	for k, v := range row {
		if k == "truncated" {
			continue
		}
		switch v.(type) {
		case nil, string, bool, float64, int, int64, json.Number:
			scalars[k] = v
		}
	}
	if raw, e = encode(scalars); e != nil || len(raw) <= MaxEventBytes {
		return raw, e
	}
	return encode(Fields{"type": row["type"], "truncated": true})
}
func arguments(raw string) any {
	if raw == "" {
		return Fields{}
	}
	var value any
	if json.Unmarshal([]byte(raw), &value) != nil {
		return raw
	}
	return value
}
