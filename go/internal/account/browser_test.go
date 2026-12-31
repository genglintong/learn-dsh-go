package account

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"dsh-lesson/internal/credentials"
)

func TestBrowserGrant(t *testing.T) {
	for _, mode := range []string{"accept", "commit", "withdraw", "wrong-host", "desktop-failure"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			type challenge struct {
				URL    string `json:"redirect_uri"`
				State  string `json:"state"`
				Digest string `json:"code_challenge"`
			}
			init := make(chan challenge, 1)
			expected := make(chan string, 1)
			start := make(chan struct{})
			release := make(chan struct{})
			unlock := sync.OnceFunc(func() { close(release) })
			code := randomString()
			exchange := randomString()
			endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				origin := "http://" + r.Host
				data := map[string]any{}
				switch r.URL.Path {
				case "/models":
					if r.Method != "GET" || r.Header.Get(Header) != exchange || r.Header.Get("x-api-key") != "" {
						t.Error("directory authorization")
					}
					_, _ = w.Write([]byte(`{"data":[{"id":"shop","client_requirements":{"deepseek-harness":{"min_version":"0.1.0"}},"api_capabilities":{"anthropic_messages":{}}}]}`))
					return
				case "/auth-api/v0/dsh/auth_init":
					var input challenge
					if json.NewDecoder(r.Body).Decode(&input) != nil {
						t.Error("init")
						return
					}
					expected <- input.Digest
					init <- input
					data = map[string]any{"authorize_url": origin + "/dsh/authorize", "authorize_id": randomString(), "expires_in": 30}
				case "/auth-api/v0/dsh/auth_exchange":
					var in map[string]string
					if json.NewDecoder(r.Body).Decode(&in) != nil || in["code"] != code {
						t.Error("exchange")
						return
					}
					digest := sha256.Sum256([]byte(in["code_verifier"]))
					if base64.RawURLEncoding.EncodeToString(digest[:]) != <-expected {
						t.Error("challenge")
						return
					}
					if mode == "withdraw" {
						close(start)
						select {
						case <-release:
						case <-r.Context().Done():
							return
						case <-ctx.Done():
							return
						}
					}
					path := "/dsh/authorized"
					if mode == "desktop-failure" {
						path = "/other"
					}
					data = map[string]any{"token": exchange, "authorized_url": origin + path}
				case "/auth-api/v0/dsh/auth_cancel":
				default:
					t.Error("unexpected request")
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"biz_code": 0, "biz_data": data}})
			}))
			defer endpoint.Close()
			s, e := Open(Config{PlatformOrigin: endpoint.URL, InferenceOrigin: endpoint.URL, AllowLoopbackHTTP: true})
			if e != nil {
				t.Fatal("open")
			}
			defer s.Close()
			if mode == "commit" {
				s.store.Subscribe(func(k credentials.Key) {
					if k == key {
						close(start)
						select {
						case <-release:
						case <-ctx.Done():
						}
					}
				})
			}
			listener := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !s.Callback(w, r) {
					w.WriteHeader(404)
				}
			}))
			defer listener.Close()
			defer unlock()
			source := "web"
			if mode == "desktop-failure" {
				source = "desktop"
			}
			state, e := s.StartSignIn(Client{}, listener.URL, source)
			if e != nil || state.Attempt == nil {
				t.Fatal("start")
			}
			for update, err := range s.Watch(ctx, false) {
				if err != nil || update.State.Attempt == nil {
					t.Fatal("watch")
				}
				if update.State.Attempt.Phase == "waiting-browser" {
					break
				}
			}
			var request challenge
			select {
			case request = <-init:
			case <-ctx.Done():
				t.Fatal("no challenge")
			}
			if request.URL != listener.URL+callbackPath {
				t.Fatal("redirect")
			}
			requestURL := request.URL + "?" + url.Values{"state": {request.State}, "code": {code}}.Encode()
			visit := func(other bool) int {
				req, err := http.NewRequestWithContext(ctx, "GET", requestURL, nil)
				if err != nil {
					return 0
				}
				if other {
					req.Host = "localhost:1234"
				}
				resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
				if err != nil {
					return 0
				}
				defer resp.Body.Close()
				return resp.StatusCode
			}
			if mode == "wrong-host" && visit(true) != 404 {
				t.Fatal("host gate")
			}
			result := make(chan int, 1)
			go func() { result <- visit(false) }()
			want, phase := 302, "succeeded"
			if mode == "commit" || mode == "withdraw" {
				select {
				case <-start:
				case <-ctx.Done():
					t.Fatal("exchange never reached barrier")
				}
				cancelled := make(chan State, 1)
				go func() { st, _ := s.CancelSignIn(state.Attempt.ID); cancelled <- st }()
				if mode == "commit" {
					current, e := s.State()
					if e != nil || current.Attempt.Phase != "committing" {
						t.Fatal("premature transition")
					}
					unlock()
				} else {
					want, phase = 204, "cancelled"
				}
				select {
				case st := <-cancelled:
					if st.Attempt == nil || st.Attempt.Phase != phase {
						t.Fatal("cancel settlement")
					}
				case <-ctx.Done():
					t.Fatal("cancel hung")
				}
				unlock()
			}
			if mode == "desktop-failure" {
				want, phase = 204, "failed"
			}
			if got := <-result; got != want {
				t.Fatal("HTTP status", got)
			}
			final, e := s.State()
			if e != nil || final.Attempt == nil || final.Attempt.Phase != phase || final.Attempt.AuthorizeURL != "" {
				t.Fatal("terminal state")
			}
			access, e := s.ResolveRequestCredential(ctx, endpoint.URL+"/messages")
			if e != nil || (access != nil) != (phase == "succeeded") {
				t.Fatal("credential state")
			}
			if access != nil && access.Headers[Header] != exchange {
				t.Fatal("wrong header")
			}
			if mode == "accept" {
				cfg, _ := ParseProvider(nil)
				route, e := NewProvider(s, endpoint.URL+"/anthropic", cfg)
				if e != nil {
					t.Fatal("deployment")
				}
				defer route.Close()
				if list, e := route.Directory(ctx); e != nil || len(list) != 1 || list[0]["id"] != "shop" {
					t.Fatal("browser grant not resolved for listing")
				}
				task, finish := route.BindTask(ctx)
				defer finish()
				if !s.HasRunningAccountTasks() {
					t.Fatal("missing task report")
				}
				issued, selected, why := route.Prepare(task, "shop", endpoint.URL+"/anthropic/v1/messages")
				if selected.ID != "shop" || issued == nil || issued.Headers[Header] != exchange || why != "" {
					t.Fatal("browser grant was not used")
				}
				if issued.Reject() != nil || s.HasRunningAccountTasks() || !errors.Is(context.Cause(task), ErrSignedOut) {
					t.Fatal("rejected task survived")
				}
				if list, e := route.Directory(ctx); e != nil || len(list) > 0 {
					t.Fatal("old catalog survived")
				}
			}
			t.Log("browser", want, "phase", phase, "state", final.Status)
		})
	}
}

