package skills

import "testing"

func TestDeep51ParsePolicy(t *testing.T) {
	for _, p := range []struct {
		raw             string
		model, user, ok bool
	}{
		{"", true, true, true},
		{"disable-model-invocation: true\nuser-invocable: 0\n", false, false, true},
		{"disable-model-invocation: 'Off'\nuser-invocable: 'nO'\n", true, false, true},
		{"disable-model-invocation: yes\nuser-invocable: 1\n", false, true, true},
		{"user-invocable: maybe\n", false, false, false},
		{"user-invocable: null\n", false, false, false},
		{"disable-model-invocation: 2\n", false, false, false},
		{"modelInvocable: false\n", false, false, false},
	} {
		doc, ok := Parse("---\nname: price\ndescription: 'A --- B'\n" + p.raw + "---\n\n  first\n---\nsecond\n")
		if ok != p.ok || ok && (doc.Model != p.model || doc.User != p.user || doc.Description != "A --- B" || doc.Body != "first\n---\nsecond") {
			t.Fatalf("输入 %q，得到 %+v，ok=%t", p.raw, doc, ok)
		}
		t.Logf("策略 %q · 有效 %t · 模型 %t · 用户 %t", p.raw, ok, doc.Model, doc.User)
	}
	for _, bad := range []string{"missing", "---\nname: price\ndescription: d", "---\nname: Prices\ndescription: d\n---", "---\nname: a--b\ndescription: d\n---"} {
		if _, ok := Parse(bad); ok {
			t.Fatalf("错误接受 %q", bad)
		}
	}
}
