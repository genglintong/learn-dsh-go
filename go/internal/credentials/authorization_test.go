package credentials

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
)

func grant(n int) Record {
	raw, _ := json.Marshal(map[string]int{"revision": n})
	return Record{Kind: Grant, Payload: raw}
}

const basket Key = "shop/price"

func register(t *testing.T, s *Service, run func(*Attempt) error) func() {
	t.Helper()
	stop, e := s.Register(Flow{Key: basket, Label: "Basket", Methods: []Method{{"manual", "Pick"}, {"host", "Host"}}, Run: run})
	if e != nil {
		t.Fatal(e)
	}
	return stop
}
func TestProof(t *testing.T) {
	records := NewStore()
	s := NewService(records)
	var events []string
	s.Subscribe(func(k Key, state string) {
		events = append(events, state)
		if row, ok := s.Describe(k); ok && row.InFlight {
			t.Error("settlement before detachment")
		}
	})
	s.Subscribe(func(Key, string) { panic("observer") })
	check := func(method, want string, err error) {
		t.Helper()
		state, e := s.Begin(t.Context(), basket, method, Interaction{})
		if state != want || !errors.Is(e, err) {
			t.Fatal("wrong result", state, e)
		}
	}
	check("", "", ErrNoFlow)
	picked := ""
	run := func(s *Attempt) error { picked = s.Method; return s.Commit(grant(1)) }
	stop := register(t, s, run)
	if _, e := s.Register(Flow{Key: basket}); !errors.Is(e, ErrDuplicateFlow) {
		t.Fatal("duplicate")
	}
	if rows := s.List(); len(rows) != 1 || rows[0].InFlight {
		t.Fatal("catalog")
	}
	check("other", "", ErrUnknownMethod)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	state, e := s.Begin(ctx, basket, "", Interaction{})
	if e != nil || state != Cancelled || len(events) != 0 {
		t.Fatal("not yet started")
	}
	check("", Authorized, nil)
	if picked != "manual" {
		t.Fatal("missing default")
	}
	check("host", Authorized, nil)
	if picked != "host" {
		t.Fatal("method not selected")
	}
	stop()
	for _, runner := range []func(*Attempt) error{
		func(*Attempt) error { return nil },
		func(*Attempt) error { return records.Set("shop/tax", grant(2)) },
		func(a *Attempt) error {
			if e := a.Commit(grant(3)); e != nil {
				return e
			}
			return records.Delete(basket)
		},
	} {
		stop = register(t, s, runner)
		check("", "", ErrNotCommitted)
		stop()
	}
	stop = register(t, s, func(a *Attempt) error {
		a.Notify(Notice{Message: "start"})
		_, e := a.Prompt(Prompt{Kind: "select", Options: []Method{{"manual", "Pick"}}})
		return e
	})
	state, e = s.Begin(t.Context(), basket, "", Interaction{
		Notify: func(Notice) { panic("ignored") },
		Prompt: func(context.Context, Prompt) (string, error) { return "", ErrDeclined },
	})
	if e != nil || state != Cancelled {
		t.Fatal("declined")
	}
	stop()
	if len(s.List()) != 0 || !slices.Equal(events, []string{Authorized, Authorized, Failed, Failed, Failed, Cancelled}) {
		t.Fatal("settlements", events)
	}
}
func TestWithdraw(t *testing.T) {
	for _, why := range []string{"cancel", "outer", "dispose"} {
		t.Run(why, func(t *testing.T) {
			records := NewStore()
			s := NewService(records)
			entered, hold, late := make(chan struct{}), make(chan struct{}), make(chan error, 1)
			stop := register(t, s, func(a *Attempt) error { close(entered); <-hold; late <- a.Commit(grant(4)); return nil })
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			result := make(chan string, 1)
			go func() { status, _ := s.Begin(ctx, basket, "", Interaction{}); result <- status }()
			<-entered
			if row, ok := s.Describe(basket); !ok || !row.InFlight {
				t.Fatal("not active")
			}
			if _, e := s.Begin(ctx, basket, "", Interaction{}); !errors.Is(e, ErrInFlight) {
				t.Fatal("not exclusive")
			}
			switch why {
			case "outer":
				cancel()
			case "dispose":
				stop()
			default:
				s.Cancel(basket)
			}
			if <-result != Cancelled {
				t.Fatal("withdraw failed")
			}
			stop()
			// A replacement for the same logical key must not accept the old callback.
			defer register(t, s, func(a *Attempt) error { return a.Commit(grant(5)) })()
			if _, err := s.Begin(t.Context(), basket, "", Interaction{}); err != nil {
				t.Fatal(err)
			}
			close(hold)
			if e := <-late; e == nil {
				t.Fatal("late write")
			}
			saved, _ := records.Read(basket)
			if string(saved.Payload) != string(grant(5).Payload) {
				t.Fatal("stale overwrite")
			}
		})
	}
}
func TestCommitWins(t *testing.T) {
	records := NewStore()
	s := NewService(records)
	entered, hold := make(chan struct{}), make(chan struct{})
	records.Subscribe(func(Key) { close(entered); <-hold })
	stop := register(t, s, func(a *Attempt) error { return a.Commit(grant(5)) })
	defer stop()
	result := make(chan string, 1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() { status, _ := s.Begin(ctx, basket, "", Interaction{}); result <- status }()
	<-entered
	cancel()
	s.Cancel(basket)
	if row, ok := s.Describe(basket); !ok || !row.InFlight {
		t.Fatal("committing slot must remain active")
	}
	close(hold)
	if <-result != Authorized {
		t.Fatal("withdrawal overrode a commit")
	}
}
func TestAtomicRecords(t *testing.T) {
	store := NewStore()
	const count = 24
	var wg sync.WaitGroup
	for range count {
		wg.Go(func() {
			e := store.Modify(basket, func(old *Record) (*Record, error) {
				var n int
				if old != nil {
					if e := json.Unmarshal(old.Payload, &n); e != nil {
						return nil, e
					}
				}
				data, _ := json.Marshal(n + 1)
				return &Record{Kind: Grant, Payload: data}, nil
			})
			if e != nil {
				t.Error(e)
			}
		})
	}
	wg.Wait()
	old, _ := store.Read(basket)
	var n int
	if json.Unmarshal(old.Payload, &n) != nil || n != count {
		t.Fatal("lost update")
	}
	old.Payload[0] = '!'
	current, _ := store.Read(basket)
	if !json.Valid(current.Payload) {
		t.Fatal("alias")
	}
	if err := store.Set(basket, Record{Kind: Grant}); err == nil {
		t.Fatal("missing payload")
	}
	if err := store.Set("shop/second", Record{Kind: APIKey, Reference: "BASKET"}); err != nil {
		t.Fatal(err)
	}
	if len(store.List()) != 2 {
		t.Fatal("missing records")
	}
	store.Close()
	if store.Set(basket, grant(0)) == nil {
		t.Fatal("closed")
	}
}
