package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type compatibilityCases struct {
	Range               [][]any
	Platform            [][]any
	InvalidKeys, Stable []string
}

func compatInput(t *testing.T) compatibilityCases {
	t.Helper()
	data, e := os.ReadFile("../../../tests/fixtures/compatibility.json")
	must(t, e)
	var f compatibilityCases
	must(t, json.Unmarshal(data, &f))
	return f
}
func TestPluginProfilePlatform(t *testing.T) {
	must(t, (HostPlatform{"linux", false}).Check(nil))
	for _, v := range compatInput(t).Platform {
		host := HostPlatform{text(v[0]), v[2] == true}
		e := host.Check(v[1])
		want := map[string]error{"ok": nil, "unsupported": ErrPlatform, "invalid": ErrManifest}
		same(t, e, want[text(v[3])])
	}
}
func TestPluginProfileRange(t *testing.T) {
	f := compatInput(t)
	for i, v := range f.Range {
		if Satisfies(text(v[0]), text(v[1])) != v[2] {
			t.Fatalf("version comparison %d", i)
		}
	}
	for _, key := range f.Stable {
		same(t, ValidExemption(key, RuntimeVersion), true)
	}
	for _, key := range f.InvalidKeys {
		same(t, ValidExemption(key, RuntimeVersion), false)
	}
}
func TestPluginProfileRequirements(t *testing.T) {
	item := Fields{"name": "fruit", "version": "1.2.0", "peerDependencies": Fields{"@deepseek-ai/dsh": "workspace:*", "@deepseek-ai/dsh-tools": "^3", "other": "9"}}
	r, e := EvaluateCompatibility(item, nil, RuntimeVersion)
	must(t, e)
	same(t, r, &Compatibility{"fruit", "1.2.0", RuntimeVersion, map[string]string{"@deepseek-ai/dsh-tools": "^3"}, false})
	r, e = EvaluateCompatibility(item, map[string][]string{"fruit@1.2.0": {RuntimeVersion}}, RuntimeVersion)
	must(t, e)
	same(t, r.Exempted, true)
	item["engines"] = Fields{"dsh": "^0.2.0"}
	r, e = EvaluateCompatibility(item, nil, RuntimeVersion)
	must(t, e)
	if r != nil {
		t.Fatal("engines must take priority")
	}
	item["engines"] = Fields{"dsh": ">=4.0.0"}
	r, e = EvaluateCompatibility(item, nil, RuntimeVersion)
	must(t, e)
	same(t, r.Requirements, map[string]string{"engines.dsh": ">=4.0.0"})
	for _, bad := range []Fields{{"engines": Fields{"dsh": true}}, {"peerDependencies": Fields{"other": false}}, {"engines": Fields{"dsh": "6"}}} {
		_, e = EvaluateCompatibility(bad, nil, RuntimeVersion)
		same(t, e, ErrManifest)
	}
}
func TestPluginProfileExempt(t *testing.T) {
	dir := t.TempDir()
	key := "@shop/fruit@1.0.0"
	set := func(v string, on, accept bool) error {
		return SetVersionExemption(t.Context(), dir, key, v, on, accept)
	}
	same(t, set(RuntimeVersion, true, false), ErrExemption)
	same(t, set("9.0.0", true, true), ErrExemption)
	same(t, ReadCompatibility(dir), CompatibilityFileState{map[string][]string{}, []string{}, true})
	for range 2 {
		must(t, set(RuntimeVersion, true, true))
	}
	same(t, ReadCompatibility(dir).Exemptions, map[string][]string{key: {RuntimeVersion}})
	put(t, filepath.Join(dir, CompatibilityFile), `{"@shop/fruit@1.0.0":["0.2.3-alpha.3","2.0.0"]}`)
	must(t, set("2.0.0", false, false))
	same(t, ReadCompatibility(dir).Exemptions, map[string][]string{key: {RuntimeVersion}})
	must(t, set(RuntimeVersion, false, false))
	same(t, len(ReadCompatibility(dir).Exemptions), 0)
}
func TestPluginProfileRecords(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, CompatibilityFile)
	mixed := `{"fruit@1.2.0":["0.2.3-alpha.3"],"ignored":["0.2.3-alpha.3"],"stock@1.0.0":["1"]}`
	put(t, file, mixed)
	r := ReadCompatibility(dir)
	same(t, len(r.Warnings), 2)
	same(t, r.Exemptions, map[string][]string{"fruit@1.2.0": {RuntimeVersion}})
	for _, v := range []string{mixed, "[", "null", "[]"} {
		put(t, file, v)
		same(t, ReadCompatibility(dir).Rewritable, false)
		same(t, SetVersionExemption(t.Context(), dir, "fruit@1.2.0", RuntimeVersion, false, false), ErrExemption)
		after, e := os.ReadFile(file)
		must(t, e)
		same(t, string(after), v)
	}
}
func TestRangeMatrix(t *testing.T) {
	file := os.Getenv("DSH_TEST_RANGE_MATRIX")
	if file == "" {
		t.Skip("the shared contract generates the cross-language cases")
	}
	raw, e := optionalFile(file, 2<<20)
	must(t, e)
	var cases [][]any
	must(t, json.Unmarshal(raw, &cases))
	same(t, len(cases), 9720)
	for i, r := range cases {
		if len(r) != 3 || Satisfies(text(r[0]), text(r[1])) != r[2] {
			t.Fatalf("version range case %d", i)
		}
	}
}
