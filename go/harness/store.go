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
	Version      int       `json:"version"`
	Revision     int       `json:"revision"`
	AttemptID    string    `json:"attemptId,omitempty"`
	SDKMessageID string    `json:"sdkMessageId,omitempty"`
	Text         string    `json:"text"`
	Events       []Event   `json:"events"`
	Messages     []Message `json:"messages"`
}

var sdkMessageID = regexp.MustCompile(`^msg-[0-9a-f]{32}$`)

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
		(record.SDKMessageID != "" && !sdkMessageID.MatchString(record.SDKMessageID)) ||
		(record.AttemptID != "" && !attemptID.MatchString(record.AttemptID)) || len(record.Events) < 2 || len(record.Messages) < 2 {
		return false
	}
	for _, message := range record.Messages {
		if len(message.UserContent) != 0 {
			text, hasImage, valid := UserContentText(message.UserContent)
			if !valid || !hasImage || message.Role != "user" || text != message.Content || len(message.UserBlocks) != 0 {
				return false
			}
		}
		if len(message.ToolContent) != 0 {
			text, hasImage, valid := UserContentText(message.ToolContent)
			if !valid || !hasImage && len(message.ToolContent) < 2 || message.Role != "tool" || message.IsError || message.ToolCallID == "" || text != message.Content {
				return false
			}
		}
	}
	if record.Messages[0].Role != "user" || record.Events[0].Type != "turn.started" ||
		record.Events[len(record.Events)-1].Type != "turn.completed" {
		return false
	}
	lastAssistant := len(record.Messages) - 1
	for lastAssistant >= 0 && record.Messages[lastAssistant].Role != "assistant" {
		lastAssistant--
	}
	if lastAssistant < 0 || record.Messages[lastAssistant].Content != record.Text {
		return false
	}
	results := record.Messages[lastAssistant+1:]
	if len(results) == 0 {
		return true
	}
	calls := record.Messages[lastAssistant].ToolCalls
	if record.SDKMessageID == "" || len(results) != len(calls) || !validCalls(calls) {
		return false
	}
	for i, result := range results {
		if result.Role != "tool" || result.ToolCallID != calls[i].ID {
			return false
		}
	}
	return true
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
