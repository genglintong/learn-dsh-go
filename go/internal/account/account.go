package account

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"dsh-lesson/internal/credentials"
)

const (
	key       credentials.Key = "deepseek-account-platform/default"
	deviceKey credentials.Key = "deepseek-account-platform/device"
)

type grant struct {
	Version int    `json:"version"`
	Token   string `json:"token"`
	Issuer  string `json:"issuer"`
}

func (grant) String() string   { return "[account grant]" }
func (grant) GoString() string { return "[account grant]" }
func usable(raw string) bool {
	if raw == "" {
		return false
	}
	for i := range len(raw) {
		if raw[i] < 33 || raw[i] > 126 {
			return false
		}
	}
	return true
}
func readGrant(store *credentials.Store) (grant, error) {
	rec, ok := store.Read(key)
	if !ok {
		return grant{}, nil
	}
	var g grant
	if rec.Kind != credentials.Grant || json.Unmarshal(rec.Payload, &g) != nil || g.Version != 1 || !usable(g.Token) {
		return grant{}, ErrStorage
	}
	if _, e := originURL(g.Issuer); e != nil {
		return grant{}, ErrStorage
	}
	return g, nil
}

// The lifecycle lock orders start, cancellation, expiry, sign-out and close.
// HTTP requests and the authorization worker never need it to settle.
type Service struct {
	lifecycle, mu       sync.Mutex
	platform            *platform
	store               *credentials.Store
	authorization       *credentials.Service
	detach, unsubscribe func()
	ownsStore           bool
	background, details context.Context
	stop, cancelDetails context.CancelFunc
	tasks               sync.WaitGroup
	closed, removing    bool
	revoked             chan struct{}
	attempt             *attempt
	cache               *profileSnapshot
	watchers            map[*watcher]struct{}
	reports             map[*report]struct{}
}

func Open(config Config) (*Service, error) {
	store := credentials.NewStore()
	s, e := Attach(config, store, credentials.NewService(store))
	if e != nil {
		store.Close()
		return nil, e
	}
	s.ownsStore = true
	return s, nil
}

