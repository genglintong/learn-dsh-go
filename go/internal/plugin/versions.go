package plugin

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/semver"
)

type Fields = map[string]any

func object(v any) Fields { o, _ := v.(Fields); return o }
func text(v any) string   { s, _ := v.(string); return s }
func stringField(out, source Fields, key string) {
	if s, ok := source[key].(string); ok {
		out[key] = s
	}
}

type Release struct {
	Version     string   `json:"version"`
	PublishedAt string   `json:"publishedAt,omitempty"`
	Tags        []string `json:"tags"`
	Prerelease  bool     `json:"prerelease"`
}

func versionKey(raw string) string {
	if len(raw) > 256 {
		return ""
	}
	value := "v" + strings.TrimPrefix(strings.TrimSpace(raw), "v")
	if !semver.IsValid(value) {
		return ""
	}
	core, _, _ := strings.Cut(value[1:], "+")
	core, _, _ = strings.Cut(core, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return ""
	}
	for _, p := range parts {
		if _, e := strconv.ParseUint(p, 10, 53); e != nil {
			return ""
		}
	}
	return value
}
func releaseTags(raw json.RawMessage) map[string][]string {
	tags := map[string][]string{}
	input := json.NewDecoder(bytes.NewReader(raw))
	if start, _ := input.Token(); start != json.Delim('{') {
		return tags
	}
	for input.More() {
		name, e := input.Token()
		if e != nil {
			break
		}
		var value any
		if input.Decode(&value) != nil {
			break
		}
		if v, ok := value.(string); ok {
			tags[v] = append(tags[v], text(name))
		}
	}
	return tags
}
func NewerVersions(answer []byte, installed string) ([]Release, error) {
	var data struct {
		Versions any             `json:"versions"`
		Times    any             `json:"time"`
		Tags     json.RawMessage `json:"dist-tags"`
	}
	if json.Unmarshal(answer, &data) != nil {
		return nil, ErrManifest
	}
	base := versionKey(installed)
	if base == "" {
		return nil, ErrManifest
	}
	versions, ok := data.Versions.([]any)
	if single, yes := data.Versions.(string); yes {
		versions = []any{single}
	} else if !ok {
		return nil, ErrManifest
	}
	tags := releaseTags(data.Tags)
	out := []Release{}
	for _, v := range versions {
		name := text(v)
		key := versionKey(name)
		if key == "" || semver.Compare(key, base) <= 0 {
			continue
		}
		out = append(out, Release{name, text(object(data.Times)[name]), append([]string{}, tags[name]...), semver.Prerelease(key) != ""})
	}
	slices.SortStableFunc(out, func(a, b Release) int { return semver.Compare(versionKey(b.Version), versionKey(a.Version)) })
	return out, nil
}
func VersionFacts(data Fields, name, version string) Fields {
	manifest := Fields{"name": name, "version": version}
	stringField(manifest, data, "name")
	stringField(manifest, data, "version")
	for _, k := range []string{"engines", "peerDependencies"} {
		if v, ok := data[k]; ok {
			manifest[k] = v
		}
	}
	out := Fields{"manifest": manifest, "bundle": object(object(data["dsh"])["bundle"]) != nil}
	if message := text(data["deprecated"]); message != "" {
		out["deprecated"] = message
	}
	return out
}

func InspectManifest(kind string, data Fields, registry *string) Fields {
	view := Fields{"kind": kind, "bundle": object(object(data["dsh"])["bundle"]) != nil, "registry": nil, "status": "accepted"}
	if registry != nil {
		view["registry"] = *registry
	}
	stringField(view, data, "name")
	stringField(view, data, "version")
	if note := text(data["description"]); note != "" {
		view["description"] = note
	}
	return view
}

type UpdateTarget struct {
	Kind, Installed, Source, Origin string
	Parsed                          Spec
}

