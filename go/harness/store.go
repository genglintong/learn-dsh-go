package harness

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

var sessionID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
var revisionName = regexp.MustCompile(`^[0-9]{8}\.json$`)

type Record struct {
	Version   int       `json:"version"`
	Revision  int       `json:"revision"`
	AttemptID string    `json:"attemptId,omitempty"`
	Text      string    `json:"text"`
	Events    []Event   `json:"events"`
	Messages  []Message `json:"messages"`
}

type Journal struct{ Root string }

func recordName(revision int) string { return fmt.Sprintf("%08d.json", revision) }

func (j Journal) Load(session string) ([]Record, error) {
	if !sessionID.MatchString(session) {
		return nil, Code("invalid_session")
	}
	dir := filepath.Join(j.Root, session)
	turns := make([]Record, 0)
	entries, err := os.ReadDir(dir) // os.ReadDir returns filenames sorted.
	if errors.Is(err, fs.ErrNotExist) {
		return turns, nil
	}
	if err != nil {
		return nil, Code("session_io")
	}
	for _, entry := range entries {
		if !revisionName.MatchString(entry.Name()) {
			continue // Unpublished temp files are invisible to replay.
		}
		next := len(turns) + 1
		if entry.Name() != recordName(next) || !entry.Type().IsRegular() {
			return nil, Code("session_corrupt")
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, Code("session_io")
		}
		var record Record
		if err := json.Unmarshal(data, &record); err != nil || !record.valid(next) {
			return nil, Code("session_corrupt")
		}
		turns = append(turns, record)
	}
	return turns, nil
}

func (record Record) valid(revision int) bool {
	if record.Version != 1 || record.Revision != revision ||
		(record.AttemptID != "" && !attemptID.MatchString(record.AttemptID)) || len(record.Events) < 2 || len(record.Messages) < 2 {
		return false
	}
	first := record.Messages[0]
	last := record.Messages[len(record.Messages)-1]
	return first.Role == "user" && last.Role == "assistant" && last.Content == record.Text &&
		record.Events[0].Type == "turn.started" && record.Events[len(record.Events)-1].Type == "turn.completed"
}

func (j Journal) Commit(session string, record Record) error {
	if !sessionID.MatchString(session) {
		return Code("invalid_session")
	}
	if record.Revision < 1 || record.Revision > 99999999 || !record.valid(record.Revision) {
		return Code("session_corrupt")
	}
	dir := filepath.Join(j.Root, session)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return Code("session_io")
	}
	file, err := os.CreateTemp(dir, ".pending-*")
	if err != nil {
		return Code("session_io")
	}
	defer os.Remove(file.Name())
	writeErr := json.NewEncoder(file).Encode(record)
	syncErr := file.Sync()
	closeErr := file.Close()
	if writeErr != nil || syncErr != nil || closeErr != nil {
		return Code("session_io")
	}
	// A hard link publishes the complete file and fails if another writer won.
	err = os.Link(file.Name(), filepath.Join(dir, recordName(record.Revision)))
	if errors.Is(err, fs.ErrExist) {
		return Code("session_conflict")
	}
	if err != nil {
		return Code("session_io")
	}
	return nil
}
