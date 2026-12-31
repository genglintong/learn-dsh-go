package projection

import (
	"testing"
)

func TestDeep196Old(t *testing.T) {
	v := lesson(t)
	c := create(t, t.TempDir())
	save(t, c, v)
	h := v.Header
	if c.Predecessor(h) != nil {
		t.Fatal("当前格式走普通查询")
	}
	h.Version--
	if c.Predecessor(h) != nil {
		t.Fatal("不能向未来版本借标题")
	}
	h.Version += 2
	expect(t, c.Predecessor(h), 0, map[string]any{"title": "basket"})
	h.Created++
	if c.Predecessor(h) != nil {
		t.Fatal("拒绝其他会话的标题")
	}
}
