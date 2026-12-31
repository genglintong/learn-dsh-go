package schedule

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestCalendar(t *testing.T) {
	raw, e := os.ReadFile("testdata/rules.json")
	var tests []struct{ Label, Value, After, Next, Error string }
	if e != nil || json.Unmarshal(raw, &tests) != nil || len(tests) < 15 {
		t.Fatal("missing cases")
	}
	for _, test := range tests {
		t.Run(test.Label, func(t *testing.T) {
			rule, err := Parse(test.Value)
			var next time.Time
			if err == nil {
				at, e := time.Parse(time.RFC3339, test.After)
				if e != nil {
					t.Fatal(e)
				}
				next, err = rule.Next(at)
			}
			if test.Error != "" {
				if err == nil || asProblem(err).Code != test.Error {
					t.Fatalf("got %v, expected %s", err, test.Error)
				}
				return
			}
			if err != nil || next.Format(time.RFC3339) != test.Next {
				t.Fatalf("got %v %v, expected %s", next, err, test.Next)
			}
		})
	}
}
