package main

import (
	"dsh-lesson/internal/projection"
	"testing"
	"time"
)

func TestDeep200Inherited(t *testing.T) {
	// Store the inherited cut as a visible value so the test can observe it.
	r := projection.Registry{{Key: "cut", Version: 1, Init: func(h projection.Header) any { return h.Inherited },
		Valid: func(v any) bool { return v != nil }, View: cellValue, Apply: func(v any, e projection.Event) (any, error) { return v, nil }}}
	c, err := projection.Open(t.TempDir(), r, projection.Config{Every: 10, Interval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	log := sdkTimeline{native: true, nativeID: "demo"}
	log.rememberHeader(cellObject{"version": 4, "id": "demo", "createdAt": 23, "isSeeded": true})
	var rows []sdkEventRow
	for i, kind := range []string{"turn/end", "session/end-seed", "turn/end", "session/end-seed", "session/end-seed"} {
		data := cellObject{}
		if i == 1 || i == 3 {
			data["inherited"] = true
		}
		event, e := newSDKEvent(i+1, kind, data)
		if e != nil {
			t.Fatal(e)
		}
		rows = append(rows, sdkEventRow{Event: event})
	}
	log.bindCache(c, rows)
	defer log.checkpoints.close()
	got := c.View(projection.Header{Version: 4, ID: "demo", Created: 23, Seeded: true})
	if got == nil || got.AsOfSeq != 4 || got.Values["cut"] != 3.0 {
		t.Fatal("取最后一个有继承标志的零基位置")
	}
}
