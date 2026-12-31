package sessionquery

import (
	"context"
	"testing"
)

func TestDeep127Mirror(t *testing.T) {
	ctx := context.Background()
	idx, err := openIndex(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer idx.Close()
	observe := func(live, persisted bool, rev string) *Snapshot {
		return &Snapshot{Live: live, Persisted: persisted, Header: Object{"id": "s"}, Revision: rev, Fold: &Projection{Documents: []Object{{"text": "apple", "seq": 0}}}}
	}
	check := func(c Corpus, disk, memory int) {
		t.Helper()
		if err := idx.reconcile(ctx, c); err != nil {
			t.Fatal(err)
		}
		var d, m int
		if err := idx.db.QueryRow("SELECT (SELECT count(*) FROM docs),(SELECT count(*) FROM resident)").Scan(&d, &m); err != nil || d != disk || m != memory {
			t.Fatalf("disk %d resident %d %v", d, m, err)
		}
	}
	check(Corpus{"s": observe(false, true, "1")}, 1, 0)
	v := idx.epoch
	check(Corpus{"s": observe(false, true, "1")}, 1, 0)
	if idx.epoch != v {
		t.Fatal("read-only reconciliation moved the cursor")
	}
	check(Corpus{"s": observe(true, true, "2")}, 1, 1)
	if idx.epoch == v {
		t.Fatal("new observation needs a new version")
	}
	v = idx.epoch
	if err := idx.reconcile(ctx, Corpus{"s": {Persisted: true, Revision: "3", Err: corrupt}}); err == nil || idx.epoch != v {
		t.Fatal("failure must roll back")
	}
	check(Corpus{"s": observe(true, false, "2")}, 0, 1)
	check(Corpus{}, 0, 0)
}
