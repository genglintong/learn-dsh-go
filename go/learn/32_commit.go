package learn

// FileReport preserves the order and multiplicity of effects. A path can
// appear more than once, so a map keyed by path cannot replace Done.
type FileReport struct {
	Done    []string
	Failed  string
	Skipped []string
	Err     error
}

// CommitFiles receives only a successful preview. For this small exercise,
// one publish either completes a single change or fails before writing it.
func CommitFiles(ready []PreparedFile, publish func(PreparedFile) error) FileReport {
	var r FileReport
	for i, change := range ready {
		if err := publish(change); err != nil {
			r.Failed, r.Err = change.Path, err
			for _, later := range ready[i+1:] {
				r.Skipped = append(r.Skipped, later.Path)
			}
			return r
		}
		r.Done = append(r.Done, change.Path)
	}
	return r
}
