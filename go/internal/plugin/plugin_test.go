package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type testData struct {
	Specs                                 []Spec
	Invalid                               []string
	Origins, Dependencies, Failure, Blame [][]string
	Routes                                [][]json.RawMessage
	Releases                              json.RawMessage
	Newer                                 []Release
	Mention, Block                        string
	Parsed                                []Reference
	Pending                               []string
}

func fixture(t *testing.T) testData {
	t.Helper()
	raw, e := os.ReadFile("../../../tests/fixtures/plugin.json")
	must(t, e)
	var data testData
	must(t, json.Unmarshal(raw, &data))
	return data
}
func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func same(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected synthetic result (%T, %T)", got, want)
	}
}
func put(t *testing.T, file, data string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(file), 0700))
	must(t, os.WriteFile(file, []byte(data), 0600))
}
func TestPluginSpec(t *testing.T) {
	f := fixture(t)
	for _, row := range f.Specs {
		s, e := ParseInstallSpec(" " + row.Spec + " ")
		must(t, e)
		same(t, s, row)
	}
	for _, v := range f.Invalid {
		if _, e := ParseInstallSpec(v); !errors.Is(e, ErrSpec) {
			t.Fatal("invalid spec accepted")
		}
	}
}
func TestPluginOrigins(t *testing.T) {
	for _, row := range fixture(t).Origins {
		same(t, PinnedGitOrigin(row[0]), row[1])
	}
}
func TestPluginDependencies(t *testing.T) {
	for _, row := range fixture(t).Dependencies {
		same(t, DependencySpec(row[0], row[1], "/demo/profile", row[2]), row[3])
	}
}
func TestPluginRoute(t *testing.T) {
	for _, row := range fixture(t).Routes {
		var req *string
		var cfg Registries
		var expected []*string
		for i, target := range []any{&req, &cfg.Resolved, &cfg.Registry, &cfg.Fallbacks, &expected} {
			must(t, json.Unmarshal(row[i], target))
		}
		plan, e := cfg.Plan(req)
		must(t, e)
		same(t, plan, expected)
	}
	key, e := NormalizeRegistry("HTTPS://REGISTRY.EXAMPLE.ORG:443/store")
	must(t, e)
	same(t, key, "https://registry.example.org/store/")
	if _, e = NormalizeRegistry("file:///tmp/market"); e == nil {
		t.Fatal("non HTTP registry")
	}
	primary := "https://primary.example.org"
	cfg := Registries{Registry: &primary, Fallbacks: []string{"https://mirror.example.org/"}}
	plan, e := cfg.Plan()
	must(t, e)
	same(t, len(plan), 2)
	plan, e = cfg.Plan(nil)
	must(t, e)
	same(t, plan, []*string{nil})
}
func TestPluginFault(t *testing.T) {
	f := fixture(t)
	for _, row := range f.Failure {
		same(t, ClassifyInstallFailure(row[0], nil, false), row[1])
	}
	same(t, ClassifyInstallFailure("E404", fs.ErrNotExist, false), "pnpm-missing")
	same(t, ClassifyInstallFailure("E404", fs.ErrNotExist, true), "timeout")
	spec, e := ParseInstallSpec("https://git.example.org/a/b")
	must(t, e)
	for _, row := range f.Blame {
		same(t, AttributeFailure(row[0], row[1], spec), row[2])
	}
	same(t, AttributeFailure("timeout", "fatal: host", Spec{Kind: "registry"}), "registry")
}
func TestPluginReleases(t *testing.T) {
	f := fixture(t)
	out, e := NewerVersions(f.Releases, "1.0.0")
	must(t, e)
	same(t, out, f.Newer)
	out, e = NewerVersions([]byte(`{"versions":"2.0.1"}`), "2.0.0")
	must(t, e)
	same(t, out, []Release{{Version: "2.0.1", Tags: []string{}}})
	_, e = NewerVersions([]byte("{}"), "1.0.0")
	same(t, e, ErrManifest)
}
func TestPluginFacts(t *testing.T) {
	manifest := Fields{"name": "shop", "version": "1.2.0", "engines": Fields{"node": ">=22"}, "peerDependencies": Fields{"x": "*"}}
	row := maps.Clone(manifest)
	row["dsh"] = Fields{"bundle": Fields{}}
	row["deprecated"] = "moved"
	row["description"] = ""
	same(t, VersionFacts(row, "x", "2"), Fields{"manifest": manifest, "bundle": true, "deprecated": "moved"})
	same(t, VersionFacts(nil, "box", "2"), Fields{"manifest": Fields{"name": "box", "version": "2"}, "bundle": false})
	same(t, InspectManifest("path", row, nil), Fields{"status": "accepted", "kind": "path", "name": "shop", "version": "1.2.0", "bundle": true, "registry": nil})
	installed := Fields{"name": "shop", "version": "1.2.0", "installed": true, "official": false, "source": "shop@1.2.0", "availability": "profile"}
	plan, e := PlanUpdate(installed, "shop")
	must(t, e)
	same(t, plan.Kind, "registry")
	for _, p := range []Fields{{"source": "shop@npm:alias"}, {"official": true}, {"readOnlyReason": "self"}, {"source": "github:market/shop#latest"}, {"installed": false}} {
		changed := maps.Clone(installed)
		maps.Copy(changed, p)
		_, e = PlanUpdate(changed, "shop")
		same(t, e, ErrUnavailable)
	}
}
func TestPluginTarget(t *testing.T) {
	dir, e := filepath.EvalSymlinks(t.TempDir())
	must(t, e)
	anchor := filepath.Join(dir, "apps", "cli", "package.json")
	pkg := filepath.Join(dir, "packages", "shop", "apple")
	put(t, anchor, `{"name":"cli","dependencies":{}}`)
	spec, e := OfficialTarget("apple", anchor, "1.0.0")
	must(t, e)
	same(t, spec, "apple@1.0.0")
	put(t, anchor, `{"name":"@deepseek-ai/dsh","dependencies":{"box":"workspace:*"}}`)
	_, e = OfficialTarget("apple", anchor, "1.0.0")
	same(t, e, ErrUnavailable)
	put(t, filepath.Join(dir, "package.json"), `{"name":"@deepseek-ai/dsh-root"}`)
	put(t, filepath.Join(pkg, "package.json"), `{"name":"apple","version":"1.0.0","main":"index.js","dsh":{"bundle":{"patch":["a.yml","b.yml"]}}}`)
	put(t, filepath.Join(pkg, "index.js"), "")
	put(t, filepath.Join(pkg, "a.yml"), "[]")
	_, e = OfficialTarget("apple", anchor, "1.0.0")
	same(t, e, ErrUnavailable)
	put(t, filepath.Join(pkg, "b.yml"), "[]")
	spec, e = OfficialTarget("apple", anchor, "1.0.0")
	must(t, e)
	same(t, spec, "link:"+pkg)
	_, e = OfficialTarget("apple", anchor, "2.0.0")
	same(t, e, ErrUnavailable)
}
func notice(body string) Fields {
	return Fields{"source": Fields{"kind": "user"}, "content": []any{Fields{"type": "text", "text": body}}}
}
func TestPluginMention(t *testing.T) {
	f := fixture(t)
	same(t, ParsePluginMentions(f.Mention), f.Parsed)
	first, ok := NextPluginMention(f.Mention, 0)
	same(t, ok, true)
	same(t, first.Start, 3)
	again, ok := NextPluginMention(f.Mention, first.End)
	same(t, ok, true)
	same(t, again.PackageName, "fruit")
	same(t, UniqueReferences([]Fields{notice(f.Mention), notice(f.Mention)}), f.Parsed[:2])
	for _, m := range f.Parsed {
		raw, e := FormatMention(m)
		must(t, e)
		same(t, ParsePluginMentions(raw), []Reference{m})
	}
}
func orchard(t *testing.T) (string, ReferenceReader) {
	t.Helper()
	root := t.TempDir()
	put(t, filepath.Join(root, "fruit", "README.md"), "# Fruit")
	rows := []any{}
	for i := range 15 {
		id := "missing"
		if i == 0 {
			id = "live"
		}
		rows = append(rows, Fields{"rowId": strconv.Itoa(i), "moduleName": "stock", "entryId": id, "config": Fields{"note": "sample-memo"}})
	}
	return root, ReferenceReader{Directory: func(name string) string { return filepath.Join(root, name) },
		Bundles: func(context.Context, []string) ([]Fields, error) {
			return []Fields{{"name": "fruit", "meta": Fields{"title": "fruit <market>"}, "availability": "profile", "installed": true, "enabled": true, "rows": rows}}, nil
		}, Inventory: func(context.Context) ([]Fields, error) {
			return []Fields{{"entryId": "live", "enabled": true, "fiberPhase": "active", "config": Fields{"note": "sample-memo"}}}, nil
		}}
}
func decodeNotice(t *testing.T, row Fields) (string, []Fields) {
	t.Helper()
	body := text(object(row["content"].([]any)[0])["text"])
	if !strings.Contains(body, "untrusted") || strings.Contains(body, "sample-memo") {
		t.Fatal("unsafe metadata")
	}
	_, rest, _ := strings.Cut(body, "<referenced-plugins>")
	data, _, _ := strings.Cut(rest, "</referenced-plugins>")
	var result struct{ Plugins []Fields }
	must(t, json.Unmarshal([]byte(data), &result))
	return body, result.Plugins
}
func TestPluginRecall(t *testing.T) {
	root, reader := orchard(t)
	f := fixture(t)
	out, e := ExpandPluginReferences(t.Context(), root, []Fields{notice(f.Mention)}, reader)
	must(t, e)
	same(t, len(out), 2)
	same(t, out[1]["source"], Fields{"kind": "plugin-reference", "form": "recall", "version": 1, "packages": f.Parsed[:2]})
	body, items := decodeNotice(t, out[1])
	same(t, items[0]["error"], "not a bundle in this profile")
	item := items[1]
	same(t, item["rowCount"], float64(15))
	same(t, item["rowsTruncated"], true)
	rows := item["rows"].([]any)
	same(t, len(rows), 12)
	same(t, rows[0], Fields{"rowId": "0", "moduleName": "stock", "enabled": true, "fiberPhase": "active"})
	same(t, rows[1], Fields{"rowId": "1", "moduleName": "stock"})
	same(t, item["insideWorkspace"], true)
	if strings.Contains(body, "<market>") {
		t.Fatal("embedded markup")
	}
}
func TestPluginLimit(t *testing.T) {
	var parts []string
	for i := range 11 {
		parts = append(parts, "@[fruit](dsh-plugin:fruit-"+strconv.Itoa(i)+")")
	}
	input := []Fields{notice(strings.Join(parts, " "))}
	offline := ReferenceReader{Bundles: func(_ context.Context, names []string) ([]Fields, error) {
		same(t, len(names), 8)
		return nil, ErrUnavailable
	}}
	out, e := ExpandPluginReferences(t.Context(), "", input, offline)
	must(t, e)
	body, items := decodeNotice(t, out[1])
	same(t, len(items), 8)
	same(t, items[0]["error"], "the profile bundle list could not be read")
	if !strings.Contains(body, "omitted 3 ") {
		t.Fatal("missing omission count")
	}
	c, cancel := context.WithCancel(t.Context())
	cancel()
	_, e = ExpandPluginReferences(c, "", input, offline)
	same(t, e, context.Canceled)
	input[0]["source"] = Fields{"kind": "plugin-reference"}
	out, e = ExpandPluginReferences(t.Context(), "", input, offline)
	must(t, e)
	same(t, len(out), 1)
}
func TestPluginBuilds(t *testing.T) {
	dir := t.TempDir()
	f := fixture(t)
	same(t, BlockedBuildNames(f.Block), f.Pending)
	for range 2 {
		pending, e := RecordPendingBuilds(t.Context(), dir, f.Block)
		must(t, e)
		same(t, pending, f.Pending)
	}
	path := filepath.Join(dir, policyName)
	st, e := os.Stat(path)
	must(t, e)
	if runtime.GOOS != "windows" {
		same(t, st.Mode().Perm(), os.FileMode(0600))
	}
	must(t, ApproveBuilds(t.Context(), dir, []string{"apple"}))
	data, e := os.ReadFile(path)
	must(t, e)
	var v Fields
	must(t, yaml.Unmarshal(data, &v))
	same(t, object(v["allowBuilds"])["apple"], true)
	same(t, object(v["allowBuilds"])["@shop/price"], undecided)
}
func TestPluginStale(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, policyName)
	put(t, path, "allowBuilds:\n  apple: false\n  pear: true\n  mango: set this to true or false\n")
	keys, e := RecordPendingBuilds(t.Context(), dir, "Ignored build scripts: apple, pear, kiwi")
	must(t, e)
	same(t, keys, []string{"mango", "kiwi"})
	before, e := os.ReadFile(path)
	must(t, e)
	same(t, ApproveBuilds(t.Context(), dir, []string{"mango", "apple"}), ErrStale)
	must(t, ApproveBuilds(t.Context(), dir, nil))
	after, e := os.ReadFile(path)
	must(t, e)
	same(t, after, before)
}
func TestPluginPolicy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, policyName)
	for _, raw := range []string{"allowBuilds: [a]", "allowBuilds:\n  extra: &box true\n  apple: *box", "allowBuilds: {x: true, x: false}"} {
		put(t, path, raw)
		_, e := RecordPendingBuilds(t.Context(), dir, fixture(t).Block)
		same(t, e, ErrPolicy)
		after, e := os.ReadFile(path)
		must(t, e)
		same(t, string(after), raw)
	}
}
func TestPluginSafety(t *testing.T) {
	_, e := NormalizeRegistry("https://example.org/?data=invalid")
	same(t, e, ErrRegistry)
	same(t, BlockedBuildNames("Ignored build scripts: *, mystery?, apple"), []string{"apple"})
	root, reader := orchard(t)
	out, e := ExpandPluginReferences(t.Context(), root, []Fields{notice(fixture(t).Mention)}, reader)
	must(t, e)
	body, _ := decodeNotice(t, out[1])
	if strings.Contains(body, root) {
		t.Fatal("absolute directory exposed")
	}
}
