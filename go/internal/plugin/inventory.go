package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"dsh-lesson/internal/hmr"
	"dsh-lesson/internal/profile"
)

type ProfileOptions struct {
	Packages     *PackageOptions
	Dir          string
	Anchor       string
	OwnerEntryID string
	Host         HostPlatform
	Report       func(Operation)
	Reconcile    ReconcileFunc
	Remove       func(context.Context, string) error
}
type LiveEntry struct {
	EntryID        string `json:"entryId"`
	ModuleName     string `json:"moduleName"`
	Enabled        bool   `json:"enabled"`
	FiberPhase     string `json:"fiberPhase"`
	PatchID        string `json:"patchId,omitempty"`
	ReadOnlyReason string `json:"readOnlyReason,omitempty"`
	ID             string `json:"-"`
	Parent         string `json:"-"`
}
type Manager struct {
	serial   hmr.Queue
	hot      *liveProfile
	packages *packageState
	opts     ProfileOptions
	mu       sync.RWMutex
	live     []LiveEntry
	started  []string
	guards   map[string]bool
	closed   bool
}
type BundleRow struct {
	RowID      string `json:"rowId"`
	ModuleName string `json:"moduleName"`
	EntryID    string `json:"entryId,omitempty"`
}
type Fault struct {
	Code string `json:"code"`
}
type BundleRecord struct {
	Name            string      `json:"name"`
	Version         string      `json:"version,omitempty"`
	Availability    string      `json:"availability"`
	Enabled         bool        `json:"enabled"`
	Installed       bool        `json:"installed"`
	Removable       bool        `json:"removable"`
	Official        bool        `json:"official"`
	Optional        bool        `json:"optional"`
	ListedByDefault *bool       `json:"listedByDefault,omitempty"`
	Update          string      `json:"update,omitempty"`
	ReadOnlyReason  string      `json:"readOnlyReason,omitempty"`
	Rows            []BundleRow `json:"rows"`
	Overrides       []string    `json:"overrides"`
	Error           *Fault      `json:"error,omitempty"`
	Source          string      `json:"-"`
	Description     string      `json:"-"`
	Directory       string      `json:"-"`
}

func (b BundleRecord) updateInput() Fields {
	result := Fields{"name": b.Name, "version": b.Version, "availability": b.Availability, "installed": b.Installed, "official": b.Official}
	if b.Source != "" {
		result["source"] = b.Source
	}
	if b.ReadOnlyReason != "" {
		result["readOnlyReason"] = b.ReadOnlyReason
	}
	return result
}

type manifestView struct {
	data                   Fields
	selected, dependencies []string
}

func loadManifest(path string) (manifestView, error) {
	var out manifestView
	raw, e := optionalFile(path, 4<<20)
	if e != nil || json.Unmarshal(raw, &out.data) != nil || out.data == nil {
		return out, ErrManifest
	}
	opts := out.data
	for _, field := range []string{"dsh", "profile"} {
		if _, exists := opts[field]; !exists {
			break
		}
		opts = object(opts[field])
		if opts == nil {
			return out, ErrManifest
		}
	}
	if v, exists := object(object(out.data["dsh"])["profile"])["bundles"]; exists {
		items, ok := v.([]any)
		if !ok {
			return out, ErrManifest
		}
		for _, value := range items {
			if !packageName.MatchString(text(value)) {
				return out, ErrManifest
			}
			out.selected = append(out.selected, text(value))
		}
	}
	if _, exists := out.data["dependencies"]; !exists {
		return out, nil
	}
	// Preserve original dependency order. Iterating a Go map would make the
	// displayed bundle sequence differ between reloads.
	var doc map[string]json.RawMessage
	if json.Unmarshal(raw, &doc) != nil {
		return out, ErrManifest
	}
	d := json.NewDecoder(bytes.NewReader(doc["dependencies"]))
	if token, e := d.Token(); e != nil || token != json.Delim('{') {
		return out, ErrManifest
	}
	for d.More() {
		name, e := d.Token()
		var value any
		if e != nil || d.Decode(&value) != nil || !packageName.MatchString(text(name)) || slices.Contains(out.dependencies, text(name)) {
			return out, ErrManifest
		}
		if _, ok := value.(string); !ok {
			return out, ErrManifest
		}
		out.dependencies = append(out.dependencies, text(name))
	}
	return out, nil
}
func (v *manifestView) setSelection(names []string) {
	dsh := object(v.data["dsh"])
	if dsh == nil {
		dsh = Fields{}
		v.data["dsh"] = dsh
	}
	config := object(dsh["profile"])
	if config == nil {
		config = Fields{}
		dsh["profile"] = config
	}
	v.selected = append([]string{}, names...)
	config["bundles"] = v.selected
}
func Platform() HostPlatform {
	n := runtime.GOOS
	if n == "windows" {
		n = "win32"
	} else if n == "solaris" {
		n = "sunos"
	}
	wsl := false
	if n == "linux" {
		wsl = os.Getenv("WSL_DISTRO_NAME") != "" || os.Getenv("WSL_INTEROP") != ""
		if !wsl {
			release, _ := os.ReadFile("/proc/sys/kernel/osrelease")
			wsl = strings.Contains(strings.ToLower(string(release)), "microsoft")
		}
	}
	return HostPlatform{n, wsl}
}
func (m *Manager) userFile(name string) string     { return filepath.Join(m.opts.Dir, name) }
func (m *Manager) manifest() (manifestView, error) { return loadManifest(m.userFile("package.json")) }
func (m *Manager) patch() ([]byte, []Fields, error) {
	v, e := optionalFile(m.userFile(profile.PatchFile), 4<<20)
	if e != nil {
		return nil, nil, e
	}
	if v == nil {
		v = []byte("[]\n")
	}
	rows, e := profile.PatchRows(v)
	return v, rows, e
}

