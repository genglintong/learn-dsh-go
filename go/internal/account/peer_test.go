package account

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"dsh-lesson/internal/credentials"
)

func TestPlatformSessionOriginIsImmutable(t *testing.T) {
	s, e := Open(Config{})
	if e != nil {
		t.Fatal("open")
	}
	defer s.Close()
	b, _ := json.Marshal(grant{1, randomString(), s.platform.config.PlatformOrigin})
	if e := s.store.Set(key, credentials.Record{Kind: credentials.Grant, Payload: b}); e != nil {
		t.Fatal("set")
	}
	p, e := s.GetPlatformSession()
	if e != nil || p == nil {
		t.Fatal("read")
	}
	different := "https://example.invalid"
	req, _ := http.NewRequest("GET", different+"/", nil)
	if p.Apply(req) == nil || len(req.Header) != 0 {
		t.Fatal("origin is editable")
	}
}

func TestAccountIsOpaque(t *testing.T) {
	s, e := Open(Config{})
	if e != nil {
		t.Fatal("open")
	}
	defer s.Close()
	g := grant{1, randomString(), s.platform.config.PlatformOrigin}
	b, _ := json.Marshal(g)
	record := credentials.Record{Kind: credentials.Grant, Payload: b}
	if e := s.store.Set(key, record); e != nil {
		t.Fatal("set")
	}
	access, e := s.ResolveRequestCredential(context.Background(), official)
	if e != nil || access == nil {
		t.Fatal("access")
	}
	p, _ := s.GetPlatformSession()
	for _, obj := range []any{record, access, p} {
		visible, e := json.Marshal(obj)
		if e != nil || strings.Contains(string(visible), g.Token) || strings.Contains(fmt.Sprintf("%#v %v", obj, obj), g.Token) {
			t.Fatal("sensitive diagnostic")
		}
	}
}

