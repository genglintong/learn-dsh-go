package schedule

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func readCases[T any](t *testing.T, name string, n int) []T {
	t.Helper()
	var rows []T
	raw, err := os.ReadFile("testdata/" + name + ".json")
	if err != nil || json.Unmarshal(raw, &rows) != nil || len(rows) < n {
		t.Fatal("bad fixture " + name)
	}
	return rows
}

func mustClock(s string) time.Time {
	value, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		panic(err)
	}
	return value
}
func compareJSON(t *testing.T, line int, got any, want json.RawMessage) {
	t.Helper()
	var left, right any
	data, e := json.Marshal(got)
	if e != nil || json.Unmarshal(data, &left) != nil || json.Unmarshal(want, &right) != nil || !reflect.DeepEqual(left, right) {
		t.Errorf("line %d: got %s want %s", line, data, want)
	}
}

func TestCronCalendar(t *testing.T) {
	type vector struct{ Value, ZoneName, Zone, Expression, Error, Message, After, Next, Floor, Latest string }
	for i, v := range readCases[vector](t, "cron", 197) {
		c, err := ParseCron(v.Value, v.ZoneName)
		if v.Error != "" {
			if err == nil || asProblem(err).Code != v.Error || err.Error() != v.Message {
				t.Errorf("line %d: got %v want %s", i+2, err, v.Message)
			}
			continue
		}
		if err != nil {
			t.Errorf("line %d: %v", i+2, err)
			continue
		}
		if v.After == "" {
			if c.Location.String() != v.Zone || c.Expression != v.Expression {
				t.Errorf("line %d: got %s %s want %s %s", i+2, c.Expression, c.Location, v.Expression, v.Zone)
			}
			continue
		}
		at := mustClock(v.After)
		next := c.Next(at)
		if v.Floor != "" {
			var due time.Time
			due, next = c.Window(mustClock(v.Floor), at)
			if timestamp(due) != v.Latest {
				t.Errorf("line %d: latest %v want %s", i+2, due, v.Latest)
			}
		}
		if next.IsZero() != (v.Next == "") || v.Next != "" && timestamp(next) != v.Next {
			t.Errorf("line %d: next %v want %s", i+2, next, v.Next)
		}
	}
}
func TestTimingCalendar(t *testing.T) {
	type operation struct {
		Timing, Patch, Record         Fields
		Decision, Now, Error, Message string
		Resume                        bool
		Output                        json.RawMessage
	}
	for i, v := range readCases[operation](t, "timing", 91) {
		var got Fields
		var err error
		switch {
		case v.Timing != nil:
			got, err = CreateRecord("counter", " Stock ", " Check the price ", v.Timing, mustClock(v.Now))
		case v.Decision != "":
			var at, next time.Time
			at, next, err = resolveRecord(v.Record, mustClock(v.Decision))
			got = Fields{"occurrenceAt": timestamp(at)}
			if !next.IsZero() {
				got["nextScheduledAt"] = timestamp(next)
			}
		default:
			got, err = EditRecord(v.Record, v.Patch, mustClock(v.Now), v.Resume)
		}
		if v.Error != "" {
			if err == nil || asProblem(err).Code != v.Error || err.Error() != v.Message {
				t.Errorf("line %d: got %v want %s", i+2, err, v.Message)
			}
		} else if err != nil {
			t.Errorf("line %d: %v", i+2, err)
		} else {
			compareJSON(t, i+2, got, v.Output)
		}
	}
}
func TestStoredCalendar(t *testing.T) {
	type sample struct {
		Value, Output json.RawMessage
		Error         string
	}
	for i, v := range readCases[sample](t, "tasks", 48) {
		got, ok := decodeTask(v.Value)
		if ok != (v.Error == "") {
			t.Errorf("line %d: accepted=%t", i+2, ok)
		} else if ok {
			compareJSON(t, i+2, got, v.Output)
		}
	}
}
func TestMixedCalendarAdmission(t *testing.T) {
	type sample struct{ Value struct{ Record Fields } }
	tasks := Fields{}
	for i, v := range readCases[sample](t, "tasks", 48)[:8] {
		if i == 2 {
			continue
		}
		kind := str(v.Value.Record, "kind")
		v.Value.Record["id"] = kind
		tasks[kind] = Fields{"record": v.Value.Record, "sessionId": "desk"}
	}
	now := mustClock("2032-03-08T13:15:28.567Z")
	s := Store{Root: t.TempDir(), Now: func() time.Time { return now }}
	path := filepath.Join(s.Root, "schedule.json")
	bytes, _ := json.Marshal(Fields{"unit": Fields{"name": "schedule", "version": 1}, "tables": Fields{"tasks": tasks}})
	if err := os.WriteFile(path, bytes, 0600); err != nil {
		t.Fatal(err)
	}
	var heads []string
	inbox := func(_ context.Context, body string) (Delivery, error) {
		head, _, _ := strings.Cut(body, "\n")
		heads = append(heads, head)
		return Delivery{MessageID: fmt.Sprintf("accepted-%d", len(heads))}, nil
	}
	_, err := s.dispatch(t.Context(), map[string]Inbox{"desk": {Send: inbox}}, map[string]<-chan struct{}{}, func(<-chan struct{}) {})
	if err != nil || !reflect.DeepEqual(heads, []string{"[SCHEDULE REMINDER]", "[SCHEDULE REMINDER]", "[SCHEDULE REMINDER BATCH]"}) {
		t.Fatalf("deliveries %v %v", heads, err)
	}
	for name := range tasks {
		row := s.Invoke(t.Context(), "desk", "", "schedule_view", Fields{"id": name}).(Fields)
		if row["lastDelivery"] == nil {
			t.Errorf("missing receipt %s", name)
		}
	}
}