type packageLayer struct {
	dir              string
	info, definition Fields
	patches          []Fields
}

func under(root, path string) bool {
	rel, e := filepath.Rel(root, path)
	return e == nil && rel != "." && filepath.IsLocal(rel)
}
func (m *Manager) resolve(name string) (item packageLayer, e error) {
	if !packageName.MatchString(name) || len(name) > 214 {
		return item, ErrSpec
	}
	roots, e := installationRoots(m.opts.Anchor)
	if e != nil {
		return item, e
	}
	roots = append(roots, bundleRoot{filepath.Join(m.opts.Dir, "node_modules"), m.opts.Dir})
	for _, root := range roots {
		link := filepath.Join(root.modules, filepath.FromSlash(name))
		location, err := filepath.EvalSymlinks(link)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !under(root.boundary, location) {
			return item, ErrManifest
		}
		metadata := filepath.Join(location, "package.json")
		if _, e := os.Lstat(metadata); os.IsNotExist(e) {
			continue
		}
		if !localFile(location, "package.json") {
			return item, ErrManifest
		}
		pkg, err := readManifest(metadata)
		if err != nil {
			return item, err
		}
		item.dir = location
		item.info = pkg
		item.definition = object(object(pkg["dsh"])["bundle"])
		if item.definition == nil || item.definition["patch"] == nil {
			return item, failure("not-bundle")
		}
		return item, nil
	}
	return item, ErrUnavailable
}
func (item *packageLayer) readPatches() error {
	names, e := patchNames(item.info)
	if e != nil {
		return e
	}
	var patches []Fields
	for _, name := range names {
		if !localFile(item.dir, name) {
			return ErrManifest
		}
		data, e := optionalFile(filepath.Join(item.dir, name), 4<<20)
		if e != nil || data == nil {
			return ErrManifest
		}
		list, e := profile.PatchRows(data)
		if e != nil {
			return e
		}
		patches = append(patches, list...)
	}
	item.patches = patches
	return nil
}
func (m *Manager) readiness(item packageLayer, rules map[string][]string) error {
	if value, present := item.definition["platforms"]; present && value == nil {
		return ErrManifest
	}
	if err := m.opts.Host.Check(item.definition["platforms"]); err != nil {
		return err
	}
	issue, e := EvaluateCompatibility(item.info, rules, RuntimeVersion)
	if e != nil {
		return e
	}
	if issue != nil && !issue.Exempted {
		return ErrIncompatible
	}
	return nil
}

type profileSnapshot struct {
	selected, started []string
	base, rows        []Fields
	patch             []byte
}

func (m *Manager) snapshot() (profileSnapshot, error) {
	var s profileSnapshot
	v, e := m.manifest()
	if e != nil {
		return s, e
	}
	s.selected = v.selected
	rules := ReadCompatibility(m.opts.Dir).Exemptions
	for _, name := range v.selected {
		item, e := m.resolve(name)
		// A broken optional layer must not prevent repair of other layers.
		if e != nil || m.readiness(item, rules) != nil || item.readPatches() != nil {
			continue
		}
		s.started = append(s.started, name)
		s.base = append(s.base, item.patches...)
	}
	raw, overlay, e := m.patch()
	if e != nil {
		return s, e
	}
	s.patch = raw
	entries, _ := profile.Compose(s.base, overlay)
	s.rows = profile.Flatten(entries)
	return s, nil
}