// The JavaScript fixture compiles this test as a peer and issues named actions.
// Only comparisons and public state names may cross this boundary.
func TestAccountPeer(t *testing.T) {
	origin, harness := os.Getenv("DSH_TEST_ACCOUNT_URL"), os.Getenv("DSH_TEST_NOTICE_URL")
	if origin == "" || harness == "" {
		return
	}
	if !loopback.MatchString(origin) || !loopback.MatchString(harness) {
		t.Fatal("require loopback")
	}
	retry := 2
	s, e := Open(Config{PlatformOrigin: origin, HarnessOrigin: harness, InferenceOrigin: origin, AllowLoopbackHTTP: true, DesktopPlatform: "darwin", LogoutMaxRetries: &retry, LogoutRetryDelay: 10 * time.Millisecond})
	if e != nil {
		t.Fatal("open")
	}
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.Callback(w, r) {
			http.NotFound(w, r)
		}
	}))
	defer h.Close()
	defer s.Close()
	c := Client{"1.2.3", "zh-Hans", 28800}
	ctx := context.Background()
	var access *credentials.AccountAccess
	watch, stop := context.WithCancel(ctx)
	defer stop()
	next, finish := iter.Pull2(s.Watch(watch, false))
	defer finish()
	late := make(chan bool, 1)
	expired := make(chan string, 1)
	act := func(cmd string) any {
		state, e := s.State()
		if e != nil {
			return false
		}
		switch cmd {
		case "watch":
			first, err, ok := next()
			go func() {
				for kind := range s.WatchExpiry(watch) {
					expired <- kind
					return
				}
			}()
			for {
				s.mu.Lock()
				ready := len(s.watchers) == 2
				s.mu.Unlock()
				if ready {
					break
				}
				runtime.Gosched()
			}
			off := s.RegisterRunningTaskReport(func() bool { return true })
			busy := s.HasRunningAccountTasks()
			off()
			off()
			return ok && err == nil && first.Type == "snapshot" && first.State.Status == "signed-out" && busy && !s.HasRunningAccountTasks()
		case "observer":
			update, err, ok := next()
			return ok && err == nil && update.Type == "credentials-changed" && update.State.Status == "credential-stored"
		case "expiry-event":
			return <-expired == "session-expired"
		case "identity":
			identity, err := s.GetDeviceIdentity()
			host, e := s.GetPlatformSession()
			return err == nil && identity.DeviceID != "" && identity.OSVersion != "" && identity.UserID == "" && e == nil && host != nil && host.Origin() == origin && host.UserID == "" && host.headers.Get("x-client-version") == ""
		case "read-later":
			go func() { b, e := s.GetBalance(ctx, c); late <- b == nil && e == nil }()
			return true
		case "dropped":
			return <-late
		case "state":
			info := map[string]string{"status": state.Status}
			if state.Attempt != nil {
				info["phase"] = state.Attempt.Phase
				info["error"] = state.Attempt.ErrorCode
			}
			return info
		case "origin":
			for _, bad := range []string{"http://127.0.0.1", "http://localhost:0", h.URL + "/other", "https://localhost:1234", "http://example.invalid:5000"} {
				if _, e := s.StartSignIn(c, bad, "web"); e == nil {
					return false
				}
			}
			return true
		case "missing":
			p, _ := s.GetProfile(ctx, c)
			b, _ := s.GetBalance(ctx, c)
			return p == nil && b == nil
		case "start":
			_, e := s.StartSignIn(c, h.URL, "web")
			return e == nil
		case "duplicate":
			b, e := s.StartSignIn(c, h.URL, "web")
			after, _ := s.CancelSignIn("other")
			return e == nil && b.Attempt.ID == state.Attempt.ID && b.Attempt.AuthorizeURL == origin+"/dsh/authorize?ok=1" && b.Attempt.Phase == "waiting-browser" && after.Attempt.ID == state.Attempt.ID
		case "cancel":
			_, e := s.CancelSignIn(state.Attempt.ID)
			return e == nil
		case "access":
			access, e = s.ResolveRequestCredential(ctx, origin+"/v1/messages")
			foreign, _ := s.ResolveRequestCredential(ctx, harness+"/v1/messages")
			if access == nil || e != nil || foreign != nil || access.Headers[Header] == "" {
				return false
			}
			select {
			case <-access.Revoked:
				return false
			default:
				return true
			}
		case "profile":
			p, _ := s.GetProfile(ctx, c)
			if p == nil {
				return "none"
			}
			if p.Status != "ready" || p.Value.Contact == nil {
				return "failed"
			}
			switch *p.Value.Contact {
			case "first":
				return "initial"
			case "fallback":
				return "live"
			}
			return "other"
		case "balance":
			b, _ := s.GetBalance(ctx, c)
			if b == nil {
				return "none"
			}
			if b.Status == "failed" {
				return "failed"
			}
			if b.Value[0].Balance == "1.00000000000000001" && b.BonusWallets[0].Balance == "-.5e-2" {
				return "exact"
			}
			return "other"
		case "notices":
			batch, e := s.GetNotifications(ctx, c)
			n, err := s.GetNotificationContent(ctx, "n +&?", c)
			if e != nil || err != nil || batch == nil || n == nil || len(batch.Notifications) != 1 || batch.NextPollAfterSeconds != .5 || len(n.Actions) != 2 || string(n.Data) != `{"count":1}` {
				return false
			}
			ok, err := s.ReportNotificationEvent(ctx, n.ID, "dismissed", c)
			return ok && err == nil
		case "wrong-id":
			_, e := s.GetNotificationContent(ctx, "n +&?", c)
			return e == ErrProtocol
		case "limit":
			_, e := s.GetNotifications(ctx, c)
			return e == ErrProtocol
		case "reject-old":
			return access.Reject() == nil
		case "signout":
			done := make(chan struct{})
			go func() { _, _ = s.SignOut(c); close(done) }()
			_, _ = s.SignOut(c)
			<-done
			fallthrough
		case "expired":
			a, _ := s.ResolveRequestCredential(ctx, origin+"/v1/messages")
			state, _ := s.State()
			select {
			case <-access.Revoked:
				return state.Status == "signed-out" && a == nil
			default:
				return false
			}
		}
		return false
	}
	in := bufio.NewScanner(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	for in.Scan() {
		if e := out.Encode(act(in.Text())); e != nil {
			t.Fatal("peer output")
		}
	}
}
