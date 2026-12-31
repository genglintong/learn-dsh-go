package plugin

import "path/filepath"

// BundleFiles performs the manager's normal resolution and checks without
// opening the editor. A default dump must not even parse the user patch.
func BundleFiles(dir, name, anchor string) ([]string, error) {
	dir, e := filepath.EvalSymlinks(dir)
	if e != nil {
		return nil, ErrManifest
	}
	m := Manager{opts: ProfileOptions{Dir: dir, Anchor: anchor, Host: Platform()}}
	item, e := m.resolve(name)
	if e != nil {
		return nil, e
	}
	if e = m.readiness(item, ReadCompatibility(dir).Exemptions); e != nil {
		return nil, e
	}
	names, e := patchNames(item.info)
	if e != nil {
		return nil, e
	}
	for i, rel := range names {
		if !localFile(item.dir, rel) {
			return nil, ErrManifest
		}
		names[i] = filepath.Join(item.dir, rel)
	}
	return names, nil
}
