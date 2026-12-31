package appspec

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestDeep448Catalog(t *testing.T) {
	const schema = `{"TYPE_API":[{"name":"Line","declaration":"Line = {owner:Order, price:Money}"},{"name":"Qty","declaration":"Qty = number"},{"name":"Money","declaration":"Money = number"},{"name":"Order","declaration":"Order = Line[]"}]}`
	var api publicAPI
	if err := json.Unmarshal([]byte(schema), &api); err != nil {
		t.Fatal(err)
	}
	out := api.dependencies([]string{"read(): Promise<Order>", "charge(value:MoneyExtra): void"})
	var names []string
	for _, v := range out {
		names = append(names, v["name"].(string))
	}
	if !slices.Equal(names, []string{"Line", "Money", "Order"}) {
		t.Fatalf("依赖次序 %v", names)
	}
	if len(api.dependencies([]string{"MoneyExtra"})) != 0 {
		t.Fatal("必须匹配完整的类型名")
	}
}
