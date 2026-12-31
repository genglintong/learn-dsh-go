// Package title projects human input and recorded titles independently
// of the model transcript. Sequence numbers use the caller's coordinate system.
package title

import (
	"math"
	"regexp"
	"strings"
	"unicode/utf8"
)

type Config struct {
	LLM                   *Policy
	Disabled              bool
	Words, Bytes, Maximum int
}

func Default() Config { return Config{Words: 5, Bytes: 40, Maximum: 80} }

func positive(raw any) int {
	switch n := raw.(type) {
	case int:
		if n > 0 && n <= math.MaxInt32 {
			return n
		}
	case float64:
		if n == math.Trunc(n) && n > 0 && n <= math.MaxInt32 {
			return int(n)
		}
	}
	return 0
}

func (c *Config) Patch(fields map[string]any) bool {
	for name, raw := range fields {
		value := positive(raw)
		if value == 0 {
			return false
		}
		switch name {
		case "fallbackMaxWords":
			c.Words = value
		case "fallbackMaxBytes":
			c.Bytes = value
		case "maxTitleBytes":
			c.Maximum = value
		default:
			return false
		}
	}
	return c.Bytes <= c.Maximum
}

var (
	csi      = regexp.MustCompile("(?:\x1b\\[|\u009b)[0-?]*[ -/]*[@-~]")
	escape   = regexp.MustCompile("\x1b[@-_]")
	controls = regexp.MustCompile("[\x00-\x08\x0b\x0c\x0e-\x1f\x7f-\u009f\u200b\u200e\u200f\u202a-\u202e\u2060-\u2064\u2066-\u206f\ufeff]")
)

// OSC may contain ordinary looking words. Remove the entire sequence,
// including an unfinished final sequence. Go's regexp omits lookahead.
func stripOSC(text string) string {
	var b strings.Builder
	inside := false
	for len(text) > 0 {
		switch {
		case !inside && (strings.HasPrefix(text, "\x1b]") || strings.HasPrefix(text, "\u009d")):
			inside = true
			text = text[2:]
		case inside && text[0] == '\x07':
			inside = false
			text = text[1:]
		case inside && strings.HasPrefix(text, "\x1b\\"):
			inside = false
			text = text[2:]
		default:
			_, n := utf8.DecodeRuneInString(text)
			if !inside {
				b.WriteString(text[:n])
			}
			text = text[n:]
		}
	}
	return b.String()
}
func Clean(text string) string {
	text = stripOSC(text)
	text = csi.ReplaceAllString(text, "")
	text = escape.ReplaceAllString(text, "")
	text = controls.ReplaceAllString(text, "")
	return strings.Join(strings.Fields(text), " ")
}
func fitUTF8(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	if limit <= 0 {
		return ""
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return strings.TrimRight(text[:limit], " ")
}
func Fallback(text string, words, limit int) string {
	fields := strings.Fields(Clean(text))
	return fitUTF8(strings.Join(fields[:min(len(fields), words)], " "), limit)
}

type Input struct {
	Seq  int    `json:"seq"`
	Text string `json:"text"`
}

type State struct {
	first     *Input
	consumed  bool
	Current   string
	pending   bool
	firstLive bool
}

func (s *State) Observe(seq int, source, text string, live bool) {
	if source != "user" || s.consumed || s.Current != "" || Clean(text) == "" {
		return
	}
	if s.first == nil {
		s.first = &Input{seq, text}
		s.firstLive = live
	}
	if live {
		s.pending = true
	}
}
func (s *State) Accept(kind string) {
	s.Current = kind
	s.first = nil
	s.pending = false
	s.consumed = true
}

type Candidate struct {
	Input
	Caption string
	Live    bool
}

func (s *State) Next(c Config) (Candidate, bool) {
	if c.Disabled || !s.pending || s.Current != "" || s.first == nil {
		return Candidate{}, false
	}
	// A valid first prompt may exceed the fallback budget in its first rune.
	// Consume it once even when no local rendering is possible.
	first := *s.first
	s.first = nil
	s.pending = false
	s.consumed = true
	return Candidate{first, Fallback(first.Text, c.Words, c.Bytes), s.firstLive}, true
}
