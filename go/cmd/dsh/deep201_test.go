package main

import (
	"dsh-lesson/internal/projection"
	"testing"
	"time"
)

func TestDeep201Creation(t *testing.T) {
	c, err := projection.Open(t.TempDir(), sdkProjectionUnits(), projection.Config{Every: 200, Interval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	log := sdkTimeline{native: true, nativeID: "demo"}
	log.rememberHeader(cellObject{"version": 4, "id": "demo", "createdAt": 23, "isSeeded": false})
	defer log.checkpoints.close()
	first, _ := newSDKEvent(1, "user/message", cellObject{"content": []any{cellObject{"type": "text", "text": "basket"}}, "source": cellObject{"kind": "user"}})
	title, _ := newSDKEvent(2, "session/title", cellObject{"title": "basket", "messageSeqs": []int{1}})
	last, _ := newSDKEvent(3, "session/end-seed", cellObject{})
	log.beginCache(c)
	log.cacheCommitted(sdkEventRow{Event: last})
	h := projection.Header{Version: 4, ID: "demo", Created: 23}
	if c.View(h) != nil {
		t.Fatal("修复还在进行")
	}
	log.cacheCreated([]sdkEventRow{{Event: first}, {Event: title}})
	got := c.View(h, "title")
	if got == nil || got.AsOfSeq != 2 || got.Values["title"] != "basket" {
		t.Fatal("创建时应同时看到原日志和恢复标记")
	}
}
