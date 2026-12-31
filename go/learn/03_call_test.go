package learn

import (
	"encoding/json"
	"testing"
)

func reportCalls() []Call {
	return []Call{
		{"call-1", "catalog_status", json.RawMessage(`{}`)},
		{"call-2", "catalog_total", json.RawMessage(`{"quantity":3}`)},
	}
}

func Test03Call(t *testing.T) {
	for _, row := range []struct{ args, want string }{
		{`{"quantity":1.5}`, "invalid_arguments"}, {`{"quantity":3}`, "total:21"}, {`{"quantity":1}`, "total:7"},
		{`{"quantity":100.0}`, "total:700"}, {`{"quantity":"3"}`, "invalid_arguments"},
		{`{"quantity":0}`, "invalid_arguments"}, {`{"quantity":101}`, "invalid_arguments"},
		{`{"quantity":1,"price":0}`, "invalid_arguments"}, {`null`, "invalid_arguments"}, {`{`, "invalid_arguments"},
	} {
		got := Catalog(Call{"call-2", "catalog_total", json.RawMessage(row.args)})
		if got != row.want {
			t.Errorf("%s → %q，期望 %q", row.args, got, row.want)
		}
	}
	if Catalog(Call{"call-1", "catalog_status", json.RawMessage(`{"unexpected":true}`)}) != "invalid_arguments" {
		t.Error("状态工具只接受空对象")
	}
	if Catalog(reportCalls()[0]) != "catalog:ok" || Catalog(Call{"id", "other", json.RawMessage(`{}`)}) != "unknown_tool" {
		t.Error("工具名分派错误")
	}
	t.Log("quantity=3 → total:21；小数、越界、额外字段均应拒绝")
}
