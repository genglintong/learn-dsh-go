package launcher

import (
	"errors"
	"reflect"
	"slices"

	"dsh-lesson/internal/appspec"
	"dsh-lesson/internal/profile"
	"dsh-lesson/profiles"
)

// Start keeps the initial bundle snapshot separate from the user's files.
// A package cannot swap its patch file between admission and SDK startup.
type Start struct {
	Runtime     string
	Dir         string
	Entries     []Row
	Changes     []Row
	Paths, Args []string
}

var unsupported = errors.New("profile requires an unsupported runtime change")

// The application comes from the ordered built-ins. Additional data bundles
// may occur before, between or after them. A second application is ambiguous.
func (s Selection) Runtime() (string, error) {
	var builtins []string
	for _, name := range s.Bundles {
		if profiles.ShippedBundle(name) {
			builtins = append(builtins, name)
		}
	}
	for _, key := range []string{"sdk-minimal", "headless", "sdk", "acp"} {
		if slices.Equal(builtins, templates[key]) {
			return key, nil
		}
	}
	return "", errors.New("profile runtime unavailable in this course")
}

func literal(v any) bool {
	switch x := v.(type) {
	case Row:
		for k, item := range x {
			if k == "__jsExpr" || k == "__proto__" || !literal(item) {
				return false
			}
		}
	case []any:
		for _, item := range x {
			if !literal(item) {
				return false
			}
		}
	}
	return true
}

// Match one fixed reference as data. No expression reaches the SDK parser.
func sessionCodec(id string, value any) (string, bool) {
	if id != "sessions" && id != "session-persistence-jsonl" {
		return "", false
	}
	cfg, ok := value.(Row)
	if !ok || len(cfg) != 2 || !reflect.DeepEqual(cfg["root"], Row{"__jsExpr": "dshHomePath('sessions')"}) {
		return "", false
	}
	codec, _ := cfg["compression"].(string)
	return codec, codec == "none" || codec == "zstd"
}

// No inserted plugin, group edit or executable expression can cross from
// the inspection tree into a course runtime. A name is an identity guard.
func dataPatch(row Row) bool {
	id, ok := row["id"].(string)
	if !ok || id == "" {
		return false
	}
	for k, v := range row {
		switch k {
		case "id":
		case "name":
			if _, ok := v.(string); !ok {
				return false
			}
		case "config":
			if _, ok := sessionCodec(id, v); ok {
				continue
			}
			if _, ok := v.(Row); !ok || !literal(v) {
				return false
			}
		case "disabled":
			if _, ok := v.(bool); !ok {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// These are the data-only controls for which the native runtime already
// owns the implementation. A package may choose compression, never a store.
func nativeEdit(id, key string, value any) (Row, error) {
	if codec, ok := sessionCodec(id, value); key == "config" && ok {
		return Row{"id": "sessions", "config": Row{"compression": codec}}, nil
	}
	if appspec.ApplicationRow(id) {
		return Row{"id": id, key: value}, nil
	}
	switch id {
	case "tool-fs", "session-title":
		return Row{"id": id, key: value}, nil
	case "attachment-local":
		if key == "config" {
			return Row{"id": id, key: value}, nil
		}
	}
	return nil, unsupported
}

// Compare two compositions, not two lists of patches. An early patch may
// miss its target and a later built-in may replace a whole config again.
// dataPatch forbids structural edits, so top-level row positions stay fixed.
func runtimeChanges(layers []Layer) ([]Row, int, error) {
	var base, full [][]Row
	for _, layer := range layers {
		if profiles.ShippedBundle(layer.Label) {
			base = append(base, layer.Patches)
		} else {
			for _, patch := range layer.Patches {
				if !dataPatch(patch) {
					return nil, 0, unsupported
				}
			}
		}
		full = append(full, layer.Patches)
	}
	baseline, _ := profile.Compose(base...)
	effective, warnings := profile.Compose(full...)
	if len(baseline) != len(effective) {
		return nil, 0, unsupported
	}
	var delta []Row
	for i, row := range effective {
		id, _ := row["id"].(string)
		if !reflect.DeepEqual(row["id"], baseline[i]["id"]) || !reflect.DeepEqual(row["name"], baseline[i]["name"]) {
			return nil, 0, unsupported
		}
		for _, key := range []string{"config", "disabled"} {
			v := row[key]
			if reflect.DeepEqual(v, baseline[i][key]) {
				continue
			}
			edit, err := nativeEdit(id, key, v)
			if row["group"] == true || err != nil {
				return nil, 0, unsupported
			}
			delta = append(delta, edit)
		}
	}
	return delta, warnings, nil
}

func (s Selection) startup(home string) (Start, []string, int, error) {
	name, err := s.Runtime()
	if err != nil {
		return Start{}, nil, 0, err
	}
	start := Start{Runtime: name, Dir: s.Dir}
	if len(s.Bundles) == len(templates[name]) {
		return start, nil, 0, nil
	}
	layers, skipped, err := s.Layers(home, Request{Mode: Defaults})
	if err != nil {
		return Start{}, nil, 0, err
	}
	changes, warnings, err := runtimeChanges(layers)
	start.Changes = changes
	return start, skipped, warnings, err
}
