package title

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

const FirstPrompt = "session-title-first-prompt-llm"

type Route struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}
type Policy struct {
	Words, CJK, InputBytes, OutputTokens, TimeoutMS int
	Override                                        Route
}

func Configure(fields map[string]any) *Policy {
	var p Policy
	for name, raw := range fields {
		switch name {
		case "targetWords":
			p.Words = positive(raw)
		case "targetCjkCharacters":
			p.CJK = positive(raw)
		case "maxInputBytes":
			p.InputBytes = positive(raw)
		case "maxOutputTokens":
			p.OutputTokens = positive(raw)
		case "timeoutMs":
			p.TimeoutMS = positive(raw)
		case "provider", "model":
			value, ok := raw.(string)
			if !ok || strings.TrimSpace(value) == "" {
				return nil
			}
			if name == "provider" {
				p.Override.Provider = value
			} else {
				p.Override.Model = value
			}
		default:
			return nil
		}
	}
	if min(p.Words, p.CJK, p.InputBytes, p.OutputTokens, p.TimeoutMS) < 1 || (p.Override.Provider == "") != (p.Override.Model == "") {
		return nil
	}
	return &p
}

// The wording and framing are part of DSH's first-prompt provider contract.
// See docs/sources.md for the upstream revision and license.
func (p Policy) System() string {
	return fmt.Sprintf("Create a concise title for an AI coding-assistant session from the supplied human messages.\n"+
		"Return only the title on one line, **in plain text of natural language**, with no quotes, prefix, explanation, Markdown, XML, or terminal control codes. No code is allowed.\n"+
		"Use the language of the messages.\n"+
		"Aim for about %d words in non-CJK languages or %d CJK characters.\n"+
		"If the messages give little to name, still return a short best-effort title, such as Greeting, instead of explaining.", p.Words, p.CJK)
}

// Frame takes a native (zero-based) message seq. JSON.stringify on the wire
// leaves HTML and the two Unicode line separators intact.
func Frame(first Input, limit int) (string, bool) {
	if len(first.Text) > limit {
		return "", false
	}
	var b bytes.Buffer
	b.WriteString("Generate the session title from this JSON array of human messages:\n")
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	if encoder.Encode([]Input{first}) != nil {
		return "", false
	}
	frame := strings.TrimSuffix(b.String(), "\n")
	if strings.ContainsAny(first.Text, "\u2028\u2029") {
		frame = strings.NewReplacer(`\\`, `\\`, `\u2028`, "\u2028", `\u2029`, "\u2029").Replace(frame)
	}
	if len(frame) > limit {
		return "", false
	}
	return frame, true
}

// Only remove emphasis around the entire first nonempty line.
func Parse(text string, limit int) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		for n := 3; n >= 1; n-- {
			marker := strings.Repeat("*", n)
			if len(line) <= 2*n || !strings.HasPrefix(line, marker) || !strings.HasSuffix(line, marker) {
				continue
			}
			inner := line[n : len(line)-n]
			if strings.TrimSpace(inner) != inner {
				continue
			}
			if !strings.Contains(inner, marker) {
				line = inner
			}
			break
		}
		return fitUTF8(Clean(line), limit)
	}
	return ""
}
