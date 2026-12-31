package title

import "testing"

func TestDeep106Next(t *testing.T) {
	c := Default()
	var s State
	s.Observe(2, "working-directory", "cwd", true)
	s.Observe(4, "user", "\u200b", true)
	s.Observe(5, "user", "铅笔", false)
	if _, ok := s.Next(c); ok {
		t.Fatal("只恢复历史不能生成标题")
	}
	s.Observe(12, "user", "尺子", true)
	got, ok := s.Next(c)
	if !ok || got.Seq != 5 || got.Caption != "铅笔" || got.Live {
		t.Fatalf("应选历史首条且不重发，得到 %+v", got)
	}
	s.Observe(18, "user", "新题", true)
	if _, ok := s.Next(c); ok {
		t.Fatal("重复生成")
	}
	fresh := State{}
	c.Bytes = 1
	fresh.Observe(0, "user", "铅笔", true)
	got, ok = fresh.Next(c)
	if !ok || !got.Live || got.Caption != "" || got.Text != "铅笔" {
		t.Fatalf("本地标题留空，输入仍可用，得到 %+v", got)
	}
	fresh.Accept("user")
	fresh.Observe(2, "user", "A", true)
	if _, ok := fresh.Next(c); ok {
		t.Fatal("不能改写用户标题")
	}
}
