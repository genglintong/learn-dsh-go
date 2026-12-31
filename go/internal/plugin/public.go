package plugin

import (
	"context"
	"encoding/json"
	"strings"
)

func ValidReferenceSource(source Fields) bool {
	if source["kind"] != "plugin-reference" || source["form"] != "recall" || source["version"] != float64(1) {
		return false
	}
	refs, ok := source["packages"].([]any)
	if !ok || len(refs) == 0 || len(refs) > MaxReferences {
		return false
	}
	seen := map[string]bool{}
	for _, raw := range refs {
		ref := object(raw)
		name := text(ref["packageName"])
		if _, ok := ref["label"].(string); !ok || !packageName.MatchString(name) || seen[name] {
			return false
		}
		seen[name] = true
	}
	return true
}
func fieldRows(v any) ([]Fields, error) {
	raw, e := json.Marshal(v)
	if e != nil {
		return nil, ErrManifest
	}
	var list []Fields
	if json.Unmarshal(raw, &list) != nil {
		return nil, ErrManifest
	}
	return list, nil
}

func (m *Manager) ReferenceReader() ReferenceReader {
	return ReferenceReader{
		Bundles: func(ctx context.Context, names []string) ([]Fields, error) {
			m.mu.RLock()
			defer m.mu.RUnlock()
			if m.closed {
				return nil, ErrUnavailable
			}
			result := []BundleRecord{}
			for _, name := range names {
				if e := ctx.Err(); e != nil {
					return nil, e
				}
				rows, e := m.listing(name)
				if e != nil {
					return nil, e
				}
				for _, b := range rows {
					result = append(result, publicBundle(b))
				}
			}
			return fieldRows(result)
		},
		Inventory: func(ctx context.Context) ([]Fields, error) {
			if e := ctx.Err(); e != nil {
				return nil, e
			}
			m.mu.RLock()
			defer m.mu.RUnlock()
			if m.closed {
				return nil, ErrUnavailable
			}
			return fieldRows(publicEntries(m.live))
		},
		Directory: func(name string) string {
			p, e := m.resolve(name)
			if e != nil {
				return ""
			}
			return p.dir
		},
	}
}

func SafeEntryID(id string) bool {
	if id == "" || len(id) > 256 || strings.ContainsAny(id, "/\\\r\n\t@") {
		return false
	}
	for _, r := range id {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_.:-", r) {
			continue
		}
		return false
	}
	return true
}
func publicEntries(items []LiveEntry) []LiveEntry {
	out := make([]LiveEntry, 0, len(items))
	for _, entry := range items {
		if !SafeEntryID(entry.EntryID) || entry.PatchID != "" && !SafeEntryID(entry.PatchID) {
			continue
		}
		entry.ModuleName = publicModule(entry.ModuleName)
		out = append(out, entry)
	}
	return out
}
func publicBundle(b BundleRecord) BundleRecord {
	b.Source = ""
	b.Description = ""
	b.Directory = ""
	if !exactVersion(b.Version) {
		b.Version = ""
	}
	rows := make([]BundleRow, 0, len(b.Rows))
	for _, r := range b.Rows {
		if !SafeEntryID(r.RowID) {
			continue
		}
		if !SafeEntryID(r.EntryID) {
			r.EntryID = ""
		}
		r.ModuleName = publicModule(r.ModuleName)
		rows = append(rows, r)
	}
	b.Rows = rows
	visible := []string{}
	for _, id := range b.Overrides {
		if SafeEntryID(id) {
			visible = append(visible, id)
		}
	}
	b.Overrides = visible
	return b
}
