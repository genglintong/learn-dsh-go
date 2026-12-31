package learn

import "fmt"

// The programmatic caller retains the input. The model sees a separate tree.
func ResourceView(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			if raw, ok := item.(string); ok && key == "blob" {
				out[key] = fmt.Sprintf("[binary resource: %d base64 characters; available to programmatic callers]", len(raw))
				continue
			}
			out[key] = ResourceView(item)
		}
		return out
	case []any:
		rows := make([]any, len(v))
		for i, item := range v {
			rows[i] = ResourceView(item)
		}
		return rows
	default:
		return value
	}
}
