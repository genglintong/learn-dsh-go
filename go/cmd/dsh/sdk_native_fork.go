package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"unicode/utf8"

	"dsh-lesson/harness"
	"dsh-lesson/internal/filelock"
)

// The offline CLI requires an explicitly selected native V4 store. Never
// migrate a source, trim its tail, or open it as a running SDK conversation.
type forkReceipt struct {
	Inherited int `json:"inheritedEventCount"`
	Total     int `json:"eventCount"`
}

func forkNative(args []string) (forkReceipt, error) {
	var zero forkReceipt
	compressed := len(args) > 0 && args[0] == "--zstd"
	if compressed {
		args = args[1:]
	}
	if len(args) < 2 || len(args) > 3 || sdkDSHHome() == "" || os.Getenv("DSH_STORE") != "" {
		return zero, harness.Code("invalid_config")
	}
	source, child := args[0], args[1]
	if !validSDKSession(source) || !validSDKSession(child) {
		return zero, harness.Code("invalid_session")
	}
	if source == child {
		return zero, harness.Code("session_already_exists")
	}
	var cut *int
	if len(args) == 3 {
		n, err := strconv.ParseUint(args[2], 10, 53)
		if err != nil || int(n) < 0 || uint64(int(n)) != n {
			return zero, harness.Code("INVALID_BOUNDARY")
		}
		v := int(n)
		cut = &v
	}
	config := sdkSessionStorage{configured: true, compression: "none"}
	if compressed {
		config.compression = "zstd"
	}
	store, err := config.resolve()
	if err != nil {
		return zero, err
	}
	if err = store.checkEncoding(); err != nil {
		return zero, err
	}
	path, err := findNativeSDKLog(store.root, source, compressed)
	if err != nil {
		return zero, err
	}
	if path == "" {
		return zero, harness.Code("unknown_session")
	}
	if filepath.Base(path) != nativeSessionFilename(compressed) {
		return zero, harness.Code("session_format_unsupported")
	}
	release, err := nativeSDKLease(filepath.Join(filepath.Dir(path), "session.lock"))
	if errors.Is(err, filelock.ErrBusy) {
		return zero, harness.Code("session_already_open")
	}
	if err != nil {
		return zero, harness.Code("session_io")
	}
	defer release()
	raw, err := os.ReadFile(path)
	if err != nil {
		return zero, harness.Code("session_io")
	}
	if compressed {
		plain, _, end, err := decodeNativeZstd(raw)
		if err != nil || end != len(raw) {
			return zero, harness.Code("session_corrupt")
		}
		raw = plain
	}
	return store.publishFork(raw, source, child, cut, "")
}

func (store sdkSessionStorage) publishFork(raw []byte, source, child string, cut *int, sideParent string) (forkReceipt, error) {
	var zero forkReceipt
	first, cwd, receipt, err := nativeForkSnapshot(raw, source, cut)
	if err != nil {
		return zero, err
	}
	timeline, err := store.open("", child, cwd, false)
	if err != nil {
		return zero, err
	}
	defer timeline.close()
	timeline.inheritPreset(raw)
	if err = timeline.materializeNativeLog(first, true, sideParent); err != nil {
		var conflict nativeCreationConflict
		if errors.As(err, &conflict) {
			return zero, harness.Code("session_already_exists")
		}
		return zero, err
	}
	return receipt, nil
}

func nativeForkSnapshot(raw []byte, source string, cut *int) ([]byte, string, forkReceipt, error) {
	var zero forkReceipt
	bad := harness.Code("session_corrupt")
	if !bytes.HasSuffix(raw, []byte{'\n'}) || !utf8.Valid(raw) {
		return nil, "", zero, bad
	}
	_, body, _ := bytes.Cut(raw, []byte{'\n'})
	n := bytes.Count(body, []byte{'\n'})
	if cut != nil {
		if *cut < 0 || *cut >= n {
			return nil, "", zero, harness.Code("INVALID_BOUNDARY")
		}
		n = *cut + 1
	}
	// Validate complete physical rows through the cut, including grouped
	// compaction records. Later source events are not visible to the child.
	rest := body
	rows := make([]json.RawMessage, 0, n)
	for i := 0; i < n; i++ {
		var line []byte
		line, rest, _ = bytes.Cut(rest, []byte{'\n'})
		rows = append(rows, line)
	}
	prefix := body[:len(body)-len(rest)]
	_, cwd, err := parseNativeSDKLog(raw[:len(raw)-len(rest)], source)
	if err != nil {
		return nil, "", zero, err
	}
	input, err := json.Marshal(map[string]any{"events": rows})
	if err != nil {
		return nil, "", zero, bad
	}
	seed, err := harness.BuildForkSeed(input)
	if err != nil {
		return nil, "", zero, err
	}
	// Keep the source bytes, including high-precision numbers and opaque fields.
	// Re-encode only the synthetic tail.
	var out bytes.Buffer
	out.Write(prefix)
	enc := json.NewEncoder(&out)
	for _, e := range seed.Events[seed.Inherited:] {
		if enc.Encode(e) != nil {
			return nil, "", zero, bad
		}
	}
	return out.Bytes(), cwd, forkReceipt{seed.Inherited, len(seed.Events)}, nil
}
