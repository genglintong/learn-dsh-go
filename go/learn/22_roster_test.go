package learn

import (
	"slices"
	"testing"
)

func sampleRoster() Roster {
	return Roster{RootID: "desk", Limit: 1, Catalog: []Member{{ID: "p1", Name: "price", Label: "check price", CreatedAt: 9}}, Live: map[string]bool{"p1": true}}
}

func Test22Lease(t *testing.T) {
	r := sampleRoster()
	busy := r.Inspect(true)
	if busy.Available() || busy.Running != 1 {
		t.Fatal("price 正在执行，唯一的名额已占用")
	}
	delete(r.Live, "p1")
	free := r.Inspect(true)
	if !free.Available() || free.Running != 0 {
		t.Fatalf("price 已结束，应该有空位，实际占用 %d/%d", free.Running, free.Limit)
	}
	if !slices.Equal(free.Lines, []string{"lead [running] — root agent", "price [inactive] — check price"}) {
		t.Fatalf("归还名额仍应能找到 price，得到 %v", free.Lines)
	}
	t.Logf("结算前 %d/%d，结算后 %d/%d，目录保留 %d 个孩子", busy.Running, busy.Limit, free.Running, free.Limit, len(r.Catalog))
}

func Test22Draining(t *testing.T) {
	r := sampleRoster()
	r.Live["p1"] = false
	got := r.Inspect(false)
	want := "Subagent capacity: running=1, limit=1\nlead [inactive] — root agent\nprice [inactive] — check price"
	if got.String() != want || got.Available() {
		t.Fatalf("回合停下，名额尚未归还。得到 %s", got)
	}
}

func Test22Order(t *testing.T) {
	r := sampleRoster()
	r.Catalog = append(r.Catalog, Member{ID: "a2", Name: "audit"})
	r.Live = map[string]bool{"a2": true}
	want := []string{"lead [inactive] — root agent", "price [inactive] — check price", "audit [running]"}
	if got := r.Inspect(false).Lines; !slices.Equal(got, want) {
		t.Fatalf("应按登记顺序显示，得到 %v", got)
	}
	if got := (Roster{Limit: 1}).Inspect(true); !got.Available() || got.Running != 0 {
		t.Fatal("根会话不占子名额")
	}
}
