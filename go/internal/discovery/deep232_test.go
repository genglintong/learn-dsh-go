package discovery

import (
	"testing"
)

func TestDeep232Duplicates(t *testing.T) {
	data := []byte(`{"data":[null,{"id":"A"},{"id":"A","api_capabilities":{"anthropic_messages":{}}},{"id":7},{"id":"B","name":"B2","api_capabilities":{"anthropic_messages":{}}}]}`)
	list, e := Parse(data)
	if e != nil || list == nil || list.Skipped != 3 || len(list.Entries) != 2 {
		t.Fatal("重复记录计数")
	}
	if list.Entries[0].ID != "A" || list.Entries[0].Usable || list.Entries[1].Name != "B2" || !list.Entries[1].Usable {
		t.Fatal("首条记录不能被第二条覆盖")
	}
	for _, raw := range []string{`[]`, `{"data":[{}]}`, `{"data":[]}`} {
		if _, e := Parse([]byte(raw)); e != ErrInvalid {
			t.Fatal("整表没有有效条目")
		}
	}
}
