package plugin

import (
	"errors"
	"slices"
	"strings"
)

func CatalogNames(lists ...[]string) []string {
	seen := map[string]bool{}
	names := []string{}
	for _, list := range lists {
		for _, name := range list {
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	return names
}
func (m *Manager) listing(only string) ([]BundleRecord, error) {
	v, e := m.manifest()
	if e != nil {
		return nil, e
	}
	install := manifestView{}
	if m.opts.Anchor != "" {
		install, e = loadManifest(m.opts.Anchor)
		if e != nil {
			return nil, e
		}
	}
	rules := ReadCompatibility(m.opts.Dir).Exemptions
	records := []BundleRecord{}
	for _, name := range CatalogNames(v.selected, v.dependencies, install.dependencies, onDemandBundles) {
		if only != "" && name != only {
			continue
		}
		enabled, installed := slices.Contains(v.selected, name), slices.Contains(v.dependencies, name)
		shipped, optional, offered := slices.Contains(install.dependencies, name), slices.Contains(optionalBundles, name), slices.Contains(onDemandBundles, name)
		b := BundleRecord{Name: name, Enabled: enabled, Installed: installed, Availability: "missing", Optional: optional, Official: optional || offered,
			Removable: !shipped && (installed || enabled), Rows: []BundleRow{}, Overrides: []string{}}
		if offered && !installed && !shipped {
			if enabled {
				b.Error = &Fault{"not-bundle"}
			}
			records = append(records, b)
			continue
		}
		item, err := m.resolve(name)
		if item.dir != "" {
			b.Availability = "profile"
			if shipped {
				b.Availability = "installation"
			}
			b.Directory = item.dir
		}
		if installed && !shipped {
			b.Source = DependencySpec(name, text(object(v.data["dependencies"])[name]), m.opts.Dir, text(item.info["name"]))
		}
		if err != nil && errorCode(err) == "not-bundle" && !enabled && !offered {
			continue
		}
		protected := m.guards[name]
		if err == nil {
			b.Version = text(item.info["version"])
			b.Description = text(item.info["description"])
			if value, ok := item.definition["listedByDefault"].(bool); ok {
				b.ListedByDefault = &value
			}
			readiness := m.readiness(item, rules)
			err = item.readPatches()
			if err == nil {
				protected = protected || m.protects(item.patches)
				if readiness == nil || errors.Is(readiness, ErrPlatform) {
					b.Rows, b.Overrides = DeclaredRows(item.patches, m.live)
				}
				err = readiness
			}
			if errors.Is(err, ErrPlatform) {
				hidden := false
				b.ListedByDefault = &hidden
			}
		}
		if protected {
			b.ReadOnlyReason = "management-required"
			b.Removable = false
		}
		if err != nil {
			if !enabled && !installed && !optional && !offered {
				continue
			}
			b.Error = &Fault{errorCode(err)}
		}
		if p, e := PlanUpdate(b.updateInput(), name); e == nil {
			b.Update = p.Kind
		}
		records = append(records, b)
	}
	return records, nil
}

func (m *Manager) ListBundles() ([]BundleRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.closed {
		return nil, ErrUnavailable
	}
	return m.listing("")
}

// Filesystem modules are represented by their kind, never their path. Do not
// serialize package metadata, raw configuration or remote source addresses.
func publicModule(name string) string {
	if packageName.MatchString(name) || strings.HasPrefix(name, "cordis:") && packageName.MatchString(strings.TrimPrefix(name, "cordis:")) {
		return name
	}
	return "local"
}
func (m *Manager) ListPublicBundles() ([]BundleRecord, error) {
	items, e := m.ListBundles()
	for i, b := range items {
		items[i] = publicBundle(b)
	}
	return items, e
}
func (m *Manager) ListPublicPlugins() ([]LiveEntry, error) {
	items, e := m.ListPlugins()
	return publicEntries(items), e
}
