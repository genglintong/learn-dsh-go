// Package skills implements the local SDK skill registry, selective loading
// and model-facing messages. Reading instructions never executes their contents.
package skills

import (
	"regexp"
	"strings"
	"unicode/utf8"

	yaml "go.yaml.in/yaml/v3"
)

var skillName = regexp.MustCompile("^[a-z0-9]+(-[a-z0-9]+)*$")

type Definition struct {
	Name, Description, Body string
	Model, User             bool
}

func policyBit(fields map[string]any, key string, fallback bool) (bool, bool) {
	v, ok := fields[key]
	if !ok {
		return fallback, true
	}
	switch b := v.(type) {
	case bool:
		return b, true
	case int:
		return b == 1, b == 0 || b == 1
	case float64:
		return b == 1, b == 0 || b == 1
	case string:
		switch strings.ToLower(b) {
		case "true", "on", "yes", "1":
			return true, true
		case "false", "off", "no", "0":
			return false, true
		}
	}
	return false, false
}

// Split only on a complete delimiter line. A Markdown horizontal rule in
// the body or a triple dash in a quoted description is ordinary content.
func splitHeader(raw string) (string, string, bool) {
	first, remaining, ok := strings.Cut(raw, "\n")
	if !ok || strings.TrimSuffix(first, "\r") != "---" {
		return "", "", false
	}
	cursor := remaining
	for {
		line, next, found := strings.Cut(cursor, "\n")
		if strings.TrimSuffix(line, "\r") == "---" {
			return remaining[:len(remaining)-len(cursor)], next, true
		}
		if !found {
			return "", "", false
		}
		cursor = next
	}
}

func Parse(raw string) (Definition, bool) {
	header, body, ok := splitHeader(raw)
	if !ok || !utf8.ValidString(raw) {
		return Definition{}, false
	}
	var fields map[string]any
	if err := yaml.Unmarshal([]byte(header), &fields); err != nil {
		return Definition{}, false
	}
	name, _ := fields["name"].(string)
	desc, _ := fields["description"].(string)
	if !skillName.MatchString(name) || desc == "" {
		return Definition{}, false
	}
	for _, legacy := range []string{"modelInvocable", "userInvocable", "disableModelInvocation"} {
		if _, found := fields[legacy]; found {
			return Definition{}, false
		}
	}
	disabled, modelOK := policyBit(fields, "disable-model-invocation", false)
	user, userOK := policyBit(fields, "user-invocable", true)
	if !modelOK || !userOK {
		return Definition{}, false
	}
	return Definition{name, desc, strings.TrimSpace(body), !disabled, user}, true
}

// Gestures accepts the text blocks of *direct user input*, not a flattened
// transcript. Whitespace at each side of a token matters.
func Gestures(blocks []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, text := range blocks {
		for _, token := range strings.Fields(text) {
			name, ok := strings.CutPrefix(token, "/")
			if !ok || !skillName.MatchString(name) || seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}
