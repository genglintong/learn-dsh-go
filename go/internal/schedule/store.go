package schedule

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"dsh-lesson/internal/filelock"
	"dsh-lesson/internal/storage"
)

type Fields = map[string]any

type Target struct {
	Kind      string  `json:"kind"`
	SessionID string  `json:"sessionId,omitempty"`
	Create    *Fields `json:"create,omitempty"`
}
type Receipt struct {
	At        string `json:"scheduledAt"`
	Delivered string `json:"deliveredAt"`
	MessageID string `json:"messageId"`
	SessionID string `json:"targetSessionId,omitempty"`
	Prompt    string `json:"prompt,omitempty"`
}
type History struct {
	Records     []Receipt `json:"records"`
	Unavailable bool      `json:"earlierRecordsUnavailable"`
	Pruned      bool      `json:"earlierRecordsPruned"`
}
type Task struct {
	Record    Fields          `json:"record"`
	SessionID string          `json:"sessionId,omitempty"`
	Involved  []string        `json:"involvedSessionIds"`
	Status    string          `json:"status"`
	Created   string          `json:"createdAt,omitempty"`
	Updated   string          `json:"updatedAt,omitempty"`
	Target    Target          `json:"target"`
	Last      *Receipt        `json:"lastDelivery,omitempty"`
	History   History         `json:"deliveryHistory"`
	Pending   json.RawMessage `json:"pendingDelivery,omitempty"`
}

func str(f Fields, k string) string { v, _ := f[k].(string); return v }
func (t Task) ID() string           { return str(t.Record, "id") }
func (t Task) at() string           { return str(t.Record, "scheduledAt") }
func (t Task) recent() string {
	if t.Last != nil {
		return t.Last.Delivered
	}
	for _, s := range []string{t.Updated, t.Created, t.at()} {
		if s != "" {
			return s
		}
	}
	return ""
}
func (t *Task) normalize() {
	if t.Target.Kind == "" {
		if t.SessionID != "" {
			t.Target = Target{Kind: "session", SessionID: t.SessionID}
		} else {
			t.Target = Target{Kind: "new_once", Create: &Fields{}}
		}
	}
	t.SessionID = ""
	if t.Target.Kind != "session" && t.Target.Create == nil {
		t.Target.Create = &Fields{}
	}
	if t.Target.Kind == "new_once" && t.Target.SessionID == "" {
		t.Target.SessionID = fmt.Sprintf("session-schedule-%x", sha256.Sum256([]byte(t.ID())))
	}
	if t.Involved == nil {
		t.Involved = []string{}
		t.involve(t.Target.SessionID)
	}
	if t.Status == "inactive" {
		t.Status = "ended"
	}
	if t.Status == "" {
		t.Status = "active"
	}
	if t.Last != nil && t.Last.SessionID == "" {
		t.Last.SessionID = t.Target.SessionID
	}
	for i := range t.History.Records {
		if t.History.Records[i].SessionID == "" {
			t.History.Records[i].SessionID = t.Target.SessionID
		}
	}
	if t.History.Records == nil {
		t.History = History{Records: []Receipt{}, Unavailable: true}
		if t.Last != nil {
			t.History.Records = append(t.History.Records, *t.Last)
		}
	}
}
func (t *Task) involve(id string) {
	if id != "" && !slices.Contains(t.Involved, id) {
		t.Involved = append(t.Involved, id)
	}
}
func (t Task) View() Fields {
	value := Fields{"target": t.Target, "status": t.Status}
	for k, v := range t.Record {
		value[k] = v
	}
	if t.Updated != "" {
		value["updatedAt"] = t.Updated
	}
	if t.Last != nil {
		value["lastDelivery"] = Fields{"scheduledAt": t.Last.At, "deliveredAt": t.Last.Delivered, "targetSessionId": t.Last.SessionID}
	}
	at, _ := time.Parse(time.RFC3339Nano, t.at())
	location := time.UTC
	if rule, e := parseRule(str(t.Record, "rrule"), false); e == nil {
		location = rule.Location
	} else if zone := str(t.Record, "timeZone"); zone != "" {
		if loc, err := readZone(zone); err == nil {
			location = loc
		}
	}
	value["scheduledAtLocal"] = at.In(location).Format("2006-01-02T15:04:05-07:00")
	return value
}
func valid(data storage.Value) bool {
	_, ok := decodeTask(data)
	return ok
}

