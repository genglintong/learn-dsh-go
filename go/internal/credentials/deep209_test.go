package credentials

import (
	"testing"
)

func TestDeep209Resolve(t *testing.T) {
	for _, c := range []routeCase{
		{Name: "first", Accepts: []string{APIKey, Account}, Candidates: []string{APIKey, Account}, Result: APIKey},
		{Name: "absent", Key: "absent", Candidates: []string{APIKey, Account}, Result: Account},
		{Name: "broken", Key: "internal", Candidates: []string{APIKey, Account}, Result: "INVALID_CREDENTIAL"},
		{Name: "abort", Cancel: true, Candidates: []string{APIKey, Account}, Result: "cancelled"},
	} {
		t.Run(c.Name, func(t *testing.T) { testRoute(t, c) })
	}
}
