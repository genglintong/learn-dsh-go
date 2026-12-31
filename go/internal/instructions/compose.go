package instructions

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"strings"
)

type Change struct {
	Action string `json:"action"`
	Scope  string `json:"scope"`
	Path   string `json:"path"`
	Digest string `json:"digest,omitempty"`
}

type Source struct {
	Kind     string   `json:"kind"`
	Form     string   `json:"form"`
	Baseline bool     `json:"baseline,omitempty"`
	Identity string   `json:"baselineIdentity,omitempty"`
	Changes  []Change `json:"changes"`
}

func (s Source) Fields() map[string]any {
	b, _ := json.Marshal(s)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return out
}

func Decode(m map[string]any) (Source, bool) {
	var s Source
	b, err := json.Marshal(m)
	if err != nil || json.Unmarshal(b, &s) != nil || s.Kind != Kind || s.Form != "instructions" || s.Changes == nil ||
		s.Baseline != (s.Identity != "") || !s.Baseline && len(s.Changes) == 0 {
		return Source{}, false
	}
	for _, ch := range s.Changes {
		dir, name, found := strings.Cut(ch.Scope, "\x00")
		if !found || !validName(name) || !filepath.IsLocal(dir) || (!filepath.IsLocal(ch.Path) || filepath.Base(ch.Path) != name) || strings.ContainsAny(dir+ch.Path, "\x00") {
			return Source{}, false
		}
		switch ch.Action {
		case "set", "replace":
			if _, err := hex.DecodeString(ch.Digest); len(ch.Digest) != 40 || err != nil {
				return Source{}, false
			}
		case "remove":
			if ch.Digest != "" {
				return Source{}, false
			}
		default:
			return Source{}, false
		}
	}
	return s, true
}

type Message struct {
	Blocks []string
	Source Source
}

type Reader struct {
	prepared string
	excluded map[string]bool
}

type view struct {
	baseline Source
	visible  map[string]Change
	order    []string
}

func (v *view) record(src Source) {
	if src.Baseline {
		v.baseline = src
	}
	for _, ch := range src.Changes {
		if _, ok := v.visible[ch.Scope]; !ok {
			v.order = append(v.order, ch.Scope)
		}
		v.visible[ch.Scope] = ch
	}
}

type locations struct {
	names map[string][]location
	order []string
}

func (l *locations) add(dir string, items []location) {
	if l.names == nil {
		l.names = map[string][]location{}
	}
	if _, ok := l.names[dir]; ok {
		return
	}
	l.names[dir] = items
	l.order = append(l.order, dir)
}

func baseLocations(cfg Config, homes Homes, root, cwd string) locations {
	var l locations
	for _, candidate := range homes.globals() {
		key := group(candidate.directory)
		l.add(key, nil)
		l.names[key] = append(l.names[key], candidate)
	}
	for _, dir := range Chain(root, cwd) {
		key := display(root, dir)
		l.add(key, cfg.project(root, key))
	}
	return l
}

// A file dropped for space must not come straight back as a "new" instruction.
// An identical sibling may be reconsidered after it diverges.
func (r *Reader) prepare(ctx context.Context, cfg Config, base locations, identity string, replacing bool) (rendering, error) {
	var files []file
	seen := map[string]bool{}
	peers := map[string]string{}
	for _, dir := range base.order {
		kept := map[string]string{}
		for _, candidate := range base.names[dir] {
			if err := ctx.Err(); err != nil {
				return rendering{}, err
			}
			if seen[candidate.absolute()] {
				continue
			}
			seen[candidate.absolute()] = true
			text, absent, unavailable := readBounded(candidate, cfg.MaxSource)
			if absent || unavailable {
				continue
			}
			hash := digest(trimmed(text))
			if first, ok := kept[hash]; ok {
				peers[candidate.key()] = first
				continue
			}
			kept[hash] = candidate.key()
			files = append(files, file{candidate, text, "set"})
		}
	}
	var built rendering
	if len(files) > 0 || replacing {
		built = render(files, cfg.MaxBytes, false, replacing)
	}
	r.prepared = identity
	r.excluded = map[string]bool{}
	for _, f := range files {
		r.excluded[f.key()] = true
	}
	for _, f := range built.included() {
		delete(r.excluded, f.key())
	}
	for key, peer := range peers {
		if r.excluded[peer] {
			r.excluded[key] = true
		}
	}
	return built, nil
}