// Attach allows several host services to share the same in-process records.
func Attach(config Config, store *credentials.Store, authorization *credentials.Service) (*Service, error) {
	p, e := newPlatform(config)
	if e != nil {
		return nil, e
	}
	if store == nil || authorization == nil {
		return nil, ErrStorage
	}
	g, e := readGrant(store)
	if e != nil {
		return nil, e
	}
	s := &Service{platform: p, store: store, authorization: authorization, revoked: make(chan struct{}), watchers: map[*watcher]struct{}{}, reports: map[*report]struct{}{}}
	s.detach, e = authorization.Register(credentials.Flow{Key: key, Label: "DeepSeek", Methods: []credentials.Method{{ID: "browser", Label: "DeepSeek"}}, Run: s.run})
	if e != nil {
		return nil, e
	}
	if g.Token != "" && g.Issuer != p.config.PlatformOrigin {
		if e := store.Delete(key); e != nil {
			s.detach()
			return nil, ErrStorage
		}
	}
	s.background, s.stop = context.WithCancel(context.Background())
	s.details, s.cancelDetails = context.WithCancel(s.background)
	s.unsubscribe = store.Subscribe(func(k credentials.Key) {
		if k != key {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.cancelDetails()
		s.details, s.cancelDetails = context.WithCancel(s.background)
		s.cache = nil
		s.changed("credentials-changed")
	})
	return s, nil
}

type State struct {
	Status  string       `json:"status"`
	Attempt *AttemptView `json:"attempt"`
	Links   Links        `json:"links"`
}
type Links struct {
	UsageURL string `json:"usageUrl"`
	TopUpURL string `json:"topUpUrl"`
}
type AttemptView struct {
	ID           string `json:"id"`
	Phase        string `json:"phase"`
	AuthorizeURL string `json:"authorizeUrl,omitempty"`
	ExpiresAt    int64  `json:"expiresAt,omitempty"`
	ErrorCode    string `json:"errorCode,omitempty"`
}

func (AttemptView) String() string   { return "[account attempt]" }
func (AttemptView) GoString() string { return "[account attempt]" }
func (s *Service) State() (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stateLocked()
}
func (s *Service) stateLocked() (State, error) {
	g, e := readGrant(s.store)
	if e != nil {
		return State{}, e
	}
	origin := s.platform.config.PlatformOrigin
	state := State{Status: "signed-out", Links: Links{origin + "/usage", origin + "/top_up"}}
	if g.Token != "" {
		state.Status = "credential-stored"
	}
	if a := s.attempt; a != nil && (g.Token != "" || a.view.Phase != "succeeded") {
		v := a.view
		state.Attempt = &v
	}
	return state, nil
}
func (s *Service) ResolveRequestCredential(ctx context.Context, raw string) (*credentials.AccountAccess, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	target, e := originURL(raw)
	if e != nil || s.closed || s.removing || target.Scheme+"://"+target.Host != s.platform.config.InferenceOrigin {
		return nil, nil
	}
	g, e := readGrant(s.store)
	if e != nil {
		return nil, e
	}
	if g.Token == "" || strings.HasPrefix(g.Token, "dsh_mock_") || g.Issuer != s.platform.config.PlatformOrigin {
		return nil, nil
	}
	u, _ := originURL(g.Issuer)
	if s.platform.config.InferenceOrigin == official && local(u.Hostname()) {
		return nil, nil
	}
	epoch := s.details
	return &credentials.AccountAccess{Headers: map[string]string{Header: g.Token}, Revoked: s.revoked,
		Reject: func() error { _, e := s.remove(Client{}, epoch, g.Token); return e }}, nil
}
func (s *Service) SignOut(client Client) (State, error) { return s.remove(client, nil, "") }
func (s *Service) matches(epoch context.Context, token string) (grant, bool, error) {
	g, e := readGrant(s.store)
	if e != nil {
		return grant{}, false, e
	}
	if g.Token != "" && g.Issuer != s.platform.config.PlatformOrigin {
		return grant{}, false, ErrProtocol
	}
	return g, epoch == nil || s.details == epoch && token == g.Token && token != "", nil
}
func (s *Service) remove(client Client, epoch context.Context, token string) (State, error) {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return State{}, ErrProtocol
	}
	_, ok, e := s.matches(epoch, token)
	if e != nil || !ok {
		s.mu.Unlock()
		if e != nil {
			return State{}, e
		}
		return s.State()
	}
	s.removing = true
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.removing = false; s.mu.Unlock() }()
	s.cancelActive("")
	s.mu.Lock()
	g, ok, e := s.matches(epoch, token)
	s.mu.Unlock()
	if e != nil {
		return State{}, e
	}
	if !ok {
		return s.State()
	}
	if g.Token != "" {
		if err := s.store.Delete(key); err != nil {
			return State{}, ErrStorage
		}
		if epoch == nil {
			s.tasks.Go(func() { s.revoke(client, g.Token) })
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attempt = nil
	s.endTasks()
	close(s.revoked)
	s.revoked = make(chan struct{})
	if epoch != nil {
		s.changed("session-expired")
	}
	s.changed("snapshot")
	return s.stateLocked()
}
func (s *Service) revoke(client Client, token string) {
	for n := 0; n <= s.platform.retries; n++ {
		if n > 0 {
			select {
			case <-s.background.Done():
				return
			case <-time.After(s.platform.config.LogoutRetryDelay << (n - 1)):
			}
		}
		if s.background.Err() != nil {
			return
		}
		if _, e := s.platform.request(s.background, client, "POST", "/auth-api/v0/users/logout", token, nil); e == nil {
			return
		}
	}
}
func (s *Service) Close() {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.cache = nil
	s.endTasks()
	close(s.revoked)
	s.mu.Unlock()
	s.stop()
	s.cancelActive("")
	s.tasks.Wait()
	s.detach()
	s.unsubscribe()
	if s.ownsStore {
		s.store.Close()
	}
	s.mu.Lock()
	s.attempt = nil
	clear(s.reports)
	s.mu.Unlock()
}
