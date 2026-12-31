package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"

	"dsh-lesson/internal/credentials"
)

const callbackPath = "/oauth/callback"

type loginKey struct{}
type attempt struct {
	view                              AttemptView
	origin, source, state, completion string
	client                            Client
	ctx                               context.Context
	cancel                            context.CancelFunc
	code                              chan string
	done, worker                      chan struct{}
	claimed                           bool
	initial                           *profileSnapshot
}

func randomString() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func uuid() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func active(phase string) bool {
	switch phase {
	case "initializing", "waiting-browser", "exchanging", "committing":
		return true
	}
	return false
}
func (s *Service) StartSignIn(client Client, callbackOrigin, source string) (State, error) {
	origin, e := loginOrigin(callbackOrigin)
	if e != nil || source != "web" && source != "desktop" {
		return State{}, ErrProtocol
	}
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return State{}, ErrProtocol
	}
	if a := s.attempt; a != nil && active(a.view.Phase) {
		return s.stateLocked()
	}
	a := &attempt{origin: origin, client: client, source: source, state: randomString(), view: AttemptView{ID: uuid(), Phase: "initializing"}, done: make(chan struct{}), code: make(chan string, 1)}
	a.ctx, a.cancel = context.WithCancel(context.WithValue(context.Background(), loginKey{}, a))
	s.attempt = a
	s.changed("snapshot")
	s.tasks.Go(func() { s.authorize(a) })
	return s.stateLocked()
}
func (s *Service) CancelSignIn(id string) (State, error) {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	if id != "" {
		s.cancelActive(id)
	}
	return s.State()
}
func (s *Service) cancelActive(id string) {
	s.mu.Lock()
	a := s.attempt
	if a == nil || id != "" && id != a.view.ID {
		s.mu.Unlock()
		return
	}
	if a.view.Phase != "committing" {
		a.cancel()
	}
	s.mu.Unlock()
	<-a.done
}
func (s *Service) authorize(a *attempt) {
	result, e := s.authorization.Begin(a.ctx, key, "browser", credentials.Interaction{})
	// Begin may settle on cancellation while the worker is still cleaning up.
	s.mu.Lock()
	worker := a.worker
	s.mu.Unlock()
	if worker != nil {
		<-worker
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	phase := "succeeded"
	if result == credentials.Cancelled {
		phase = "cancelled"
	} else if e != nil {
		phase = "failed"
		a.view.ErrorCode = ErrProtocol.Error()
		for _, kind := range []error{ErrExpired, ErrNetwork, ErrStorage, ErrNoResponse} {
			if errors.Is(e, kind) {
				a.view.ErrorCode = kind.Error()
			}
		}
		if errors.Is(e, ErrExpired) {
			phase = "expired"
		}
	}
	if phase != "succeeded" {
		a.initial = nil
		a.completion = ""
	}
	a.state = ""
	a.view.Phase = phase
	a.view.AuthorizeURL = ""
	a.cancel()
	close(a.done)
	s.changed("snapshot")
}

// A platform can shorten the host deadline. Compare before converting
// seconds to Duration so a very large lifetime cannot wrap the clock.
func loginDeadline(now, host time.Time, seconds float64) time.Time {
	if !host.After(now) || seconds >= host.Sub(now).Seconds() {
		return host
	}
	if !(seconds > 0) {
		return now
	}
	return now.Add(time.Duration(seconds * float64(time.Second)))
}

func (s *Service) run(auth *credentials.Attempt) (err error) {
	a, _ := auth.Context().Value(loginKey{}).(*attempt)
	s.mu.Lock()
	if a == nil || s.attempt != a || a.ctx.Err() != nil || auth.Context().Err() != nil || a.worker != nil {
		s.mu.Unlock()
		return ErrProtocol
	}
	a.worker = make(chan struct{})
	defer close(a.worker)
	s.mu.Unlock()
	verifier := randomString()
	digest := sha256.Sum256([]byte(verifier))
	redirect := a.origin + callbackPath
	deadline := time.Now().Add(s.platform.config.AttemptTimeout)
	work, stop := context.WithDeadline(auth.Context(), deadline)
	defer stop()
	var init struct {
		URL string  `json:"authorize_url"`
		ID  string  `json:"authorize_id"`
		TTL float64 `json:"expires_in"`
	}
	pending := ""
	defer func() {
		if errors.Is(work.Err(), context.DeadlineExceeded) && err != nil {
			err = ErrExpired
		}
		if pending != "" && (auth.Context().Err() != nil || a.ctx.Err() != nil || err == ErrExpired) && s.background.Err() == nil {
			s.tasks.Go(func() {
				_, _ = s.platform.request(s.background, a.client, "POST", "/auth-api/v0/dsh/auth_cancel", "", map[string]string{"authorize_id": pending, "code_verifier": verifier})
			})
		}
	}()
	data, e := s.platform.request(work, a.client, "POST", "/auth-api/v0/dsh/auth_init", "", map[string]string{
		"code_challenge": base64.RawURLEncoding.EncodeToString(digest[:]), "code_challenge_method": "S256", "state": a.state,
		"redirect_uri": redirect, "locale": a.client.language(), "login_source": a.source})
	if e != nil {
		return e
	}
	if json.Unmarshal(data, &init) != nil || init.ID == "" || init.TTL <= 0 {
		return ErrProtocol
	}
	cfg := s.platform.config
	browser, e := browserURL(init.URL, cfg.PlatformOrigin, "/dsh/authorize", cfg.RewriteBrowserOrigin)
	if e != nil {
		return e
	}
	pending = init.ID
	if end := loginDeadline(time.Now(), deadline, init.TTL); end.Before(deadline) {
		deadline = end
		var expire context.CancelFunc
		work, expire = context.WithDeadline(work, deadline)
		// Observe the shorter deadline before releasing its timer.
		defer func() {
			if err != nil && errors.Is(work.Err(), context.DeadlineExceeded) {
				err = ErrExpired
			}
			expire()
		}()
	}
	s.mu.Lock()
	a.view.Phase, a.view.AuthorizeURL, a.view.ExpiresAt = "waiting-browser", browser, deadline.UnixMilli()
	s.changed("snapshot")
	s.mu.Unlock()
	var code string
	select {
	case code = <-a.code:
	case <-work.Done():
		return work.Err()
	}
	if work.Err() != nil {
		return work.Err()
	}
	s.mu.Lock()
	a.view.Phase, a.view.AuthorizeURL = "exchanging", ""
	s.changed("snapshot")
	s.mu.Unlock()
	device, e := s.device()
	if e != nil {
		return e
	}
	osName, arch := runtime.GOOS, runtime.GOARCH
	if osName == "windows" {
		osName = "win32"
	}
	if arch == "amd64" {
		arch = "x64"
	}
	data, e = s.platform.request(work, a.client, "POST", "/auth-api/v0/dsh/auth_exchange", "", map[string]string{
		"code": code, "code_verifier": verifier, "redirect_uri": redirect, "device_id": device,
		"device_model": osName + "-" + arch, "os_version": osName})
	if e != nil {
		return e
	}
	var response struct {
		Token string          `json:"token"`
		URL   string          `json:"authorized_url"`
		User  json.RawMessage `json:"user"`
	}
	if json.Unmarshal(data, &response) != nil || !usable(response.Token) {
		return ErrProtocol
	}
	completion, e := browserURL(response.URL, cfg.PlatformOrigin, "/dsh/authorized", cfg.RewriteBrowserOrigin)
	if e != nil {
		return e
	}
	u, _ := url.Parse(completion)
	q := u.Query()
	q.Set("login_source", a.source)
	u.RawQuery = q.Encode()
	payload, _ := json.Marshal(grant{1, response.Token, cfg.PlatformOrigin})
	s.mu.Lock()
	if work.Err() != nil || a.ctx.Err() != nil || !time.Now().Before(deadline) {
		s.mu.Unlock()
		return ErrExpired
	}
	a.view.Phase = "committing"
	a.completion = u.String()
	if user, ok := parseProfile(response.User); ok {
		a.initial = &profileSnapshot{response.Token, user}
	}
	pending = ""
	s.changed("snapshot")
	s.mu.Unlock()
	if e = auth.Commit(credentials.Record{Kind: credentials.Grant, Payload: payload}); e != nil {
		return ErrStorage
	}
	return nil
}
func (s *Service) device() (string, error) {
	var v struct {
		ID string `json:"id"`
	}
	e := s.store.Modify(deviceKey, func(record *credentials.Record) (*credentials.Record, error) {
		if record != nil {
			if record.Kind != credentials.Grant || json.Unmarshal(record.Payload, &v) != nil || !validDevice(v.ID) {
				return nil, ErrStorage
			}
			return nil, nil
		}
		v.ID = uuid()
		payload, _ := json.Marshal(v)
		return &credentials.Record{Kind: credentials.Grant, Payload: payload}, nil
	})
	if e != nil {
		return "", ErrStorage
	}
	return v.ID, nil
}
func validDevice(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i, c := range strings.ToLower(id) {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
		} else if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}

// The caller holds Service.mu from checking the query to claiming it.
func callbackStatus(method, query, state string, waiting bool) (string, int) {
	q, e := url.ParseQuery(query)
	if e != nil || method != "GET" || len(q["state"]) != 1 || len(q["code"]) != 1 || q.Get("code") == "" ||
		subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(state)) != 1 {
		return "", http.StatusBadRequest
	}
	if !waiting {
		return "", http.StatusGone
	}
	return q.Get("code"), 0
}

