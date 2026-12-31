package team

import (
	"errors"
	"testing"
)

func TestFallibleStoreDoesNotPublishCandidate(t *testing.T) {
	b := New("desk", 1)
	b.Enabled = true
	actor := Actor{"desk", "lead"}
	creates := map[string]any{"subject": " Document ", "description": " Check "}
	count := 0
	failing := true
	store := func(e Event) error {
		count++
		if e.Version != 2 || e.TeamID != "desk" || e.Task.ID != "task-1" || e.Task.Revision != int64(len(b.tasks)+1) || e.Task.Subject != "Document" {
			t.Fatal("unexpected journal event")
		}
		if failing {
			return errors.New("private backend failure")
		}
		return nil
	}
	create := func() *Fault { _, err := b.Execute(actor, "team_task_create", creates, nil, store); return err }
	if err := create(); err == nil || err.Code != "TEAM_TASK_PERSISTENCE_UNCONFIRMED" || len(b.tasks) != 0 || b.next != 1 {
		t.Fatal("failed create changed the next task number")
	}
	failing = false
	if err := create(); err != nil || b.next != 2 || len(b.tasks) != 1 {
		t.Fatal("confirmed first task was not published")
	}
	if err := create(); err == nil || err.Code != "TEAM_TASK_LIMIT" || count != 2 {
		t.Fatal("limit reached store")
	}
	failing = true
	claim := map[string]any{"task_id": "task-1", "action": "claim", "expected_revision": float64(1)}
	if _, err := b.Execute(actor, "team_task_update", claim, nil, store); err == nil || err.Code != "TEAM_TASK_PERSISTENCE_UNCONFIRMED" || b.tasks[0].Revision != 1 || b.tasks[0].OwnerID != "" {
		t.Fatal("failed claim became visible")
	}
	failing = false
	if _, err := b.Execute(actor, "team_task_update", claim, nil, store); err != nil || b.tasks[0].Revision != 2 || b.tasks[0].OwnerID != "desk" || count != 4 {
		t.Fatal("confirmed claim missing")
	}
}
