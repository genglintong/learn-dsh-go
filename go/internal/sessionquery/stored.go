package sessionquery

import "context"

// Stored reads only committed files. No index or live session is opened.
// The physical path deliberately stays out of the query wire format.
func Stored(ctx context.Context, root, compression, id string) (*Snapshot, error) {
	if root == "" || id == "" || (compression != "none" && compression != "zstd") {
		return nil, Failure("INVALID_CONFIG")
	}
	source := Service{config: Config{Root: root, Compression: compression}}
	corpus, err := source.read(ctx, id, nil)
	if err != nil {
		return nil, err
	}
	item := corpus[id]
	if item == nil {
		return nil, nil
	}
	if item.Err != nil {
		return nil, item.Err
	}
	return item, nil
}

// Committed excludes synthetic recovery events from the portable log.
func (s *Snapshot) Committed() []Object { return s.Events[:s.committed:s.committed] }

func (s *Snapshot) Location() string { return s.path }

// StoredTree takes a lineage snapshot without retaining the other sessions'
// message bodies while the consumer streams individual logs.
func StoredTree(ctx context.Context, root, compression, id string) ([]Object, error) {
	source := Service{config: Config{Root: root, Compression: compression}}
	all, err := source.read(ctx, "", nil)
	if err != nil {
		return nil, err
	}
	trace, err := all.trace(id)
	if err != nil {
		return nil, err
	}
	children, _ := trace["descendants"].([]Object)
	return children, nil
}
