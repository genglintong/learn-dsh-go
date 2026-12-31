package mcp

import (
	"context"
	"fmt"
	"testing"
)

type catalogWire struct {
	cursors    []string
	loop, fail bool
}

func (w *catalogWire) exchange(_ context.Context, r request) (fields, error) {
	cursor, _ := r.Params["cursor"].(string)
	w.cursors = append(w.cursors, cursor)
	if r.Method != "resources/list" {
		return nil, errInvalid
	}
	if cursor == "" || w.loop {
		return fields{"resources": []any{"first"}, "nextCursor": "second"}, nil
	}
	if w.fail {
		return nil, errClosed
	}
	return fields{"resources": []any{"last"}}, nil
}
func (*catalogWire) close() {}
func TestDeep91FetchAllOrReportFailure(t *testing.T) {
	for _, example := range []struct {
		start         string
		loop, fail    bool
		want, cursors string
	}{
		{"", false, false, "[first last]", "[ second]"}, {"second", false, false, "[last]", "[second]"},
		{"", true, false, "[first]", "[ second]"}, {"", false, true, "[]", "[ second]"},
	} {
		w := &catalogWire{loop: example.loop, fail: example.fail}
		c := &client{wire: w}
		args := fields{}
		if example.start != "" {
			args["cursor"] = example.start
		}
		result, err := c.pages(t.Context(), "resources/list", "resources", args)
		rows, _ := result["resources"].([]any)
		if (err != nil) != example.fail || fmt.Sprint(rows) != example.want || fmt.Sprint(w.cursors) != example.cursors {
			t.Errorf("pages %v, cursors %q, err %v", rows, w.cursors, err)
		}
	}
}
