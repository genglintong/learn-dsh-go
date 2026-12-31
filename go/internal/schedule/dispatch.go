package schedule

import (
	"context"
	"errors"
	"time"

	"dsh-lesson/internal/storage"
	"dsh-lesson/internal/wiretext"
)

// Delivery acknowledges a durable follow-up. Idle is a separate boundary:
// a slow model should hold its own slot, not the task table or another Session.
type Delivery struct {
	MessageID string
	Idle      <-chan struct{}
}

// Inbox reports a completion barrier only if the old identity is still
// pending. Resume never allocates a message or writes a task receipt.
type Inbox struct {
	Send   func(context.Context, string) (Delivery, error)
	Resume func(context.Context, string) (<-chan struct{}, error)
}
type reminder struct {
	ID         string `json:"schedule_id"`
	Occurrence string `json:"occurrence_at"`
	Prompt     string `json:"reminder_prompt"`
}
type occurrence struct {
	task     Task
	at, next time.Time
}

func single(t Task) bool {
	kind := str(t.Record, "kind")
	return kind == "at" || kind == "after" || t.Target.Kind != "session"
}
func singleFrame(t Task, at time.Time) string {
	return "[SCHEDULE REMINDER]\nThis is a scheduled message from the user\nschedule_id_json: " + wiretext.JSON(t.ID()) +
		"\noccurrence_at: " + timestamp(at) + "\nreminder_prompt_json: " + wiretext.JSON(str(t.Record, "prompt"))
}
func frame(batch []occurrence) string {
	if len(batch) == 1 && single(batch[0].task) {
		return singleFrame(batch[0].task, batch[0].at)
	}
	rows := make([]reminder, 0, len(batch))
	for _, item := range batch {
		rows = append(rows, reminder{item.task.ID(), timestamp(item.at), str(item.task.Record, "prompt")})
	}
	return "[SCHEDULE REMINDER BATCH]\nThis is a scheduled message from the user\nreminders_json: " + wiretext.JSON(rows)
}

func (t Task) dueAt() time.Time {
	at, _ := time.Parse(time.RFC3339Nano, t.at())
	if t.Last != nil {
		occurrence, _ := time.Parse(time.RFC3339Nano, t.Last.At)
		// Anchor to the occurrence if the rule already enforces the floor.
		// Otherwise the delivery time, including its latency, starts the clock.
		if at.Sub(occurrence) < time.Minute {
			delivered, _ := time.Parse(time.RFC3339Nano, t.Last.Delivered)
			if floor := delivered.Add(time.Minute); floor.After(at) {
				return floor
			}
		}
	}
	return at
}

func (o occurrence) advance(id string, now time.Time) Task {
	t := o.task
	t.Last = &Receipt{At: timestamp(o.at), Delivered: timestamp(now), MessageID: id, SessionID: t.Target.SessionID}
	record := *t.Last
	record.Prompt = str(t.Record, "prompt")
	h := &t.History
	h.Records = append(h.Records, record)
	floor := now.Add(-30 * 24 * time.Hour)
	for len(h.Records) > 0 {
		first, _ := time.Parse(time.RFC3339Nano, h.Records[0].Delivered)
		if len(h.Records) <= 200 && !first.Before(floor) {
			break
		}
		h.Records = h.Records[1:]
		h.Pruned, h.Unavailable = true, true
	}
	t.involve(t.Target.SessionID)
	t.Pending = nil
	t.Updated = revision(t, now)
	if o.next.IsZero() {
		t.Status = "ended"
		t.Record["scheduledAt"] = timestamp(o.at)
	} else {
		t.Record["scheduledAt"] = timestamp(o.next)
	}
	return t
}

func (i Inbox) resume(ctx context.Context, id string) (<-chan struct{}, error) {
	if i.Resume == nil {
		return nil, nil
	}
	return i.Resume(ctx, id)
}

// Several tasks may have shared one reminder. Match both identities: a
// different Session cannot take a slot by reusing a local message ID.
func holdReceipt(tasks map[string]Task, last *Receipt, held map[string]<-chan struct{}, idle <-chan struct{}) {
	for id, t := range tasks {
		if t.Target.Kind != "new" && t.Last != nil && t.Last.MessageID == last.MessageID && t.Last.SessionID == last.SessionID {
			held[id] = idle
		}
	}
}

// dispatch runs once for a clock tick or a committed change. A failed
// destination stays due until the next drive request, without a hot retry.
func (s Store) dispatch(ctx context.Context, inboxes map[string]Inbox, held map[string]<-chan struct{}, watch func(<-chan struct{})) (time.Time, error) {
	var next time.Time
	arm := func(at time.Time) {
		if next.IsZero() || at.Before(next) {
			next = at
		}
	}
	_, err := s.withTasks(ctx, func(domain *storage.Domain, tasks map[string]Task) (any, error) {
		keys, err := domain.Keys("tasks")
		if err != nil {
			return nil, err
		}
		type batchKey struct{ owner, solo string }
		groups := make(map[batchKey][]Task)
		var order []batchKey
		// Ended and deleted tasks never enter the due scan again, but their
		// completed flights must still release the channel reference.
		for id, idle := range held {
			select {
			case <-idle:
				delete(held, id)
			default:
			}
		}
		scan := s.now()
		for _, id := range keys {
			t := tasks[id]
			owner := t.Target.SessionID
			if t.Status != "active" || t.Target.Kind != "session" || inboxes[owner].Send == nil {
				continue
			}
			if held[id] != nil {
				continue
			}
			if at := t.dueAt(); at.After(scan) {
				arm(at)
				continue
			}
			key := batchKey{owner: owner}
			if single(t) {
				key.solo = t.ID()
			}
			if len(groups[key]) == 0 {
				order = append(order, key)
			}
			groups[key] = append(groups[key], t)
		}
		var failure error
		for _, key := range order {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			now := s.now()
			var batch []occurrence
			for _, t := range groups[key] {
				if at := t.dueAt(); at.After(now) {
					arm(at)
					continue
				}
				if held[t.ID()] != nil {
					continue // Another member of the same old batch just woke it.
				}
				if last := t.Last; last != nil {
					idle, e := inboxes[last.SessionID].resume(ctx, last.MessageID)
					if e != nil {
						failure = e
						continue
					}
					if idle != nil {
						holdReceipt(tasks, last, held, idle)
						watch(idle)
						continue
					}
				}
				latest, future, e := resolveRecord(t.Record, now)
				if e != nil {
					return nil, e
				}
				batch = append(batch, occurrence{t, latest, future})
			}
			if len(batch) == 0 {
				continue
			}
			ack, e := inboxes[key.owner].Send(ctx, frame(batch))
			if e != nil || ack.MessageID == "" {
				failure = errors.New("schedule inbox not acknowledged")
				continue
			}
			delivered := s.now()
			watching := false
			for _, item := range batch {
				updated := item.advance(ack.MessageID, delivered)
				if e := put(domain, updated); e != nil {
					return nil, e
				}
				if ack.Idle != nil {
					held[updated.ID()] = ack.Idle
					if !watching {
						watch(ack.Idle)
						watching = true
					}
				} else if updated.Status == "active" {
					arm(updated.dueAt())
				}
			}
		}
		return nil, failure
	})
	return next, err
}
