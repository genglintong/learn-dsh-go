package plugin

import (
	"testing"
)

func TestDeep352Visible(t *testing.T) {
	source := []Fields{{"entryId": "first", "meta": "hidden"}, {"name": "stock", "listedByDefault": true, "update": "new", "meta": "hidden", "rows": []any{Fields{"rowId": "one", "meta": "hidden"}}}}
	page := Window{0, 1}.Page(source)
	same(t, page.Total, 2)
	if page.NextOffset == nil || *page.NextOffset != 1 {
		t.Fatal("第一页要有后续")
	}
	same(t, page.Entries, []Fields{{"entryId": "first"}})
	last := Window{1, 25}.Page(source)
	same(t, last.Entries, []Fields{{"name": "stock", "rows": []any{Fields{"rowId": "one"}}}})
	if last.NextOffset != nil || (Window{1e50, 25}).Page(source).Entries == nil {
		t.Fatal("末页游标与空数组")
	}
	same(t, source[0]["meta"], "hidden")
	same(t, source[1]["rows"].([]any)[0].(Fields)["meta"], "hidden")
}