func (v view) baselineChanges(files []file, replacing bool) []Change {
	changes := []Change{}
	if replacing {
		current := map[string]bool{}
		for _, f := range files {
			current[f.key()] = true
		}
		for _, ch := range v.baseline.Changes {
			if ch.Action != "remove" && !current[ch.Scope] {
				changes = append(changes, Change{Action: "remove", Scope: ch.Scope, Path: ch.Path})
			}
		}
	}
	for _, f := range files {
		changes = append(changes, f.change())
	}
	return changes
}

// Delta selects a state transition only when the model's *visible* content
// would change. Reading a file successfully is not a delivery receipt.
func Delta(previous Change, exists bool, currentDigest string) string {
	active := previous.Action == "set" || previous.Action == "replace"
	switch {
	case !exists && active:
		return "remove"
	case !exists:
		return ""
	case !active:
		return "set"
	case previous.Digest != currentDigest:
		return "replace"
	default:
		return ""
	}
}

func (r *Reader) changes(ctx context.Context, cfg Config, dirs locations, v view, seen map[string]bool, base locations) ([]file, error) {
	var out []file
	for _, dir := range dirs.order {
		kept := map[string]bool{}
		var groupFiles []file
		for _, l := range dirs.names[dir] {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			prev := v.visible[l.key()]
			if seen[l.absolute()] {
				continue
			}
			seen[l.absolute()] = true
			if base.names[dir] != nil && r.excluded[l.key()] {
				if Delta(prev, false, "") == "remove" {
					out = append(out, file{l, "", "remove"})
				}
				continue
			}
			text, absent, unavailable := readBounded(l, cfg.MaxSource)
			if unavailable {
				// An unreliable probe invalidates the group's duplicate decisions.
				groupFiles = nil
				break
			}
			if !absent {
				key := digest(trimmed(text))
				absent = kept[key]
				kept[key] = true
			}
			action := Delta(prev, !absent, digest(text))
			if action != "" {
				if action == "remove" {
					text = ""
				}
				groupFiles = append(groupFiles, file{l, text, action})
			}
		}
		out = append(out, groupFiles...)
	}
	return out, nil
}

// Compose compares the file tree with only the still-visible sources. A caller
// may prepare a message without accepting it. Its changes become authoritative
// when the next invocation includes it in visible.
func (r *Reader) Compose(ctx context.Context, cfg Config, homes Homes, cwd string, visible []Source, touched []string) (Message, error) {
	if cfg.MaxBytes <= 0 {
		return Message{}, nil
	}
	root, err := findRoot(ctx, cwd, cfg.Markers)
	if err != nil {
		return Message{}, err
	}
	identity := cfg.identity(root, cwd)
	v := view{visible: map[string]Change{}}
	for _, src := range visible {
		v.record(src)
	}
	keep := v.baseline.Identity == identity
	replacing := !keep && v.baseline.Baseline
	base := baseLocations(cfg, homes, root, cwd)
	result := Message{Source: Source{Kind: Kind, Form: "instructions", Changes: []Change{}}}
	if !keep || r.prepared != identity {
		built, err := r.prepare(ctx, cfg, base, identity, replacing)
		if err != nil {
			return Message{}, err
		}
		if !keep && built.text != "" {
			result.Blocks = append(result.Blocks, built.text)
			result.Source.Baseline = true
			result.Source.Identity = identity
			result.Source.Changes = v.baselineChanges(built.included(), replacing)
			v.record(result.Source)
		}
	}
	var check locations
	if keep {
		for _, dir := range base.order {
			check.add(dir, base.names[dir])
		}
	}
	for _, key := range v.order {
		dir, _, _ := strings.Cut(key, "\x00")
		dir = group(dir)
		if _, ok := base.names[dir]; ok {
			continue
		}
		if filepath.IsLocal(dir) && dir != User {
			check.add(dir, cfg.project(root, dir))
		}
	}
	for _, path := range touched {
		if !filepath.IsAbs(path) {
			path = filepath.Join(cwd, path)
		}
		chain := Chain(cwd, filepath.Dir(path))
		for i, dir := range chain {
			if i == 0 {
				continue
			}
			name := display(root, dir)
			check.add(name, cfg.project(root, name))
		}
	}
	changed, err := r.changes(ctx, cfg, check, v, map[string]bool{}, base)
	if err != nil {
		return Message{}, err
	}
	if len(changed) > 0 {
		rendered := render(changed, cfg.MaxBytes, true, false)
		if included := rendered.included(); len(included) > 0 && rendered.text != "" {
			result.Blocks = append(result.Blocks, rendered.text)
			for _, f := range included {
				result.Source.Changes = append(result.Source.Changes, f.change())
			}
		}
	}
	return result, ctx.Err()
}
