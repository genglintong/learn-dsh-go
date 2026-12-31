package schedule

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func taskFixture(t *testing.T) (Store, *time.Time, func(string, string) string) {
	t.Helper()
	now := time.Date(2026, 1, 1, 8, 59, 0, 0, time.UTC)
	s := Store{Root: t.TempDir(), Now: func() time.Time { return now }}
	create := func(session, prompt string) string {
		t.Helper()
		result := s.Invoke(t.Context(), session, "", "schedule_create", Fields{"target": "this_session", "prompt": prompt, "title": "stock", "rrule": "DTSTART:20260101T090000Z\nRRULE:FREQ=MINUTELY;COUNT=5"})
		row, ok := result.(Fields)
		if !ok || str(row, "id") == "" {
			t.Fatalf("creation failed: %v", result)
		}
		return row["id"].(string)
	}
	return s, &now, create
}

func TestDeliveryWaitsForInboxNotModel(t *testing.T) {
	s, now, create := taskFixture(t)
	first := create("shop", "A")
	second := create("shop", "B")
	paused := create("shop", "paused")
	create("remote", "C")
	s.Invoke(t.Context(), "shop", "", "schedule_edit", Fields{"id": paused, "action": "update", "active": false})
	*now = now.Add(3*time.Minute + time.Second)
	held := make(map[string]<-chan struct{})
	visits := 0
	idle := make(chan struct{})
	sinks := map[string]Inbox{"shop": func(_ context.Context, text string) (Delivery, error) {
		visits++
		_, payload, found := strings.Cut(text, "reminders_json: ")
		var rows []reminder
		if !found || json.Unmarshal([]byte(payload), &rows) != nil || len(rows) != 2 {
			t.Fatal("expected two admitted members in one message")
		}
		ids := []string{rows[0].ID, rows[1].ID}
		if !slices.Contains(ids, first) || !slices.Contains(ids, second) {
			t.Fatal("target or pause leaked")
		}
		want := "2026-01-01T09:02:00.000Z"
		if visits > 1 {
			want = "2026-01-01T09:04:00.000Z"
		}
		for _, row := range rows {
			if row.Occurrence != want {
				t.Errorf("wrong catch-up occurrence %v", row.Occurrence)
			}
		}
		return Delivery{fmt.Sprintf("delivered-%d", visits), idle}, nil
	}}
	drive := func() {
		t.Helper()
		_, err := s.dispatch(t.Context(), sinks, held, func(<-chan struct{}) {})
		if err != nil {
			t.Fatal(err)
		}
	}
	drive()
	view := func() Fields { return s.Invoke(t.Context(), "shop", "", "schedule_view", Fields{"id": first}).(Fields) }
	if visits != 1 || view()["scheduledAt"] != "2026-01-01T09:03:00.000Z" {
		t.Fatal("failed to advance before idle")
	}
	*now = now.Add(5 * time.Minute)
	drive()
	if visits != 1 {
		t.Fatal("a pending execution must hold its own slot")
	}
	close(idle)
	drive()
	drive()
	if visits != 2 || view()["status"] != "ended" {
		t.Fatal("unexpected duplicate, missed end, or backlog replay")
	}
}

func TestFailedDeliveryCanBeRetriedByOneWriter(t *testing.T) {
	s, now, create := taskFixture(t)
	id := create("shop", "A")
	*now = now.Add(time.Minute)
	run := func(inbox Inbox) error {
		_, err := s.dispatch(t.Context(), map[string]Inbox{"shop": inbox}, make(map[string]<-chan struct{}), func(<-chan struct{}) {})
		return err
	}
	if err := run(func(context.Context, string) (Delivery, error) { return Delivery{}, errors.New("closed") }); err == nil {
		t.Fatal("unacknowledged inbox")
	}
	row := s.Invoke(t.Context(), "shop", "", "schedule_view", Fields{"id": id}).(Fields)
	if row["lastDelivery"] != nil || row["scheduledAt"] != "2026-01-01T09:00:00.000Z" {
		t.Fatal("failed admission consumed occurrence")
	}
	var count atomic.Int32
	var writers sync.WaitGroup
	for range 2 {
		writers.Go(func() {
			err := run(func(context.Context, string) (Delivery, error) {
				count.Add(1)
				return Delivery{MessageID: "delivered"}, nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	writers.Wait()
	if count.Load() != 1 {
		t.Fatal("competing scans must re-read the committed task")
	}
}

func TestReceiptRetentionAndAdmissionFloor(t *testing.T) {
	now := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
	task := Task{Record: Fields{"prompt": "old"}, Target: Target{"session", "shop", nil}}
	for i := 0; i < 204; i++ {
		at := now.Add(time.Duration(i) * time.Minute)
		task = occurrence{task, at, at.Add(time.Minute)}.advance("accepted", at.Add(time.Second))
	}
	if !task.History.Pruned || !task.History.Unavailable || len(task.History.Records) != 200 {
		t.Fatal("receipt cap")
	}
	if task.dueAt() != now.Add(204*time.Minute) {
		t.Fatal("ack latency drifted into the next period")
	}
	task.Record["scheduledAt"] = task.Last.At
	if task.dueAt() != now.Add(204*time.Minute+time.Second) {
		t.Fatal("short interval skipped the delivery floor")
	}
	task.Record["prompt"] = "new"
	later := now.Add(32 * 24 * time.Hour)
	task = occurrence{task, later, time.Time{}}.advance("last", later)
	if len(task.History.Records) != 1 || task.History.Records[0].Prompt != "new" || task.Last.Prompt != "" {
		t.Fatal("expired snapshot or message metadata retained")
	}
}
