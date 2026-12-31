package main

import (
	"bytes"
	"dsh-lesson/internal/preset"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"dsh-lesson/harness"
	"dsh-lesson/internal/filelock"
)

type sdkEvent struct {
	Seq             int             `json:"seq"`
	Time            int64           `json:"time"`
	Type            string          `json:"type"`
	Data            json.RawMessage `json:"data"`
	SurfaceOp       any             `json:"surfaceOp,omitempty"`
	SourceEventSeqs []int           `json:"sourceEventSeqs,omitempty"`
	Ignorable       bool            `json:"ignorable,omitempty"`
	nativeOpaque    *sdkOpaqueEvent
}

type sdkEventRow struct {
	Event         sdkEvent   `json:"event"`
	User          *sdkEvent  `json:"user,omitempty"`
	AfterRevision *int       `json:"afterRevision,omitempty"`
	BeforeUser    []sdkEvent `json:"beforeUser,omitempty"`
	AfterUser     []sdkEvent `json:"afterUser,omitempty"`
}

func (row sdkEventRow) events() []sdkEvent {
	events := append([]sdkEvent{row.Event}, row.BeforeUser...)
	if row.User != nil {
		events = append(events, *row.User)
	}
	return append(events, row.AfterUser...)
}

type sdkTimeline struct {
	initialPreset   string
	binding         *preset.Binding
	checkpoints     sdkProjectionLink
	nativeDepth     int
	deliveryHeader  map[string]any
	nativeParent    string
	release         func()
	log             *os.File
	native          bool
	origin          string
	nativeID        string
	nativeRoot      string
	nativePath      string
	createdAt       int64
	nativeCommitted int64
	nativeTail      bool
	nativeZstd      bool
	migration       *nativeSDKMigration
	nativeRecovered []byte
	nativeRejected  error
	nativePending   bytes.Buffer
}

func openSDKTimeline(root, id string) (*sdkTimeline, error) {
	lock, err := acquireSDKLock(root, id, true)
	if err != nil {
		return nil, err
	}
	log, err := os.OpenFile(filepath.Join(filepath.Dir(lock.Name()), "events.jsonl"), os.O_CREATE|os.O_RDWR|os.O_APPEND, 0600)
	if err != nil {
		lock.Close()
		return nil, harness.Code("session_io")
	}
	return &sdkTimeline{release: func() { _ = lock.Close() }, log: log}, nil
}

func acquireSDKLock(root, id string, exclusive bool) (*os.File, error) {
	dir := filepath.Join(root, ".sdk", id)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, harness.Code("session_io")
	}
	lock, err := filelock.Acquire(filepath.Join(dir, "session.lock"), exclusive)
	if errors.Is(err, filelock.ErrBusy) {
		return nil, harness.Code("session_already_open")
	}
	if err != nil {
		return nil, harness.Code("session_io")
	}
	return lock, nil
}

func (s *sdkTimeline) close() error {
	if s.binding != nil {
		defer s.binding.Close()
	}
	var flushErr error
	if s.nativePending.Len() > 0 {
		flushErr = s.materializeNative(s.nativePending.Bytes())
	}
	s.checkpoints.close()
	if s.log != nil {
		_ = s.log.Close()
	}
	if s.release != nil {
		s.release()
	}
	return flushErr
}

func (s *sdkTimeline) read() ([]sdkEventRow, error) {
	if s.migration != nil {
		s.origin = s.migration.origin
		s.readHeader(s.migration.header)
		return s.migration.rows, nil
	}
	if s.log == nil {
		return nil, nil // A new native session has no events until its first append.
	}
	data, err := os.ReadFile(s.log.Name())
	if err != nil {
		return nil, harness.Code("session_io")
	}
	if s.native {
		physicalSize := len(data)
		end := bytes.LastIndexByte(data, '\n') + 1
		var plaintext, recovered []byte
		if s.nativeZstd {
			plaintext, recovered, end, err = decodeNativeZstd(data)
			if err != nil {
				return nil, err
			}
		} else {
			plaintext = data[:end]
		}
		rows, origin, err := parseNativeGenerationAtDepth(plaintext, s.nativeID, 4, s.nativeParent, s.createdAt, max(1, s.nativeDepth))
		if err == nil {
			s.origin = origin
			s.readHeader(plaintext)
			s.nativeCommitted, s.nativeTail, s.nativeRecovered = int64(end), end < physicalSize, recovered
		}
		return rows, err
	}
	end := bytes.LastIndexByte(data, '\n') + 1
	if end < len(data) {
		// Only the owner may discard a torn final row. Complete corrupt rows remain visible.
		if s.log.Truncate(int64(end)) != nil || s.log.Sync() != nil {
			return nil, harness.Code("session_io")
		}
	}
	return parseSDKRows(data[:end])
}

// Read complete rows without taking ownership, creating a lock, or repairing a tail.
func readSDKTimelineSnapshot(root, id string) ([]sdkEventRow, error) {
	data, err := os.ReadFile(filepath.Join(root, ".sdk", id, "events.jsonl"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, harness.Code("session_io")
	}
	return parseSDKRows(data[:bytes.LastIndexByte(data, '\n')+1])
}

func parseSDKRows(data []byte) ([]sdkEventRow, error) {
	var rows []sdkEventRow
	seq := 0
	for rest := data; len(rest) > 0; {
		line, remaining, _ := bytes.Cut(rest, []byte{'\n'})
		var row sdkEventRow
		if json.Unmarshal(line, &row) != nil || (row.User != nil) != (row.AfterRevision != nil) {
			return nil, harness.Code("session_corrupt")
		}
		if row.User != nil && (row.Event.Type != "step/start" || row.User.Type != "user/message") {
			return nil, harness.Code("session_corrupt")
		}
		for _, event := range row.events() {
			if event.Seq != seq+1 || event.Time <= 0 {
				return nil, harness.Code("session_corrupt")
			}
			seq++
		}
		rows = append(rows, row)
		rest = remaining
	}
	return rows, nil
}

func (s *sdkTimeline) append(row sdkEventRow) error {
	if s.native {
		if err := s.appendNative(row); err != nil {
			return err
		}
		s.cacheCommitted(row)
		return nil
	}
	if json.NewEncoder(s.log).Encode(row) != nil || s.log.Sync() != nil {
		return harness.Code("session_io")
	}
	return nil
}
