package main

import (
	"os"
	"testing"
)

func TestSDKTimelineDoesNotAppendAfterAnIOFailure(t *testing.T) {
	log, err := openSDKTimeline(t.TempDir(), "directory")
	if err != nil {
		t.Fatal(err)
	}
	defer log.close()
	session := sdkSession{timeline: log}
	event, err := newSDKEvent(1, "workspace-root/change", map[string]string{"cwd": t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	row := sdkEventRow{Event: event}
	path := log.log.Name()
	if err := log.log.Close(); err != nil {
		t.Fatal(err)
	}
	failure := session.appendLocked(row, false)
	if failure == nil {
		t.Fatal("expected timeline failure")
	}
	log.log, err = os.OpenFile(path, os.O_APPEND|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.appendLocked(row, false); err != failure {
		t.Fatalf("second append returned %v after %v", err, failure)
	}
	info, err := log.log.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 0 {
		t.Fatal("second append added bytes after a timeline failure")
	}
}
