package profile

import (
	"testing"
)

func TestDeep258Compose(t *testing.T) {
	seed := []Row{{"insert": []Row{{"id": "shop", "name": "policy", "config": Row{"price": "12", "label": "tea"}}, {"id": "tools", "group": true}}}}
	next := []Row{{"id": "shop", "config": Row{"price": "15"}}, {"id": "tools", "insert": []Row{{"id": "count"}}}, {"id": "count", "disabled": true}, {"id": "shop", "name": "else", "config": Row{}}, {"id": "missing"}}
	result, warnings := Compose(seed, next)
	if len(result) != 2 || warnings != 2 {
		t.Fatal("只警告两个无效目标")
	}
	if v := config(result[0]["config"]); len(v) != 1 || v["price"] != "15" {
		t.Fatal("按整份配置替换")
	}
	if got := rows(result[1]["config"]); len(got) != 1 || got[0]["disabled"] != true {
		t.Fatal("组中插入的目标也要能找到")
	}
	result[0]["name"] = "mutated"
	if rows(seed[0]["insert"])[0]["name"] != "policy" {
		t.Fatal("输入被修改")
	}
}