func PlanUpdate(bundle Fields, name string) (UpdateTarget, error) {
	source, ok := bundle["source"].(string)
	version := text(bundle["version"])
	if !ok || text(bundle["name"]) != name || bundle["installed"] != true || bundle["availability"] != "profile" || bundle["official"] == true || bundle["readOnlyReason"] != nil || versionKey(version) == "" {
		return UpdateTarget{}, ErrUnavailable
	}
	if origin := PinnedGitOrigin(source); origin != "" {
		return UpdateTarget{Kind: "git", Source: source, Installed: version, Origin: origin}, nil
	}
	parsed, e := ParseInstallSpec(source)
	if e != nil || parsed.Kind != "registry" || parsed.Name != name || strings.Contains(parsed.Range, ":") {
		return UpdateTarget{}, ErrUnavailable
	}
	return UpdateTarget{Kind: "registry", Installed: version, Parsed: parsed}, nil
}

func readManifest(path string) (Fields, error) {
	file, e := os.Open(path)
	if e != nil {
		return nil, ErrManifest
	}
	defer file.Close()
	const max = 4 << 20
	info, e := file.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Size() > max {
		return nil, ErrManifest
	}
	raw, e := io.ReadAll(io.LimitReader(file, max+1))
	var out Fields
	if e != nil || len(raw) > max || json.Unmarshal(raw, &out) != nil || out == nil {
		return nil, ErrManifest
	}
	return out, nil
}
func patchNames(pkg Fields) ([]string, error) {
	switch value := object(object(pkg["dsh"])["bundle"])["patch"].(type) {
	case string:
		if value != "" {
			return []string{value}, nil
		}
	case []any:
		names := make([]string, 0, len(value))
		for _, v := range value {
			if text(v) == "" {
				return nil, ErrManifest
			}
			names = append(names, text(v))
		}
		return names, nil
	}
	return nil, ErrManifest
}
func localFile(dir, rel string) bool {
	if !filepath.IsLocal(rel) {
		return false
	}
	path, e := filepath.EvalSymlinks(filepath.Join(dir, rel))
	if e != nil {
		return false
	}
	sub, e := filepath.Rel(dir, path)
	if e != nil || !filepath.IsLocal(sub) {
		return false
	}
	st, e := os.Stat(path)
	return e == nil && st.Mode().IsRegular()
}
func OfficialTarget(name, anchor, version string) (string, error) {
	path, e := filepath.EvalSymlinks(anchor)
	if e != nil {
		return "", ErrUnavailable
	}
	data, e := readManifest(path)
	if e != nil || !packageName.MatchString(name) || versionKey(version) == "" {
		return "", ErrUnavailable
	}
	workspace := false
	for _, item := range object(data["dependencies"]) {
		if strings.HasPrefix(text(item), "workspace:") {
			workspace = true
		}
	}
	if data["name"] != "@deepseek-ai/dsh" || !workspace {
		return name + "@" + version, nil
	}
	root := filepath.Dir(filepath.Dir(filepath.Dir(path)))
	master, e := readManifest(filepath.Join(root, "package.json"))
	if e != nil || path != filepath.Join(root, "apps", "cli", "package.json") || master["name"] != "@deepseek-ai/dsh-root" {
		return "", ErrUnavailable
	}
	files, e := filepath.Glob(filepath.Join(root, "packages", "*", "*", "package.json"))
	if e != nil {
		return "", ErrUnavailable
	}
	chosen := ""
	for _, file := range files {
		pkg, e := readManifest(file)
		if e != nil {
			return "", ErrUnavailable
		}
		if pkg["name"] != name {
			continue
		}
		dir, e := filepath.EvalSymlinks(filepath.Dir(file))
		if e != nil || chosen != "" || pkg["private"] == true || pkg["version"] != version || !localFile(dir, text(pkg["main"])) {
			return "", ErrUnavailable
		}
		rel, e := filepath.Rel(root, dir)
		if e != nil || !filepath.IsLocal(rel) {
			return "", ErrUnavailable
		}
		paths, e := patchNames(pkg)
		if e != nil {
			return "", ErrUnavailable
		}
		for _, v := range paths {
			if !localFile(dir, v) {
				return "", ErrUnavailable
			}
		}
		chosen = dir
	}
	if chosen == "" {
		return "", ErrUnavailable
	}
	return "link:" + chosen, nil
}
