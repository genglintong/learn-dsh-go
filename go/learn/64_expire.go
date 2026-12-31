package learn

// The caller collected file facts without following links.
type SavedEntry struct {
	Name             string
	Regular, Managed bool
	Modified         int64
}

func ExpiredFiles(trusted bool, cutoff int64, entries []SavedEntry) []string {
	if !trusted {
		return nil
	}
	var expired []string
	for _, e := range entries {
		if e.Regular && e.Managed && e.Modified < cutoff {
			expired = append(expired, e.Name)
		}
	}
	return expired
}
