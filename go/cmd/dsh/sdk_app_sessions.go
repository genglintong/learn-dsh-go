package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/acp"
)

// Native history is a snapshot of headers, never ownership of the log. The
// writer revalidates the directory under the lease acquired during restore.
func (storage sdkSessionStorage) headers() ([]acp.Header, error) {
	projects, err := os.ReadDir(storage.root)
	entries := []acp.Header{}
	if errors.Is(err, os.ErrNotExist) {
		return entries, nil
	}
	if err != nil {
		return nil, harness.Code("session_io")
	}
	compressed := storage.compression == "zstd"
	for _, project := range projects {
		if !project.IsDir() {
			continue
		}
		root := filepath.Join(storage.root, project.Name())
		sessions, e := os.ReadDir(root)
		if e != nil {
			continue
		}
		for _, session := range sessions {
			if !session.IsDir() {
				continue
			}
			dir := filepath.Join(root, session.Name())
			files, e := os.ReadDir(dir)
			if e != nil {
				continue
			}
			var file string
			latest := -1
			for _, entry := range files {
				if !entry.Type().IsRegular() || strings.HasSuffix(entry.Name(), ".zstd") != compressed {
					continue
				}
				m := nativeLogName.FindStringSubmatch(entry.Name())
				if m == nil {
					continue
				}
				version, e := strconv.Atoi(m[1])
				if m[1] != "" && e != nil {
					continue
				}
				if version > latest {
					file = filepath.Join(dir, entry.Name())
					latest = version
				}
			}
			if file == "" {
				continue
			}
			line, e := nativeGenerationHeader(file, compressed)
			var h struct {
				acp.Header
				Type string `json:"type"`
			}
			if e != nil || json.Unmarshal(line, &h) != nil || h.Type != "session" || h.Created < 0 || h.Created > maxSafeSDKInteger || h.ID == "" || encodeNativeSegment(h.ID) != session.Name() {
				continue
			}
			entries = append(entries, h.Header)
		}
	}
	return entries, nil
}
