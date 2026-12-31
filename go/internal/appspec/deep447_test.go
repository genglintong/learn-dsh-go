package appspec

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestDeep447Rows(t *testing.T) {
	pkg := "@deepseek-ai/dsh-tool-present"
	rows := []Fields{{"id": "front", "name": pkg, "config": Fields{"maxFiles": 1, "local": "private-marker"}}, {"id": "back", "name": pkg, "disabled": true}}
	data, err := configs(Fields{"name": pkg, "limit": float64(1)}, rows)
	if err != nil {
		t.Fatal(err)
	}
	page, ok := data.(Fields)
	if !ok || page["total"] != 2 || page["nextOffset"] != 1 {
		t.Fatalf("第一页错误 %v", data)
	}
	for _, x := range []struct {
		id, state string
		declared  bool
	}{{"front", "schema", true}, {"back", "inactive", false}} {
		val, e := configs(Fields{"entry": "include:" + x.id}, rows)
		if e != nil {
			t.Fatal(e)
		}
		row := val.(Fields)
		_, has := row["schema"]
		encoded, _ := json.Marshal(row)
		if row["status"] != x.state || has != x.declared || bytes.Contains(encoded, []byte("private-marker")) {
			t.Fatal("返回声明不能泄露配置值")
		}
	}
	if _, e := configs(Fields{"entry": "include:front", "limit": float64(101)}, rows); e == nil {
		t.Fatal("精确查询也要校验参数")
	}
}
