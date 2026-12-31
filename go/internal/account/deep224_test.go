package account

import (
	"testing"
)

func TestDeep224Fields(t *testing.T) {
	p, ok := parseProfile([]byte(`{"email":"last","mobile":"first","mobile_number":"next","id_profile":{"name":null}}`))
	if !ok || p.Contact == nil || *p.Contact != "first" || p.Name != nil {
		t.Fatal("按优先级显示")
	}
	p, ok = parseProfile([]byte(`{"email":"","mobile_number":"next"}`))
	if !ok || p.Contact == nil || *p.Contact != "next" {
		t.Fatal("备用联系人")
	}
	for _, v := range []string{`{}`, `{"email":"","mobile":null}`, `{"email":"","id_profile":{}}`} {
		if _, ok := parseProfile([]byte(v)); ok {
			t.Fatal("缺字段与空内容不同")
		}
	}
}
