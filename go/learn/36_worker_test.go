package learn

import "testing"

func Test36TwoWriters(t *testing.T) {
	p := "price.go"
	lead := FileDesk{Versions: map[string]int{p: 1}, Seen: ReadSet{}, CanWrite: true}
	lead.Observe(p)
	child := lead.NewWorker(true)
	if got := child.EditVersion(p); got != "FS_NOT_OBSERVED" {
		t.Fatalf("不能借用上级的读取记录，得到 %q", got)
	}
	child.Observe(p)
	if code := child.EditVersion(p); code != "" || lead.Versions[p] != 2 || child.Seen[p] != 2 {
		t.Errorf("写入后应该只刷新自己的记录，得到 %q", code)
	}
	if got := lead.EditVersion(p); got != "FS_STALE_VERSION" {
		t.Errorf("上级还只读过版本 1，得到 %q", got)
	}
	if lead.NewWorker(true).Seen[p] != 0 {
		t.Error("冷启动不能继承别人的已读记录")
	}
}

func Test36Authority(t *testing.T) {
	p := "price.go"
	lead := FileDesk{Versions: map[string]int{p: 1}, Seen: ReadSet{}, CanWrite: true}
	for _, allow := range []bool{false, true} {
		child := lead.NewWorker(allow)
		child.Observe(p)
		if allow {
			lead.CanWrite = false
		}
		if got := child.EditVersion(p); got != "FS_PERMISSION_DENIED" || lead.Versions[p] != 1 {
			t.Fatal("工具关闭或上级已撤权时不能写入")
		}
	}
}
