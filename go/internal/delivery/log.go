// Package delivery selects a contiguous native event prefix. It never reads
// credentials, opens a socket, or advances the cursor on a mere send attempt.
package delivery

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

const Accepted = "session-log-deepseek/delivery-accepted"
const Format = 4

type Receipt struct {
	Session string `json:"sessionId"`
	Format  int    `json:"sessionFormatVersion"`
	Through int    `json:"throughSeq"`
}

type Batch struct {
	Version int               `json:"version"`
	Format  int               `json:"sessionFormatVersion"`
	Session map[string]any    `json:"session"`
	After   int               `json:"afterSeq"`
	Through int               `json:"throughSeq"`
	Events  []json.RawMessage `json:"events"`
}

// Encode matches JSON.stringify's wire size, including <, &, and line
// separators. The doubled backslash case protects literal "\u2028" text.
func Encode(v any) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if enc.Encode(v) != nil {
		return nil
	}
	b := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	if !bytes.Contains(b, []byte(`\u`)) {
		return b
	}
	return []byte(unescape.Replace(string(b)))
}

var unescape = strings.NewReplacer(`\\`, `\\`, `\u003c`, "<", `\u003e`, ">", `\u0026`, "&", `\u2028`, "\u2028", `\u2029`, "\u2029")

type Log struct {
	start   int
	pending []json.RawMessage
	broken  bool
}

func (l *Log) Block() {
	l.broken = true
	l.pending = nil
}

// Observe is called only after the native event is committed. Historical
// receipts belong to their original session and format, even in a branch.
func (l *Log) Observe(id string, seq int, kind string, data json.RawMessage, wire any) {
	if l.broken {
		return
	}
	if seq != l.start+len(l.pending) {
		l.Block()
		return
	}
	if kind == Accepted {
		var r Receipt
		r.Through = -1
		if json.Unmarshal(data, &r) != nil || r.Format < 0 {
			l.Block()
			return
		}
		if r.Format == Format {
			if r.Session == "" || r.Through < 0 || r.Through >= seq {
				l.Block()
				return
			}
			if r.Session == id && r.Through >= l.start {
				count := r.Through - l.start + 1
				clear(l.pending[:count])
				l.pending = l.pending[count:]
				l.start = r.Through + 1
			}
		}
	}
	item := Encode(wire)
	if item == nil {
		l.Block()
		return
	}
	l.pending = append(l.pending, item)
}

// Prefix returns the longest prefix that fits the entire field. Nothing is
// removed until a later Observe processes a durable receipt.
func (l *Log) Prefix(header map[string]any, maxBytes int) *Batch {
	if l.broken || len(l.pending) == 0 || header == nil {
		return nil
	}
	b := Batch{Version: 1, Format: Format, Session: header, After: l.start - 1, Events: []json.RawMessage{}}
	empty := Encode(b)
	if empty == nil {
		return nil
	}
	used := len(empty) - 1 // replace the single zero in throughSeq each time
	for i, raw := range l.pending {
		seq := l.start + i
		if i > 0 {
			used++
		}
		used += len(raw)
		if used+len(strconv.Itoa(seq)) > maxBytes {
			break
		}
		b.Through = seq
		b.Events = append(b.Events, raw)
	}
	if len(b.Events) == 0 {
		return nil
	}
	return &b
}
