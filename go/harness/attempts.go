package harness

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var attemptID = regexp.MustCompile(`^[0-9a-f]{32}$`)

type AttemptEvent struct {
	Seq   int    `json:"seq"`
	Type  string `json:"type"`
	Round int    `json:"round,omitempty"`
	Code  Code   `json:"code,omitempty"`
}

type Attempt struct {
	ID       string         `json:"id"`
	Status   string         `json:"status"`
	Revision int            `json:"revision,omitempty"`
	Events   []AttemptEvent `json:"events"`
}

type attemptWriter struct {
	id   string
	file *os.File
	seq  int
}

func (j Journal) attemptDir(session string) string {
	return filepath.Join(j.Root, ".attempts", session)
}

func (j Journal) startAttempt(session string) (*attemptWriter, error) {
	dir := j.attemptDir(session)
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, Code("audit_io")
	}
	id := hex.EncodeToString(random[:])
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, Code("audit_io")
	}
	file, err := os.OpenFile(filepath.Join(dir, id+".jsonl"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, Code("audit_io")
	}
	return &attemptWriter{id: id, file: file}, nil
}

func (w *attemptWriter) append(event AttemptEvent) error {
	event.Seq = w.seq + 1
	if err := json.NewEncoder(w.file).Encode(event); err != nil {
		return Code("audit_io")
	}
	if err := w.file.Sync(); err != nil {
		return Code("audit_io")
	}
	w.seq++
	return nil
}

func (j Journal) inspectAttempts(session string, records []Record) ([]Attempt, error) {
	dir := j.attemptDir(session)
	attempts := make([]Attempt, 0)
	revisions := make(map[string]int)
	for _, record := range records {
		if record.AttemptID != "" {
			if revisions[record.AttemptID] != 0 {
				return nil, Code("audit_corrupt")
			}
			revisions[record.AttemptID] = record.Revision
		}
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		if len(revisions) != 0 {
			return nil, Code("audit_corrupt")
		}
		return attempts, nil
	}
	if err != nil {
		return nil, Code("audit_io")
	}
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".jsonl")
		if !ok || !attemptID.MatchString(id) {
			continue
		}
		if !entry.Type().IsRegular() {
			return nil, Code("audit_corrupt")
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, Code("audit_io")
		}
		attempt, err := projectAttempt(id, revisions[id], data)
		if err != nil {
			return nil, err
		}
		attempts = append(attempts, attempt)
		delete(revisions, id)
	}
	if len(revisions) != 0 {
		return nil, Code("audit_corrupt")
	}
	return attempts, nil
}

func projectAttempt(id string, revision int, data []byte) (Attempt, error) {
	attempt := Attempt{ID: id, Status: "unclosed", Events: make([]AttemptEvent, 0)}
	if revision > 0 {
		attempt.Status, attempt.Revision = "committed", revision
	}
	for {
		line, tail, ok := bytes.Cut(data, []byte("\n"))
		if !ok {
			break // A process can die in the middle of the final write.
		}
		event, valid := decodeAttemptEvent(line)
		if !valid || event.Seq != len(attempt.Events)+1 ||
			(event.Seq == 1) != (event.Type == "turn.started") {
			return Attempt{}, Code("audit_corrupt")
		}
		switch event.Type {
		case "attempt.failed":
			if revision > 0 || event.Code == "" || bytes.Contains(tail, []byte("\n")) {
				return Attempt{}, Code("audit_corrupt")
			}
			attempt.Status = "failed"
		case "turn.started", "turn.completed":
		case "model.request", "tool.request", "tool.result":
			if event.Round < 1 {
				return Attempt{}, Code("audit_corrupt")
			}
		default:
			return Attempt{}, Code("audit_corrupt")
		}
		attempt.Events = append(attempt.Events, event)
		data = tail
	}
	if revision > 0 && (len(attempt.Events) == 0 || attempt.Events[len(attempt.Events)-1].Type != "turn.completed") {
		return Attempt{}, Code("audit_corrupt")
	}
	return attempt, nil
}

func decodeAttemptEvent(line []byte) (AttemptEvent, bool) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(line, &fields); err != nil {
		return AttemptEvent{}, false
	}
	var event AttemptEvent
	if json.Unmarshal(fields["type"], &event.Type) != nil {
		return AttemptEvent{}, false
	}
	if code := fields["code"]; code != nil && json.Unmarshal(code, &event.Code) != nil {
		return AttemptEvent{}, false
	}
	seq, seqOK := auditInteger(fields["seq"])
	round, roundOK := auditInteger(fields["round"])
	event.Seq, event.Round = seq, round
	return event, seqOK && roundOK
}

func auditInteger(data json.RawMessage) (int, bool) {
	if data == nil {
		return 0, true
	}
	var value float64
	if json.Unmarshal(data, &value) != nil || math.Trunc(value) != value || math.Abs(value) > (1<<53)-1 {
		return 0, false
	}
	return int(value), true
}
