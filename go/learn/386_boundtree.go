package learn

import "unicode/utf8"

func PreviewTree(value any, limit, depth int) any {
	cut := func(s string) string {
		n := max(0, limit)
		if len(s) <= n {
			return s
		}
		for n > 0 && !utf8.RuneStart(s[n]) {
			n--
		}
		return s[:n]
	}
	switch v := value.(type) {
	case string:
		return cut(v)
	case []any:
		if depth <= 0 {
			return "…"
		}
		list := make([]any, len(v))
		for i, item := range v {
			list[i] = PreviewTree(item, limit, depth-1)
		}
		return list
	case map[string]any:
		if depth <= 0 {
			return "…"
		}
		out := map[string]any{}
		for k, item := range v {
			out[cut(k)] = PreviewTree(item, limit, depth-1)
		}
		return out
	}
	return value
}
