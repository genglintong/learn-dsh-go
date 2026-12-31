package credentials

import (
	"context"
	"errors"
	"slices"
	"sync"
)

const (
	Authorized = "authorized"
	Cancelled  = "cancelled"
	Failed     = "failed"
)

var (
	ErrNoFlow        = errors.New("NO_FLOW")
	ErrDuplicateFlow = errors.New("DUPLICATE_FLOW")
	ErrUnknownMethod = errors.New("UNKNOWN_METHOD")
	ErrInFlight      = errors.New("ALREADY_IN_FLIGHT")
	ErrDeclined      = errors.New("DECLINED")
	ErrNotCommitted  = errors.New("NOT_COMMITTED")
	ErrInactive      = errors.New("CANCELLED")
	ErrFlow          = errors.New("FLOW_FAILED")
)

type Method struct{ ID, Label string }
type Notice struct{ Message, URL, Code string }
type Prompt struct {
	Kind, Message, Placeholder string
	Options                    []Method
}
type Interaction struct {
	Notify func(Notice)
	Prompt func(context.Context, Prompt) (string, error)
}
type Flow struct {
	Key     Key
	Label   string
	Methods []Method
	Run     func(*Attempt) error
}
type Description struct {
	Key      Key
	Label    string
	Methods  []Method
	InFlight bool
}
type settlement struct{ fn func(Key, string) }
type Service struct {
	mu       sync.Mutex
	store    *Store
	flows    map[Key]*Flow
	running  map[Key]*Attempt
	order    []Key
	watchers []*settlement
}

func NewService(records *Store) *Service {
	return &Service{store: records, flows: map[Key]*Flow{}, running: map[Key]*Attempt{}}
}
func (s *Service) Subscribe(fn func(Key, string)) func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := &settlement{fn}
	s.watchers = append(s.watchers, entry)
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.watchers = slices.DeleteFunc(s.watchers, func(v *settlement) bool { return v == entry })
	}
}
func (s *Service) Register(flow Flow) (func(), error) {
	if _, e := ParseKey(string(flow.Key)); e != nil {
		return nil, e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.flows[flow.Key] != nil {
		return nil, ErrDuplicateFlow
	}
	if len(flow.Methods) == 0 || flow.Run == nil {
		return nil, ErrUnknownMethod
	}
	flow.Methods = slices.Clone(flow.Methods)
	s.flows[flow.Key] = &flow
	s.order = append(s.order, flow.Key)
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.flows[flow.Key] != &flow {
			return
		}
		delete(s.flows, flow.Key)
		s.order = slices.DeleteFunc(s.order, func(k Key) bool { return k == flow.Key })
		s.cancelLocked(flow.Key)
	}, nil
}
func (s *Service) describeLocked(key Key) (Description, bool) {
	f := s.flows[key]
	if f == nil {
		return Description{}, false
	}
	return Description{key, f.Label, slices.Clone(f.Methods), s.running[key] != nil}, true
}
func (s *Service) Describe(key Key) (Description, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.describeLocked(key)
}
func (s *Service) List() []Description {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Description
	for _, k := range s.order {
		v, _ := s.describeLocked(k)
		out = append(out, v)
	}
	return out
}
func (s *Service) cancelLocked(key Key) {
	if a := s.running[key]; a != nil && !a.committing {
		a.stop()
	}
}
func (s *Service) Cancel(key Key) { s.mu.Lock(); defer s.mu.Unlock(); s.cancelLocked(key) }

type Attempt struct {
	Method      string
	key         Key
	service     *Service
	caller      context.Context
	ctx         context.Context
	stop        context.CancelFunc
	committing  bool
	interaction Interaction
}

func (a *Attempt) Context() context.Context { return a.ctx }
func (a *Attempt) Notify(n Notice) {
	if a.interaction.Notify != nil && a.ctx.Err() == nil {
		safely(func() { a.interaction.Notify(n) })
	}
}
func (a *Attempt) Prompt(p Prompt) (string, error) {
	if e := a.ctx.Err(); e != nil {
		return "", e
	}
	if a.interaction.Prompt == nil {
		return "", ErrDeclined
	}
	return a.interaction.Prompt(a.ctx, p)
}
func (a *Attempt) Commit(value Record) error {
	s := a.service
	s.mu.Lock()
	if s.running[a.key] != a || a.ctx.Err() != nil || !a.committing && a.caller.Err() != nil {
		s.mu.Unlock()
		return ErrInactive
	}
	a.committing = true
	s.mu.Unlock()
	return s.store.Set(a.key, value)
}
func (s *Service) Begin(ctx context.Context, key Key, method string, interaction Interaction) (string, error) {
	s.mu.Lock()
	f := s.flows[key]
	if f == nil {
		s.mu.Unlock()
		return "", ErrNoFlow
	}
	if method == "" {
		method = f.Methods[0].ID
	}
	if !slices.ContainsFunc(f.Methods, func(m Method) bool { return m.ID == method }) {
		s.mu.Unlock()
		return "", ErrUnknownMethod
	}
	if s.running[key] != nil {
		s.mu.Unlock()
		return "", ErrInFlight
	}
	if ctx.Err() != nil {
		s.mu.Unlock()
		return Cancelled, nil
	}
	signal, stop := context.WithCancel(context.WithoutCancel(ctx))
	a := &Attempt{Method: method, key: key, service: s, caller: ctx, ctx: signal, stop: stop, interaction: interaction}
	before, _ := s.store.status(key)
	s.running[key] = a
	s.mu.Unlock()
	withdraw := context.AfterFunc(ctx, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.running[key] == a {
			s.cancelLocked(key)
		}
	})
	done := make(chan error, 1)
	go func() {
		defer func() {
			if recover() != nil {
				done <- ErrFlow
			}
		}()
		done <- f.Run(a)
	}()
	var e error
	select {
	case <-signal.Done():
	case e = <-done:
	}
	withdraw()
	s.mu.Lock()
	withdrawn := signal.Err() != nil || !a.committing && ctx.Err() != nil
	// Read completion evidence before another caller can acquire this key.
	after, present := s.store.status(key)
	delete(s.running, key)
	listeners := slices.Clone(s.watchers)
	s.mu.Unlock()
	stop()
	status, err := outcome(withdrawn, e, before != after && present)
	state := status
	if err != nil {
		state = Failed
	}
	for _, l := range listeners {
		safely(func() { l.fn(key, state) })
	}
	return status, err
}
func outcome(withdrawn bool, err error, committed bool) (string, error) {
	if withdrawn || errors.Is(err, ErrDeclined) {
		return Cancelled, nil
	}
	if err != nil {
		return "", err
	}
	if !committed {
		return "", ErrNotCommitted
	}
	return Authorized, nil
}
