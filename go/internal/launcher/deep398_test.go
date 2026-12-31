package launcher

import (
	"slices"
	"testing"
)

func TestDeep398Origins(t *testing.T) {
	price := Row{"id": "price", "config": Row{"unit": 7}}
	list := []Row{{"id": "products", "group": true, "config": []any{price}}}
	origins, last := track(nil, nil, list, "profile")
	price["config"] = Row{"unit": 9}
	origins, last = track(origins, last, list, "home")
	origins, last = track(origins, last, list, "same")
	price["config"] = Row{"unit": 7}
	list = append(list, Row{"id": "tax"})
	origins, _ = track(origins, last, list, "cli")
	if len(origins) != 2 || origins[0].Source != "profile" || !slices.Equal(origins[0].Changed, []string{"home", "cli"}) || origins[1].Label() != "cli" {
		t.Fatal("子行原地更新应归到父行，等值层跳过，改回原价仍然是一次变化")
	}
}

func TestDeep398Borrow(t *testing.T) {
	original := Row{"unit": 7}
	layers := []Layer{
		{"shop", []Row{{"insert": []any{Row{"id": "price", "config": original}}}}},
		{"home", []Row{{"id": "price", "config": Row{"unit": 9}}, {"id": "price", "config": Row{"unit": 7}}}},
	}
	tree := Compose(layers)
	if len(tree.Origins) != 1 || tree.Origins[0].Label() != "shop" {
		t.Fatal("同一层改动又撤销，层末快照应相等")
	}
	tree.Entries[0]["config"].(Row)["unit"] = 12
	if original["unit"] != 7 {
		t.Fatal("输出不得与原始层共享可修改的映射")
	}
}
