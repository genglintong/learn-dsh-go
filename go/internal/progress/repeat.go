package progress

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"dsh-lesson/internal/wiretext"
)

const RepeatKind = "repeat-tool-reminder"
const gentle = "You are repeating the exact same tool call with identical arguments. Carefully analyze the previous result before calling again: if the task is not complete, try a different approach or different arguments instead of repeating the call."

type PatternList []*regexp.Regexp

func Patterns(raw []string) PatternList {
	result := make(PatternList, 0, len(raw))
	for _, p := range raw {
		result = append(result, regexp.MustCompile("^"+strings.ReplaceAll(regexp.QuoteMeta(p), `\*`, ".*")+"$"))
	}
	return result
}
func (list PatternList) matches(name string) bool {
	return slices.ContainsFunc(list, func(p *regexp.Regexp) bool { return p.MatchString(name) })
}

type RepeatConfig struct {
	Thresholds                []int
	Include, Exclude, Restart PatternList
	Preview                   int
}
type Chain struct {
	Tool, Arguments string
	Count           int
}
type Notice struct{ Summary, Text string }

// JSON.stringify enumerates integer-index fields first. Other object keys
// were first sorted by JavaScript UTF-16 order. Array order stays meaningful.
func indexKey(key string) uint64 {
	const last = 1<<32 - 1
	if key == "" || len(key) > 1 && key[0] == '0' {
		return last
	}
	n, err := strconv.ParseUint(key, 10, 32)
	if err != nil {
		return last
	}
	return n
}
func compareKeys(a, b string) int {
	i, j := indexKey(a), indexKey(b)
	if i < j {
		return -1
	}
	if i > j {
		return 1
	}
	return slices.Compare(utf16.Encode([]rune(a)), utf16.Encode([]rune(b)))
}
func writeCanonical(b *strings.Builder, value any) {
	switch v := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		slices.SortFunc(keys, compareKeys)
		b.WriteByte('{')
		for i, k := range keys {
			if i != 0 {
				b.WriteByte(',')
			}
			b.WriteString(wiretext.JSON(k))
			b.WriteByte(':')
			writeCanonical(b, v[k])
		}
		b.WriteByte('}')
	case []any:
		b.WriteByte('[')
		for i, e := range v {
			if i != 0 {
				b.WriteByte(',')
			}
			writeCanonical(b, e)
		}
		b.WriteByte(']')
	case float64:
		if v == 0 {
			b.WriteByte('0')
		} else {
			b.WriteString(wiretext.JSON(v))
		}
	default:
		b.WriteString(wiretext.JSON(v))
	}
}

func Canonical(raw string) string {
	if raw == "" {
		return "{}"
	}
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return wiretext.JSON(raw)
	}
	var out strings.Builder
	writeCanonical(&out, v)
	return out.String()
}

func Preview(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	encoded := utf16.Encode([]rune(text))
	if len(encoded) <= limit {
		return text
	}
	// utf16.Decode represents a cut surrogate with U+FFFD in a Go string.
	return fmt.Sprintf("%s… (+%d more chars)", string(utf16.Decode(encoded[:limit])), len(encoded)-limit)
}

// Observe only direct, dispatched calls. Exclusion leaves the old chain intact.
// A successful restart is stronger than exclusion, and never counts as a hit.
func (chain *Chain) Observe(c *RepeatConfig, name, raw string, failed bool) *Notice {
	if c == nil {
		return nil
	}
	if !failed && c.Restart.matches(name) {
		*chain = Chain{}
		return nil
	}
	if len(c.Include) > 0 && !c.Include.matches(name) || c.Exclude.matches(name) {
		return nil
	}
	canonical := Canonical(raw)
	if chain.Tool != name || chain.Arguments != canonical {
		*chain = Chain{Tool: name, Arguments: canonical}
	}
	chain.Count++
	if !slices.Contains(c.Thresholds, chain.Count) {
		return nil
	}
	text := gentle
	if chain.Count != c.Thresholds[0] {
		text = fmt.Sprintf("Repeated tool call detected:\n- tool: %s\n- consecutive_calls: %d\n- arguments: %s\nThe repeated calls are not making progress. Do not call this tool with these exact arguments again. Inspect the latest result and choose a different action, different arguments, or finish the task if enough evidence has been gathered.", name, chain.Count, Preview(canonical, c.Preview))
	}
	return &Notice{fmt.Sprintf("%s × %d", name, chain.Count), text}
}
