package sessionquery

import "strings"

func join(parts ...string) string {
	var nonempty []string
	for _, p := range parts {
		if value := strings.TrimSpace(p); value != "" {
			nonempty = append(nonempty, value)
		}
	}
	return strings.Join(nonempty, "\n")
}
func content(blocks any) string {
	var terms []string
	for _, raw := range array(blocks) {
		item := object(raw)
		switch item["type"] {
		case "text":
			terms = append(terms, str(item["text"]))
		case "tool-call":
			terms = append(terms, str(item["name"]), str(item["arguments"]))
		}
	}
	return join(terms...)
}

// Extract deliberately selects known semantic fields. No fallback serializes
// unknown data, unsuccessful streams, image bytes, or reasoning.
func Extract(event Object) string {
	d := object(event["data"])
	switch event["type"] {
	case "user/message":
		return content(d["content"])
	case "assistant/message":
		return content(object(d["message"])["content"])
	case "tool/call":
		return join(str(d["name"]), str(d["arguments"]))
	case "tool/result":
		err := object(d["error"])
		return join(content(object(d["message"])["content"]), str(err["name"]), str(err["code"]))
	case "todo/write":
		var parts []string
		for _, todo := range array(d["todos"]) {
			entry := object(todo)
			parts = append(parts, str(entry["status"]), str(entry["content"]))
		}
		return join(parts...)
	case "turn/end":
		reason := object(d["reason"])
		switch reason["kind"] {
		case "aborted", "max-tokens", "interrupted":
			return str(reason["kind"])
		case "error":
			return join("error", str(object(reason["error"])["message"]))
		}
	}
	return ""
}

type Projection struct {
	Nodes                     []int
	Records, Documents        []Object
	Next                      map[int]int
	Removed, Sources, Derived map[int][]int
}

func expand(event Object, seq int) ([]int, error) {
	raw, exists := event["sourceEventSeqs"]
	if !exists {
		return []int{}, nil
	}
	if array(raw) == nil {
		return nil, invalidSurface
	}
	out := []int{}
	for _, value := range array(raw) {
		start, end := integer(value), integer(value)
		if pair := array(value); len(pair) == 2 {
			start, end = integer(pair[0]), integer(pair[1])
		}
		if start < 0 || start > end || end >= seq || len(out)+end-start+1 > seq {
			return nil, invalidSurface
		}
		for v := start; v <= end; v++ {
			if len(out) > 0 && v <= out[len(out)-1] {
				return nil, invalidSurface
			}
			out = append(out, v)
		}
	}
	values := make([]any, len(out))
	for i, n := range out {
		values[i] = n
	}
	event["sourceEventSeqs"] = values
	return out, nil
}

// Fold keeps raw coordinates and surface order distinct. A replacement can
// point to a summary that has already moved to the front of the surface.
func Fold(id string, events []Object) (*Projection, error) {
	f := &Projection{Next: map[int]int{}, Removed: map[int][]int{}, Sources: map[int][]int{}, Derived: map[int][]int{}, Records: []Object{}}
	for i, event := range events {
		if integer(event["seq"]) != i || str(event["type"]) == "" || integer(event["time"]) < 0 || object(event["data"]) == nil {
			return nil, corrupt
		}
		src, err := expand(event, i)
		if err != nil {
			return nil, err
		}
		f.Sources[i] = src
		for _, parent := range src {
			f.Derived[parent] = append(f.Derived[parent], i)
		}
		switch op := event["surfaceOp"].(type) {
		case nil:
			if len(src) > 0 {
				return nil, invalidSurface
			}
		case string:
			if op != "append" {
				return nil, invalidSurface
			}
			f.Nodes = append(f.Nodes, i)
		case Object:
			if op["op"] != "replace" {
				return nil, invalidSurface
			}
			a, b := integer(op["startSeq"]), integer(op["endSeq"])
			if a < 0 || b < 0 {
				return nil, invalidSurface
			}
			lo, hi := -1, -1
			for pos, id := range f.Nodes {
				if id == a {
					lo = pos
				}
				if id == b {
					hi = pos
				}
			}
			if lo < 0 || hi < lo {
				return nil, invalidSurface
			}
			cited := map[int]bool{}
			for _, s := range src {
				cited[s] = true
			}
			for _, id := range f.Nodes[lo : hi+1] {
				if !cited[id] {
					return nil, invalidSurface
				}
				f.Next[id] = i
				f.Removed[i] = append(f.Removed[i], id)
			}
			f.Nodes[lo] = i
			f.Nodes = append(f.Nodes[:lo+1], f.Nodes[hi+1:]...)
		default:
			return nil, invalidSurface
		}
	}
	current := map[int]bool{}
	for _, id := range f.Nodes {
		current[id] = true
	}
	for i, event := range events {
		status := "log-only"
		if current[i] {
			status = "current"
		} else if _, ok := f.Next[i]; ok {
			status = "shadowed"
		}
		r := Object{"sessionId": id, "time": event["time"], "seq": i, "type": event["type"], "surface": status}
		f.Records = append(f.Records, r)
		if text := Extract(event); text != "" {
			doc := copyObject(r)
			doc["text"] = text
			f.Documents = append(f.Documents, doc)
		}
	}
	return f, nil
}
func (f *Projection) Trace(h Object, seq int) Object {
	list := func(x []int) []int {
		if x == nil {
			return []int{}
		}
		return x
	}
	chain := []int{}
	for n, ok := f.Next[seq]; ok; n, ok = f.Next[n] {
		chain = append(chain, n)
	}
	trace := Object{"session": h, "target": f.Records[seq], "replacementChain": chain, "sourceEventSeqs": list(f.Sources[seq]), "derivedEventSeqs": list(f.Derived[seq]), "replacedEventSeqs": list(f.Removed[seq])}
	if len(chain) > 0 {
		trace["replacedBy"] = chain[0]
	}
	return trace
}
