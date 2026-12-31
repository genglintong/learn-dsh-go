package main

import (
	"bytes"
	"encoding/json"
	"io"
	"math"

	"dsh-lesson/harness"
)

// Only the lesson-controller profile exposes this Session Controller subset.
// The official sdk-minimal protocol has no session/fork method.
func (r *sdkRuntime) forkSession(input json.RawMessage) (string, error) {
	if r.provider == "" {
		return "", harness.Code(sdkNotInitialized)
	}
	bad := harness.Code("gateway/bad-request")
	values, ok := object(input)
	id, present := nonemptyString(values["sessionId"])
	if !ok || !present {
		return "", bad
	}
	var requested *int
	var sideParent string
	for key, value := range values {
		switch key {
		case "sessionId":
		case "origin":
			if origin, ok := stringValue(value); !ok || origin != "side" {
				return "", bad
			}
			sideParent = id
		case "allowMigration":
			// The source must already be open in the same server as V4.
			var allow *bool
			if json.Unmarshal(value, &allow) != nil || allow == nil {
				return "", bad
			}
		case "atSeq":
			var v *float64
			if json.Unmarshal(value, &v) != nil || v == nil || *v < 0 || *v > 1<<53-1 || math.Trunc(*v) != *v || float64(int(*v)) != *v {
				return "", bad
			}
			n := int(*v)
			requested = &n
		default:
			return "", bad
		}
	}
	session := r.sessions[id]
	if session == nil {
		return "", harness.Code("session/not-found")
	}
	raw, err := session.committedForkSource()
	if err != nil {
		return "", err
	}
	cut, err := controllerCut(raw, requested)
	if err != nil {
		return "", err
	}
	child := "session-" + sdkRequestUUID()
	if _, err = r.sessionStorage.publishFork(raw, id, child, &cut, sideParent); err != nil {
		return "", err
	}
	return child, nil
}

// The owner samples a committed length under its append mutex. No second
// writer or lock-free path lookup. ReadAt leaves the writer offset alone.
func (s *sdkSession) committedForkSource() ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.committedForkSourceLocked()
}

func (s *sdkSession) committedForkSourceLocked() ([]byte, error) {
	t := s.timeline
	if s.failure != nil || !t.native || t.log == nil || t.nativeCommitted == 0 || t.nativePending.Len() != 0 {
		return nil, harness.Code("session/fork-unavailable")
	}
	data, err := io.ReadAll(io.NewSectionReader(t.log, 0, t.nativeCommitted))
	ok := int64(len(data)) == t.nativeCommitted
	compressed := t.nativeZstd
	if err != nil || !ok {
		return nil, harness.Code("session_io")
	}
	if !compressed {
		return data, nil
	}
	plain, _, end, err := decodeNativeZstd(data)
	if err != nil || end != len(data) {
		return nil, harness.Code("session_corrupt")
	}
	return plain, nil
}

// Unlike the lower-level SessionStore, the controller defaults to the last
// closed turn plus standalone events, stopping before new input.
func controllerCut(raw []byte, requested *int) (int, error) {
	_, body, ok := bytes.Cut(raw, []byte{'\n'})
	bad := harness.Code("session_corrupt")
	if !ok || !bytes.HasSuffix(raw, []byte{'\n'}) {
		return 0, bad
	}
	last := -1
	frozen := false
	for i := 0; len(body) > 0; i++ {
		var line []byte
		line, body, _ = bytes.Cut(body, []byte{'\n'})
		var event struct {
			Seq       *int
			Type      string
			SurfaceOp any
		}
		if json.Unmarshal(line, &event) != nil || event.Seq == nil || *event.Seq != i {
			return 0, bad
		}
		if requested != nil {
			if *requested == i {
				return i, nil
			}
			continue
		}
		switch {
		case event.Type == "turn/end":
			last, frozen = i, false
		case event.Type == "turn/start", event.Type == "agent/inbox/spliced", event.Type == "user/message" && event.SurfaceOp == "append":
			frozen = true
		case last >= 0 && !frozen:
			last = i
		}
	}
	if last < 0 {
		return 0, harness.Code("session/fork-unavailable")
	}
	return last, nil
}