type Store struct {
	Root string
	// A test clock lets the lesson cross a due boundary without sleeping.
	Now      func() time.Time
	AllowNew bool
	onChange func(Task, string, string)
}

func (s Store) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC().Truncate(time.Millisecond)
	}
	return time.Now().UTC().Truncate(time.Millisecond)
}

// Lock before reading. An old in-memory snapshot must never overwrite a
// newer host commit even if an earlier tool kept the Session open.
func (s Store) withTasks(ctx context.Context, run func(*storage.Domain, map[string]Task) (any, error)) (any, error) {
	if s.Root == "" {
		return nil, errors.New("no schedule storage")
	}
	if err := os.MkdirAll(s.Root, 0700); err != nil {
		return nil, err
	}
	lock, err := filelock.Wait(ctx, filepath.Join(s.Root, ".schedule.lock"))
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	db := storage.NewJSON(s.Root, nil)
	defer db.Close()
	domain, err := db.Domains.Open(storage.Spec{Name: "schedule", Version: 2, CompatibleVersions: []int{1}, Tables: map[string]storage.Validator{"tasks": valid}})
	if err != nil {
		return nil, err
	}
	raw, err := domain.Entries("tasks")
	if err != nil {
		return nil, err
	}
	tasks := make(map[string]Task, len(raw))
	for key, body := range raw {
		t, ok := decodeTask(body)
		if !ok || t.ID() != key {
			return nil, errors.New("invalid schedule task")
		}
		tasks[key] = t
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return run(domain, tasks)
}

func put(d *storage.Domain, t Task) error {
	row, e := json.Marshal(t)
	if e != nil {
		return e
	}
	return d.Put("tasks", t.ID(), row)
}
func pageNumber(args Fields, key string, fallback int) int {
	if v, present := args[key]; present {
		if n, ok := v.(float64); ok && n >= 0 && n <= 1<<53-1 && n == float64(int(n)) {
			return int(n)
		}
		if n, ok := v.(int); ok && n >= 0 {
			return n
		}
		return -1
	}
	return fallback
}
func page(tasks map[string]Task, args Fields) (Fields, error) {
	limit, offset := pageNumber(args, "limit", 100), pageNumber(args, "offset", 0)
	if limit < 1 || limit > 500 || offset < 0 {
		return nil, invalid("limit must be 1-500 and offset must be a non-negative integer.")
	}
	active, filter := args["active"].(bool)
	var visible []Task
	for _, entry := range tasks {
		if !filter || active == (entry.Status == "active") {
			visible = append(visible, entry)
		}
	}
	slices.SortFunc(visible, func(a, b Task) int {
		if (a.Status == "active") != (b.Status == "active") {
			if a.Status == "active" {
				return -1
			}
			return 1
		}
		order := strings.Compare(b.recent(), a.recent())
		if a.Status == "active" {
			order = strings.Compare(a.at(), b.at())
		}
		if order != 0 {
			return order
		}
		return strings.Compare(a.ID(), b.ID())
	})
	items := []Fields{}
	for _, t := range visible[min(offset, len(visible)):min(offset+limit, len(visible))] {
		items = append(items, t.View())
	}
	return Fields{"items": items, "shown": len(items), "total": len(visible), "limit": limit, "offset": offset}, nil
}

func (s Store) target(kind, session, cwd string) (Target, error) {
	if kind == "this_session" {
		return Target{Kind: "session", SessionID: session}, nil
	}
	if !s.AllowNew || kind != "new" && kind != "new_once" {
		return Target{}, invalid("This Host cannot create Sessions; choose an existing Session target.")
	}
	return Target{Kind: kind, Create: &Fields{"cwd": cwd}}, nil
}
func revision(t Task, now time.Time) string {
	if prev, e := time.Parse(iso, t.Updated); e == nil && !now.After(prev) {
		now = prev.Add(time.Millisecond)
	}
	return timestamp(now)
}
func update(t *Task, args Fields, now time.Time, create bool) error {
	patch := maps.Clone(args)
	if create || args["rrule"] != nil {
		patch["timing"] = Fields{"kind": "rrule", "rrule": args["rrule"]}
	}
	var record Fields
	var err error
	if create {
		timing, _ := patch["timing"].(Fields)
		record, err = CreateRecord(t.ID(), str(args, "title"), str(args, "prompt"), timing, now)
	} else {
		record, err = EditRecord(t.Record, patch, now, args["active"] == true)
	}
	if err != nil {
		return err
	}
	old := maps.Clone(t.Record)
	old["title"], old["prompt"] = record["title"], record["prompt"]
	changed := !reflect.DeepEqual(old, record)
	if changed {
		t.Pending = nil
	}
	t.Record = record
	if args["active"] == false {
		t.Status = "paused"
	} else if args["active"] == true || changed && t.Status == "ended" {
		t.Status = "active"
	}
	t.Updated = revision(*t, now)
	return nil
}

func newID() (string, error) {
	var u [16]byte
	if _, err := rand.Read(u[:]); err != nil {
		return "", err
	}
	u[6] = u[6]&15 | 64
	u[8] = u[8]&63 | 128
	return fmt.Sprintf("schedule-%x-%x-%x-%x-%x", u[:4], u[4:6], u[6:8], u[8:10], u[10:]), nil
}

func (s Store) Invoke(ctx context.Context, session, cwd, name string, args Fields) any {
	var changedTask Task
	var change string
	result, err := s.withTasks(ctx, func(domain *storage.Domain, tasks map[string]Task) (any, error) {
		now := s.now()
		if name == "schedule_list" {
			return page(tasks, args)
		}
		id := str(args, "id")
		t, found := tasks[id]
		create := name == "schedule_create"
		if create {
			id, err := newID()
			if err != nil {
				return nil, err
			}
			t = Task{Record: Fields{"id": id}, Involved: []string{session}, Status: "active", Created: timestamp(now), History: History{Records: []Receipt{}}}
		} else {
			if name == "schedule_edit" {
				changed := false
				for _, k := range []string{"title", "prompt", "rrule", "target", "active"} {
					if _, ok := args[k]; ok {
						changed = true
					}
				}
				if args["action"] == "delete" && changed {
					return nil, problem("invalid_selector", "delete accepts only id, action, and expectedUpdatedAt.")
				}
				if args["action"] == "update" && !changed {
					return nil, problem("invalid_selector", "update requires at least one of title, prompt, rrule, target, or active.")
				}
			}
			if !found {
				return Fields{"id": id, "code": "schedule_not_found"}, nil
			}
			if name == "schedule_view" {
				return t.View(), nil
			}
			if stamp, yes := args["expectedUpdatedAt"]; yes && stamp != t.Updated {
				return Fields{"id": id, "code": "schedule_conflict"}, nil
			}
			if args["action"] == "delete" {
				changedTask, change = t, "deleted"
				_, e := domain.Delete("tasks", id)
				return Fields{"id": id, "deleted": true}, e
			}
			if args["action"] != "update" {
				return nil, problem("invalid_selector", "unknown schedule action")
			}
		}
		if err := update(&t, args, now, create); err != nil {
			return nil, err
		}
		if create || args["target"] != nil {
			target, e := s.target(str(args, "target"), session, cwd)
			if e != nil {
				return nil, e
			}
			if !reflect.DeepEqual(t.Target, target) {
				t.Pending = nil
			}
			t.Target = target
		}
		t.normalize()
		t.involve(session)
		t.involve(t.Target.SessionID)
		changedTask, change = t, "updated"
		if create {
			change = "created"
		}
		return t.View(), put(domain, t)
	})
	if err != nil {
		return asProblem(err)
	}
	if change != "" && s.onChange != nil {
		s.onChange(changedTask, session, change)
	}
	return result
}
