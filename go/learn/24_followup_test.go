package learn

import (
	"errors"
	"testing"
)

func Test24Live(t *testing.T) {
	r := sampleRoster()
	for _, busy := range []bool{true, false} {
		r.Live["p1"] = busy
		route, err := r.RouteFollowup("price", func(string) (StoredChild, error) {
			t.Fatal("仍有执行者，不能抢写锁")
			return StoredChild{}, nil
		})
		if err != nil || route != (DeliveryPlan{ID: "p1"}) {
			t.Fatalf("已有进程拥有 p1，得到 %+v, %v", route, err)
		}
	}
}

func Test24Resume(t *testing.T) {
	r := sampleRoster()
	r.Live = nil
	calls := 0
	read := func(id string) (StoredChild, error) {
		calls++
		if id != "p1" {
			t.Fatal("读盘只接受目录里记录的 ID")
		}
		return StoredChild{ID: id, Parent: "desk", CreatedAt: 9, Mode: "continuable", Provider: "spawn"}, nil
	}
	got, err := r.RouteFollowup("price", read)
	if err != nil || got != (DeliveryPlan{ID: "p1", Resume: true}) || calls != 1 {
		t.Fatalf("需要恢复 p1 一次，得到 %+v，读取 %d 次，%v", got, calls, err)
	}
	if len(r.Catalog) != 1 {
		t.Fatal("继续对话不能新增目录项")
	}
	t.Logf("price → %s，打开旧档 %t", got.ID, got.Resume)
}

func Test24ChangedGeneration(t *testing.T) {
	r := sampleRoster()
	r.Live = nil
	for _, change := range []func(*StoredChild){
		func(h *StoredChild) { h.CreatedAt++ }, func(h *StoredChild) { h.Parent = "other" }, func(h *StoredChild) { h.ID = "other" },
		func(h *StoredChild) { h.Mode = "one-shot" }, func(h *StoredChild) { h.Provider = "remote" },
	} {
		h := StoredChild{ID: "p1", Parent: "desk", CreatedAt: 9, Mode: "continuable", Provider: "spawn"}
		change(&h)
		plan, err := r.RouteFollowup("price", func(string) (StoredChild, error) { return h, nil })
		if !errors.Is(err, ErrNoMember) || plan.ID != "" {
			t.Fatal("档案与目录冲突时必须拒绝续接")
		}
	}
}

func Test24NoGuess(t *testing.T) {
	r := sampleRoster()
	r.Live = map[string]bool{"stock": true}
	for input, want := range map[string]error{"price": ErrNoSeat, "guess": ErrNoMember, "lead": ErrNoAuthority} {
		_, err := r.RouteFollowup(input, func(string) (StoredChild, error) {
			t.Fatal("未经准入不应访问存储")
			return StoredChild{}, nil
		})
		if !errors.Is(err, want) {
			t.Fatalf("%s 得到 %v，希望 %v", input, err, want)
		}
	}
}
