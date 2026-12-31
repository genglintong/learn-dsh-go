package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"dsh-lesson/harness"
	"dsh-lesson/internal/filelock"
)

const nativeSessionLog = "session.v4.jsonl"

func nativeSessionFilename(compressed bool) string {
	if compressed {
		return nativeSessionLog + ".zstd"
	}
	return nativeSessionLog
}

type sdkSessionStorage struct {
	root, compression  string
	configured, create bool
	checkEncoding      func() error
}

func (storage *sdkSessionStorage) patch(fields map[string]any) error {
	storage.configured = true
	for key, value := range fields {
		switch key {
		case "root", "compression":
			text, ok := value.(string)
			if !ok || text == "" || strings.ContainsRune(text, 0) {
				return harness.Code("invalid_config")
			}
			if key == "root" {
				storage.root = text
			} else if text == "none" || text == "zstd" {
				storage.compression = text
			} else {
				return harness.Code("invalid_config")
			}
		default:
			return harness.Code("invalid_config")
		}
	}
	return nil
}

func (storage sdkSessionStorage) resolve() (sdkSessionStorage, error) {
	home := sdkDSHHome()
	if storage.root == "" && storage.configured && home == "" {
		user, err := os.UserHomeDir()
		if err != nil {
			return storage, harness.Code("session_io")
		}
		home = filepath.Join(user, ".dsh")
	}
	if storage.root == "" && home != "" {
		storage.root = filepath.Join(home, "sessions")
	}
	storage.create = storage.configured || home != "" && os.Getenv("DSH_STORE") == ""
	if storage.root != "" {
		root, err := filepath.Abs(storage.root)
		if err != nil {
			return storage, harness.Code("session_io")
		}
		storage.root = root
		compressed := storage.compression == "zstd"
		storage.checkEncoding = sync.OnceValue(func() error { return validateNativeEncoding(root, compressed) })
	}
	return storage, nil
}

func (storage sdkSessionStorage) validID(id string) bool {
	return validSDKSession(id) || storage.root != "" && id != "" && len(encodeNativeSegment(id)) <= 255
}

func (storage sdkSessionStorage) open(legacy, id, cwd string, resume bool) (*sdkTimeline, error) {
	if storage.checkEncoding != nil {
		if err := storage.checkEncoding(); err != nil {
			return nil, err
		}
	}
	compressed := storage.compression == "zstd"
	path, err := findNativeSDKLog(storage.root, id, compressed)
	if err != nil {
		return nil, err
	}
	if path != "" {
		if !resume {
			return nil, harness.Code("session_already_exists")
		}
		raw, readErr := nativeGenerationHeader(path, compressed)
		var header nativeChildHeader
		if readErr == nil && json.Unmarshal(raw, &header) == nil && header.Type == "session" &&
			header.ID == id && header.Origin == "subagent" {
			return nil, fmt.Errorf("subagent session \"%s\" cannot be resumed directly; resume its root session instead", id)
		}
		return openNativeSDKTimeline(storage.root, path, id, compressed)
	}
	if !storage.configured && validSDKSession(id) {
		// Preserve previously created course sessions, including ones opened
		// using the home-based course default before V4 creation was available.
		_, err := os.Lstat(filepath.Join(legacy, ".sdk", id, "origin.json"))
		if !storage.create || err == nil {
			return openSDKTimeline(legacy, id)
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, harness.Code("session_io")
		}
	}
	if resume {
		return nil, harness.Code("unknown_session")
	}
	if !storage.create {
		return nil, harness.Code("invalid_session")
	}
	if !validSDKDirectory(cwd) {
		return nil, harness.Code("session_io")
	}
	// Like the SDK server, pin the physical directory once when creating a
	// root. A new symlink at that name later must not silently retarget it.
	// Missing directories still follow ensureDirectoryLocked's error path.
	if resolved, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = resolved
	}
	return &sdkTimeline{native: true, nativeRoot: storage.root, nativeID: id, origin: cwd, nativeZstd: compressed,
		nativePath: filepath.Join(storage.root, nativeProjectKey(cwd), encodeNativeSegment(id), nativeSessionFilename(compressed)),
		createdAt:  time.Now().UnixMilli()}, nil
}

func appendNativePathUnit(out *strings.Builder, unit uint16) {
	if unit >= 'A' && unit <= 'Z' || unit >= 'a' && unit <= 'z' || unit >= '0' && unit <= '9' ||
		unit == '.' || unit == '_' || unit == '-' {
		out.WriteByte(byte(unit))
		return
	}
	fmt.Fprintf(out, "~%04X", unit)
}

