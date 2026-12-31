// Package instructions projects workspace guidance into ordinary user blocks.
// The runtime opts in explicitly. No directory walk or filesystem watcher runs.
package instructions

import (
	"bytes"
	"context"
	"crypto/sha1" // Wire identifier for a document, never an authority check.
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	User     = "user-global"
	Agents   = "agents-global"
	Filename = "AGENTS.md"
	Kind     = "agent-instructions"
)

type Config struct {
	Markers    []string `json:"projectRootMarkers"`
	MaxBytes   int      `json:"maxBytes"`
	MaxSource  int      `json:"maxSourceBytes"`
	Candidates []string `json:"instructionFileCandidates"`
	Local      []string `json:"localInstructionFileCandidates"`
}

func Defaults() Config {
	return Config{[]string{".git"}, 65536, 1 << 20, []string{Filename, "CLAUDE.md"}, []string{"AGENTS.local.md", "CLAUDE.local.md"}}
}

func validName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00")
}

// Parse validates a plugin patch and applies the same candidate defaults as the base profile.
func Parse(fields map[string]any) (*Config, bool) {
	if _, ok := fields["maxBytes"]; !ok {
		return nil, false
	}
	for k, v := range fields {
		if v == nil || !slices.Contains([]string{"projectRootMarkers", "maxBytes", "maxSourceBytes", "instructionFileCandidates", "localInstructionFileCandidates"}, k) {
			return nil, false
		}
		if values, ok := v.([]any); ok {
			for _, item := range values {
				if _, ok := item.(string); !ok {
					return nil, false
				}
			}
		}
	}
	cfg := Defaults()
	raw, err := json.Marshal(fields)
	if err != nil || json.Unmarshal(raw, &cfg) != nil || cfg.MaxSource < 1 || int64(cfg.MaxSource) > 9007199254740991 || int64(cfg.MaxBytes) > 9007199254740991 {
		return nil, false
	}
	for _, marker := range cfg.Markers {
		if !validName(marker) {
			return nil, false
		}
	}
	bad := func(s string) bool { return !validName(s) }
	cfg.Candidates = slices.DeleteFunc(cfg.Candidates, bad)
	cfg.Local = slices.DeleteFunc(cfg.Local, bad)
	return &cfg, true
}

func (c Config) identity(root, cwd string) string {
	relative, _ := filepath.Rel(cwd, root)
	if relative == "." {
		relative = ""
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(struct {
		Root string `json:"projectRoot"`
		Config
	}{relative, c})
	return strings.TrimSuffix(buf.String(), "\n")
}

func findRoot(ctx context.Context, cwd string, markers []string) (string, error) {
	for current := cwd; ; current = filepath.Dir(current) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		for _, marker := range markers {
			_, err := os.Stat(filepath.Join(current, marker))
			if err == nil {
				return current, nil
			}
			if !errors.Is(err, os.ErrNotExist) {
				return "", errors.New("workspace root unavailable")
			}
		}
		if filepath.Dir(current) == current {
			return cwd, nil
		}
	}
}

// Chain returns only root and its descendants, in increasing specificity.
func Chain(root, cwd string) []string {
	rel, err := filepath.Rel(root, cwd)
	if err != nil || !filepath.IsLocal(rel) {
		return nil
	}
	dirs := []string{root}
	if rel != "." {
		for _, part := range strings.Split(rel, string(filepath.Separator)) {
			root = filepath.Join(root, part)
			dirs = append(dirs, root)
		}
	}
	return dirs
}

func group(dir string) string {
	if dir == Agents {
		return User
	}
	return dir
}

func scope(dir, name string) string { return dir + "\x00" + name }
func display(root, dir string) string {
	rel, _ := filepath.Rel(root, dir)
	first, _, _ := strings.Cut(rel, string(filepath.Separator))
	if first == User || first == Agents {
		return "." + string(filepath.Separator) + rel
	}
	return rel
}

type location struct{ directory, path, base, relative string }

func (l location) key() string      { return scope(l.directory, filepath.Base(l.path)) }
func (l location) absolute() string { return filepath.Join(l.base, l.relative) }

type file struct {
	location
	text, action string
}

func digest(s string) string {
	b := sha1.Sum([]byte(s))
	return hex.EncodeToString(b[:])
}

func trimmed(s string) string {
	return strings.Trim(s, "\u0009\u000a\u000b\u000c\u000d \u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff")
}

func (f file) change() Change {
	ch := Change{Scope: f.key(), Path: f.path, Action: f.action}
	if ch.Action != "remove" {
		ch.Digest = digest(f.text)
	}
	return ch
}

type Homes struct{ DSH, Agents string }

func (h Homes) globals() []location {
	var out []location
	if h.DSH != "" {
		out = append(out, location{User, "$DSH_HOME/" + Filename, h.DSH, Filename})
	}
	if h.Agents != "" {
		out = append(out, location{Agents, "$DSH_AGENTS_HOME/" + Filename, h.Agents, Filename})
	}
	return out
}

func (c Config) project(root, dir string) []location {
	var out []location
	for _, name := range slices.Concat(c.Candidates, c.Local) {
		if !validName(name) {
			continue
		}
		path := dir + string(filepath.Separator) + name
		if dir == "." {
			path = name
		}
		out = append(out, location{dir, path, root, filepath.Join(dir, name)})
	}
	return out
}

// Do not follow a candidate out of its designated home or project. Check
// size both before opening and while reading, including concurrent growth.
func readBounded(l location, limit int) (text string, absent, unavailable bool) {
	if !filepath.IsLocal(l.relative) {
		return "", false, true
	}
	base, err := os.OpenRoot(l.base)
	if err != nil {
		return "", errors.Is(err, os.ErrNotExist), !errors.Is(err, os.ErrNotExist)
	}
	defer base.Close()
	info, err := base.Stat(l.relative)
	if errors.Is(err, os.ErrNotExist) {
		return "", true, false
	}
	if err == nil && !info.Mode().IsRegular() {
		return "", true, false
	}
	if err != nil || info.Size() > int64(limit) {
		return "", false, true
	}
	input, err := base.Open(l.relative)
	if err != nil {
		return "", false, true
	}
	defer input.Close()
	got, err := input.Stat()
	if err != nil || !got.Mode().IsRegular() || !os.SameFile(info, got) {
		return "", false, true
	}
	b, err := io.ReadAll(io.LimitReader(input, int64(limit)+1))
	if err != nil || len(b) > limit || !utf8.Valid(b) {
		return "", false, true
	}
	return string(b), false, false
}