// Callback returns false for a different virtual host or route.
func (s *Service) Callback(w http.ResponseWriter, r *http.Request) bool {
	s.mu.Lock()
	a := s.attempt
	host, e := loginOrigin("http://" + r.Host)
	if a == nil || !active(a.view.Phase) || e != nil || host != a.origin || r.URL.EscapedPath() != callbackPath ||
		r.URL.IsAbs() && (r.URL.Scheme != "http" || r.URL.Host != r.Host || r.URL.User != nil) {
		s.mu.Unlock()
		return false
	}
	w.Header().Set("Cache-Control", "no-store")
	code, status := callbackStatus(r.Method, r.URL.RawQuery, a.state, !a.claimed && a.view.Phase == "waiting-browser" && a.ctx.Err() == nil)
	if status != 0 {
		s.mu.Unlock()
		w.WriteHeader(status)
		return true
	}
	a.claimed = true
	a.code <- code
	s.mu.Unlock()
	<-a.done
	switch {
	case a.view.Phase == "succeeded":
		w.Header().Set("Location", a.completion)
		w.WriteHeader(http.StatusFound)
	case a.view.Phase == "failed" && a.source == "web":
		nonce := randomString()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+nonce+"'; frame-ancestors 'none'")
		message := "Sign-in failed. Close this tab and try again."
		if a.client.language() == "zh_CN" {
			message = "登录失败，请关闭此标签页并在原页面重试。"
		}
		fmt.Fprintf(w, "<!doctype html><meta charset=utf-8><p>%s</p><script nonce=%q>window.close()</script>", message, nonce)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
	return true
}