// Project only names and activation state. Host callbacks, if present,
// supply live entries. Arbitrary modules in a profile are never imported.
func ProjectEntries(rows []Fields) []LiveEntry {
	live := []LiveEntry{{EntryID: "include", ModuleName: "cordis:include", Enabled: true, FiberPhase: "active"}}
	for _, row := range rows {
		id, module := text(row["id"]), text(row["name"])
		if id == "" || module == "" {
			continue
		}
		enabled := row["disabled"] == nil || row["disabled"] == false
		phase := "inactive"
		if enabled {
			phase = "active"
		}
		live = append(live, LiveEntry{EntryID: "include:" + id, ID: id, Parent: "include", ModuleName: module, Enabled: enabled, FiberPhase: phase})
	}
	return live
}
func OpenManager(opts ProfileOptions) (*Manager, error) {
	if !filepath.IsAbs(opts.Dir) {
		return nil, ErrManifest
	}
	path, e := filepath.EvalSymlinks(opts.Dir)
	if e != nil {
		return nil, ErrManifest
	}
	opts.Dir = path
	if opts.Anchor != "" {
		if !filepath.IsAbs(opts.Anchor) {
			return nil, ErrManifest
		}
		opts.Anchor, e = filepath.EvalSymlinks(opts.Anchor)
		if e != nil {
			return nil, ErrManifest
		}
	}
	if opts.Host.Name == "" {
		opts.Host = Platform()
	}
	opts.Packages, e = setupPackageOptions(opts.Packages)
	if e != nil {
		return nil, e
	}
	m := &Manager{opts: opts, guards: map[string]bool{}}
	s, e := m.snapshot()
	if e != nil {
		return nil, e
	}
	m.started = s.started
	m.live = ProjectEntries(s.rows)
	for _, name := range m.started {
		item, e := m.resolve(name)
		if e == nil && item.readPatches() == nil && m.protects(item.patches) {
			m.guards[name] = true
		}
	}
	m.packages = newPackageState()
	return m, nil
}
func (m *Manager) Close() {
	m.packages.stop()
	_ = m.serial.Close(context.Background())
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	hot := m.hot
	m.hot = nil
	m.mu.Unlock()
	if hot != nil {
		hot.stop(context.Background())
	}
}

func AddressEntries(live []LiveEntry, rows []Fields, owner string) []LiveEntry {
	candidates := map[string][]Fields{}
	for _, r := range rows {
		if id := text(r["id"]); id != "" {
			candidates[id] = append(candidates[id], r)
		}
	}
	result := slices.Clone(live)
	for i, r := range result {
		row := candidates[r.ID]
		result[i].PatchID = ""
		result[i].ReadOnlyReason = ""
		switch {
		case slices.Contains(protectedModules, r.ModuleName) || r.EntryID == owner && owner != "":
			result[i].ReadOnlyReason = "management-required"
		case len(row) != 1 || r.Parent != "include" || row[0]["name"] != r.ModuleName:
			result[i].ReadOnlyReason = "unaddressable"
		default:
			result[i].PatchID = r.ID
		}
	}
	return result
}
func (m *Manager) ListPlugins() ([]LiveEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.closed {
		return nil, ErrUnavailable
	}
	s, e := m.snapshot()
	if e != nil {
		return nil, e
	}
	return AddressEntries(m.live, s.rows, m.opts.OwnerEntryID), nil
}

func (m *Manager) protects(patches []Fields) bool {
	entries, _ := profile.Compose(patches)
	for _, r := range profile.Flatten(entries) {
		if slices.Contains(protectedModules, text(r["name"])) || "include:"+text(r["id"]) == m.opts.OwnerEntryID {
			return true
		}
	}
	return false
}
func DeclaredRows(patches []Fields, live []LiveEntry) ([]BundleRow, []string) {
	inserted := []Fields{}
	for _, p := range patches {
		if _, has := p["insert"]; has {
			inserted = append(inserted, p)
		}
	}
	rows := []BundleRow{}
	known := map[string]bool{}
	ids := map[string]string{}
	for _, r := range live {
		ids[r.ID] = r.EntryID
	}
	entries, _ := profile.Compose(inserted)
	for _, r := range profile.Flatten(entries) {
		name, id := text(r["name"]), text(r["id"])
		if name == "" || id == "" || r["group"] == true {
			continue
		}
		rows = append(rows, BundleRow{id, name, ids[id]})
		known[id] = true
	}
	overrides := []string{}
	for _, p := range patches {
		id := text(p["id"])
		if _, insert := p["insert"]; !insert && id != "" && !known[id] {
			overrides = append(overrides, id)
			known[id] = true
		}
	}
	return rows, overrides
}
