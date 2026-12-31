package credentials

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"slices"
	"testing"
)

type routeCase struct {
	Name, Route, URL, Key, Billing, Broken, Result string
	Accepts, Headers, Candidates                   []string
	Account                                        *bool
	Override, Cancel                               bool
}

func TestRoutes(t *testing.T) {
	raw, e := os.ReadFile("../../../tests/fixtures/routes.json")
	if e != nil {
		t.Fatal(e)
	}
	var config struct {
		Refs, Keys [][]any
		Routes     []routeCase
	}
	if e = json.Unmarshal(raw, &config); e != nil {
		t.Fatal(e)
	}
	for _, row := range config.Refs {
		if IsRef(row[0].(string)) != row[1].(bool) {
			t.Fatal("ref")
		}
	}
	for _, row := range config.Keys {
		_, e := ParseKey(row[0].(string))
		if (e == nil) != row[1].(bool) {
			t.Fatal("key")
		}
	}
	for _, row := range config.Routes {
		t.Run(row.Name, func(t *testing.T) { testRoute(t, row) })
	}
}
func testRoute(t *testing.T, c routeCase) {
	const api = "https://catalog.example.invalid/anthropic"
	const member = "https://members.example.invalid/root"
	const source = "DSH_MODEL_SHOP_API_KEY"
	normal := "price" + string(rune('0'+7))
	seen, read, rejects := 0, 0, 0
	rev, abort := context.WithCancel(t.Context())
	defer abort()
	r := NewRouter(func(ref string) string {
		if ref != source {
			t.Fatal("wrong source")
		}
		read++
		return map[string]string{"absent": "", "empty": "  ", "internal": "a b", "unicode": "商品", "": " " + normal + " "}[c.Key]
	}, func(ctx context.Context, endpoint string) (*AccountAccess, error) {
		seen++
		if c.Account != nil && !*c.Account {
			return nil, nil
		}
		return &AccountAccess{Headers: map[string]string{"x-test-source": "account"}, Revoked: rev.Done(), Reject: func() error { rejects++; abort(); return nil }}, nil
	})
	conn := func(kind, route, base string) func() {
		stop, e := r.Connect(kind, route, func() (Connection, error) {
			if c.Broken == kind {
				return Connection{}, errors.New("offline")
			}
			return Connection{BaseURL: base, Reference: source}, nil
		})
		if e != nil {
			t.Fatal(e)
		}
		return stop
	}
	drop := conn(APIKey, "official", api)
	defer conn(Account, "shop", member)()
	if _, e := r.Connect(APIKey, "other", nil); !errors.Is(e, ErrDuplicate) {
		t.Fatal("duplicate")
	}
	if r.RouteKind("shop") != Account || r.RouteKind("other") != "" {
		t.Fatal("route")
	}
	req := Request{Route: c.Route, Accepts: c.Accepts, Billing: c.Billing, URL: c.URL, APIKeyHeaders: c.Headers}
	if req.Accepts == nil {
		req.Accepts = []string{APIKey, Account}
	}
	if c.URL == "" {
		req.Path = "/pick"
	}
	if c.Override {
		req.Connections = map[string]Connection{APIKey: {BaseURL: api, Reference: source}}
	}
	var actual []string
	for _, v := range r.Candidates(req) {
		name := v.Kind
		if v.Unresolved != "" {
			name = "!" + name
		}
		actual = append(actual, name)
	}
	if !slices.Equal(actual, c.Candidates) || read+seen != 0 {
		t.Fatal("unexpected candidate order", actual)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if c.Cancel {
		cancel()
	}
	a, e := r.Authorize(ctx, req)
	result := "none"
	if e != nil {
		result = e.Error()
		if errors.Is(e, context.Canceled) {
			result = "cancelled"
		}
	} else if a != nil {
		result = a.Kind
	}
	if result != c.Result {
		t.Fatal("authorization outcome", result, c.Result)
	}
	if c.Cancel || len(c.Candidates) == 0 {
		if seen+read != 0 {
			t.Fatal("unauthorized lookup")
		}
	}
	if c.Result == "INVALID_CREDENTIAL" && seen != 0 {
		t.Fatal("bad key cannot fall back")
	}
	drop()
	if r.RouteKind("official") != "" {
		t.Fatal("route still attached")
	}
	if a == nil {
		return
	}
	target := c.URL
	if target == "" {
		target = "https://catalog.example.invalid/pick"
		if a.Kind == Account {
			target = "https://members.example.invalid/pick"
		}
	}
	if a.Endpoint != target {
		t.Fatal("endpoint")
	}
	request, _ := http.NewRequest("GET", target, nil)
	if a.Apply(request) != nil {
		t.Fatal("could not bind authorization")
	}
	foreign, _ := http.NewRequest("GET", "https://other.example.invalid/pick", nil)
	if a.Apply(foreign) == nil || len(foreign.Header) != 0 {
		t.Fatal("different destination")
	}
	if a.Kind == Account {
		if e := a.Reject(); e != nil || rejects != 1 {
			t.Fatal("rejection not forwarded")
		}
		select {
		case <-a.Revoked:
		default:
			t.Fatal("not revoked")
		}
		if a.Apply(request) == nil {
			t.Fatal("stale grant")
		}
	} else {
		headers := c.Headers
		if headers == nil {
			headers = []string{"authorization"}
		}
		if len(request.Header) != len(headers) {
			t.Fatal("header count")
		}
		for _, name := range headers {
			expected := normal
			if name == "authorization" {
				expected = "Bearer " + normal
			}
			if request.Header.Get(name) != expected {
				t.Fatal("header mismatch")
			}
		}
	}
}
func TestOrigin(t *testing.T) {
	r := NewRouter(func(string) string { t.Fatal("lookup before validating destination"); return "" }, nil)
	for _, url := range []string{"https://other.example.invalid/", "https://user" + "@api.deepseek.com/", "file:///missing", "https://api.deepseek.com.example.invalid/"} {
		if len(r.Candidates(Request{URL: url, Accepts: []string{APIKey}})) != 0 {
			t.Fatal("invalid origin")
		}
	}
}
