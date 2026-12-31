package main

import (
	"bytes"
	"encoding/json"

	"dsh-lesson/harness"
)

// completedTurnPrefix preserves physical V4 rows, including opaque events,
// surface references, and the original zero-based coordinates. Neither the
// header nor standalone events after the last closed turn are inherited.
func completedTurnPrefix(raw []byte) ([]byte, int, error) {
	_, body, ok := bytes.Cut(raw, []byte{'\n'})
	if !ok || !bytes.HasSuffix(raw, []byte{'\n'}) {
		return nil, 0, harness.Code("session_corrupt")
	}
	rest := body
	end, count := 0, 0
	for i := 0; len(rest) > 0; i++ {
		var line []byte
		line, rest, _ = bytes.Cut(rest, []byte{'\n'})
		var event struct {
			Seq  *int
			Type string
		}
		if json.Unmarshal(line, &event) != nil || event.Seq == nil || *event.Seq != i || event.Type == "" {
			return nil, 0, harness.Code("session_corrupt")
		}
		if event.Type == "turn/end" {
			end, count = len(body)-len(rest), i+1
		}
	}
	return body[:end], count, nil
}

// The creating goroutine owns the parent's append lock. Publish a fresh
// header, the optional prefix, its boundary and the descriptor together.
// restore folds the prefix locally. Only the child's own events go live.
func (s *sdkSession) prepareChildLocked() (sdkEvent, error) {
	c := s.child
	descriptor := map[string]any{"version": 3, "mode": "continuable", "provider": c.provider, "label": c.label}
	if c.provider == "fork" {
		raw, err := c.parent.committedForkSourceLocked()
		if err != nil {
			return sdkEvent{}, err
		}
		prefix, count, err := completedTurnPrefix(raw)
		if err != nil {
			return sdkEvent{}, err
		}
		if count > 0 {
			first, err := newSDKEvent(count+2, "subagent/descriptor", descriptor)
			if err != nil {
				return sdkEvent{}, err
			}
			var batch bytes.Buffer
			batch.Write(prefix)
			encoder := json.NewEncoder(&batch)
			marker, err := newSDKEvent(count, "session/end-seed", map[string]bool{"inherited": true})
			wire := first
			wire.Seq--
			if err != nil || encoder.Encode(marker) != nil || encoder.Encode(wire) != nil {
				return sdkEvent{}, harness.Code("session_corrupt")
			}
			if err := s.timeline.materializeNativeLog(batch.Bytes(), true, ""); err != nil {
				return sdkEvent{}, err
			}
			return first, s.restore(false, "")
		}
	}
	if err := s.restore(false, ""); err != nil {
		return sdkEvent{}, err
	}
	return s.recordEventLocked("subagent/descriptor", descriptor, false, 0, 0)
}

// Each fork copies completed turns, possibly including earlier descriptors.
// The last segment owns this child. Only turn/end and an inherited boundary
// can open a new segment. A plain resume never authorizes a second identity.
func descriptorPosition(rows []sdkEventRow) int {
	index := -1
	for i, row := range rows {
		if row.Event.Type != "subagent/descriptor" {
			continue
		}
		if i > 0 {
			var marker struct{ Inherited bool }
			if i < 2 || rows[i-2].Event.Type != "turn/end" || rows[i-1].Event.Type != "session/end-seed" ||
				json.Unmarshal(rows[i-1].Event.Data, &marker) != nil || !marker.Inherited {
				return -1
			}
		}
		index = i
	}
	return index
}

func (c *sdkChild) verifyDescriptor(rows []sdkEventRow, opts sdkChildOptions) bool {
	i := descriptorPosition(rows)
	if i < 0 {
		return false
	}
	event := rows[i].Event
	var descriptor struct {
		Version               int
		Mode, Provider, Label string
	}
	if json.Unmarshal(event.Data, &descriptor) != nil || descriptor.Version != 3 || descriptor.Mode != "continuable" || descriptor.Label != c.label {
		return false
	}
	switch descriptor.Provider {
	case "spawn":
		if !opts.spawn || i != 0 || !matchesSpawnDescriptor(rows, c.label) {
			return false
		}
	case "fork":
		if !opts.fork {
			return false
		}
	default:
		return false
	}
	c.provider, c.descriptorSeq = descriptor.Provider, event.Seq
	return true
}

// A queued request for the lead can already be in the copied prefix. Never
// consume it or resurrect its roster in a child. Keep history and turn numbers.
func (p *sdkProjection) enterFork() {
	s := p.session
	s.queue = nil
	s.directory.notices = nil
	s.directory.identityStale = s.directory.reported != ""
	s.directory.current = s.directory.origin
	s.children = sdkChildren{}
	s.permissions = sdkPermissions{}
}
