package schedule

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// One case per distinct operation in the reference test, plus the recovery
// cases in tests/compare-calendar.mjs. Line numbers index the JSON directly.
func TestOriginalCalendar(t *testing.T) {
	type vector struct {
		Value, Zone, Expression, Error, Message string
		Strict                                  bool
		After, Floor, Latest, Next              string
	}
	var rows []vector
	raw, err := os.ReadFile("testdata/original.json")
	if err != nil || json.Unmarshal(raw, &rows) != nil || len(rows) < 292 {
		t.Fatal("calendar vectors")
	}
	parseTime := func(text string) time.Time {
		at, err := time.Parse(time.RFC3339Nano, text)
		if err != nil {
			t.Fatal(err)
		}
		return at
	}
	text := func(at time.Time) string {
		if at.IsZero() {
			return ""
		}
		return timestamp(at)
	}
	for i, v := range rows {
		rule, err := parseRule(v.Value, v.Strict)
		if v.Error != "" {
			if err == nil || asProblem(err).Code != v.Error || err.Error() != v.Message {
				t.Errorf("line %d: got %v, want %s %s", i+2, err, v.Error, v.Message)
			}
			continue
		}
		if err != nil {
			t.Errorf("line %d: %v", i+2, err)
			continue
		}
		if v.After == "" {
			if rule.Location.String() != v.Zone || rule.Expression != v.Expression {
				t.Errorf("line %d: zone %s or expression differs, need %s", i+2, rule.Location, v.Zone)
			}
			continue
		}
		var latest, next time.Time
		if v.Floor != "" {
			latest, next, err = rule.Window(parseTime(v.Floor), parseTime(v.After))
		} else {
			next, err = rule.Next(parseTime(v.After))
			if v.Next == "" && err != nil && asProblem(err).Code == "not_future" {
				continue
			}
		}
		if err != nil || text(latest) != v.Latest || text(next) != v.Next {
			t.Errorf("line %d: got (%s %s) %v, want (%s %s)", i+2, text(latest), text(next), err, v.Latest, v.Next)
		}
	}
}