func encodeNativeSegment(id string) string {
	if id == "." || id == ".." {
		return strings.Repeat("~002E", len(id))
	}
	var encoded strings.Builder
	for _, unit := range utf16.Encode([]rune(id)) {
		appendNativePathUnit(&encoded, unit)
	}
	return encoded.String()
}

func nativeProjectKey(cwd string) string {
	var encoded strings.Builder
	separator := false
	for _, unit := range utf16.Encode([]rune(cwd)) {
		if unit == '/' || unit == '\\' || unit == ':' {
			if !separator {
				encoded.WriteByte('-')
			}
			separator = true
		} else {
			appendNativePathUnit(&encoded, unit)
			separator = false
		}
	}
	slug := strings.TrimLeft(encoded.String(), "-")
	if slug == "" {
		slug = "root"
	}
	return "--" + slug[:min(251, len(slug))] + "--"
}

type nativeCreationConflict struct{ message string }

func (conflict nativeCreationConflict) Error() string { return conflict.message }

func (s *sdkTimeline) materializeNative(first []byte) error {
	return s.materializeNativeLog(first, false, "")
}

func (s *sdkTimeline) materializeNativeLog(first []byte, seeded bool, sideParent string) error {
	bad := harness.Code("session_io")
	project, dir := filepath.Dir(filepath.Dir(s.nativePath)), filepath.Dir(s.nativePath)
	if os.MkdirAll(s.nativeRoot, 0700) != nil || syncNativeDirectory(filepath.Dir(s.nativeRoot)) != nil {
		return bad
	}
	for _, directory := range []string{project, dir} {
		if err := os.Mkdir(directory, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return bad
		}
		info, err := os.Lstat(directory)
		if err != nil || !info.IsDir() || syncNativeDirectory(filepath.Dir(directory)) != nil {
			return bad
		}
	}
	if s.release == nil {
		release, err := nativeSDKLease(filepath.Join(dir, "session.lock"))
		if errors.Is(err, filelock.ErrBusy) {
			return nativeCreationConflict{fmt.Sprintf(`session "%s" is already owned by an active write handle`, s.nativeID)}
		}
		if err != nil {
			return bad
		}
		s.release = release
	}
	path, err := findNativeSDKLog(s.nativeRoot, s.nativeID, s.nativeZstd)
	if err != nil {
		return err
	}
	existing := nativeCreationConflict{fmt.Sprintf(`refusing to materialize "%s": a log already exists on disk (open it instead)`, s.nativeID)}
	if path != "" {
		return existing
	}
	var content bytes.Buffer
	header := map[string]any{
		"type": "session", "version": 4, "id": s.nativeID, "cwd": s.origin,
		"createdAt": s.createdAt, "delegationDepth": 0, "isSeeded": seeded,
	}
	if s.nativeParent != "" {
		header["parentSession"] = s.nativeParent
		header["origin"] = "subagent"
		header["delegationDepth"] = max(1, s.nativeDepth)
	} else if sideParent != "" {
		header["parentSession"] = sideParent
		header["origin"] = "side"
	}
	if s.initialPreset != "" {
		header["agentPreset"] = s.initialPreset
	}
	s.rememberHeader(header)
	if json.NewEncoder(&content).Encode(header) != nil {
		return bad
	}
	physical := content.Bytes()
	if s.nativeZstd {
		header, err := encodeNativeZstd(physical)
		if err != nil {
			return err
		}
		events, err := encodeNativeZstd(first)
		if err != nil {
			return err
		}
		physical = append(header, events...)
	} else {
		content.Write(first)
		physical = content.Bytes()
	}
	if err := publishNativeGeneration(s.nativePath, physical); err != nil {
		if errors.Is(err, os.ErrExist) {
			return existing
		}
		return bad
	}
	s.log, err = os.OpenFile(s.nativePath, os.O_RDWR|os.O_APPEND, 0600)
	if err != nil {
		return bad
	}
	s.nativeCommitted = int64(len(physical))
	return nil
}

func publishNativeGeneration(path string, physical []byte) error {
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, "session.v4.*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, writeErr := temp.Write(physical)
	syncErr := temp.Sync()
	closeErr := temp.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return err
	}
	if err := publishNativeFile(temp.Name(), path); err != nil {
		return err
	}
	return syncNativeDirectory(dir)
}