func TestGrantSelection(t *testing.T) {
	store := credentials.NewStore()
	defer store.Close()
	service := credentials.NewService(store)
	write := func(token, issuer string) {
		b, _ := json.Marshal(grant{1, token, issuer})
		if store.Set(key, credentials.Record{Kind: credentials.Grant, Payload: b}) != nil {
			t.Fatal("storage")
		}
	}
	write(randomString(), "https://previous.invalid")
	s, e := Attach(Config{}, store, service)
	if e != nil {
		t.Fatal("attach")
	}
	if _, found := store.Read(key); found {
		t.Fatal("foreign grant survived")
	}
	write("dsh_mock_"+randomString(), s.platform.config.PlatformOrigin)
	if a, e := s.ResolveRequestCredential(t.Context(), official+"/v1"); a != nil || e != nil {
		t.Fatal("simulated grant released")
	}
	s.Close()
	write(randomString(), "http://127.0.0.1:1234")
	s, e = Attach(Config{PlatformOrigin: "http://127.0.0.1:1234", AllowLoopbackHTTP: true}, store, service)
	if e != nil {
		t.Fatal("reattach")
	}
	defer s.Close()
	if a, e := s.ResolveRequestCredential(t.Context(), official+"/v1"); a != nil || e != nil {
		t.Fatal("loopback issuer released")
	}
}
