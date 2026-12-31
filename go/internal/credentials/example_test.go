package credentials

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestRoutingDemo(t *testing.T) {
	for _, source := range []string{"configured", "absent", "invalid"} {
		r := NewRouter(func(name string) string {
			if name == DefaultRef {
				return map[string]string{"configured": "price", "absent": "", "invalid": "two words"}[source]
			}
			return ""
		}, func(context.Context, string) (*AccountAccess, error) { return &AccountAccess{}, nil })
		q := Request{Accepts: []string{APIKey, Account}, Path: "/pick"}
		a, err := r.Authorize(t.Context(), q)
		outcome := "missing"
		if errors.Is(err, ErrInvalid) {
			outcome = "blocked"
		} else if err != nil {
			t.Fatal(err)
		} else if a != nil {
			outcome = a.Kind
		}
		fmt.Printf("%s → %s\n", source, outcome)
		if outcome != map[string]string{"configured": APIKey, "absent": Account, "invalid": "blocked"}[source] {
			t.Fatal("unexpected source")
		}
	}
}
