package profile

import (
	"strings"
	"testing"
)

func TestDeep262Reset(t *testing.T) {
	doc, _, err := documentOf([]byte("# keep me\n- id: a\n  config: {n: first}\n- id: a\n  disabled: true\n  config: {n: last}\n- id: b\n  config: {n: stable}\n"))
	require(t, err)
	inherited := Row{"n": "base"}
	doc.replace("a", "policy", inherited, inherited)
	raw, err := doc.render()
	require(t, err)
	_, list, err := documentOf(raw)
	require(t, err)
	if !strings.Contains(string(raw), "# keep me") || len(list) != 2 {
		t.Fatal("仅删除无意义的空行，保留说明")
	}
	if list[0]["disabled"] != true || list[0]["config"] != nil || config(list[1]["config"])["n"] != "stable" {
		t.Fatal("清除所有旧覆盖，保留其他字段")
	}
}
