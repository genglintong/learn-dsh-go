package credentials

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
)

const (
	APIKey   = "api-key"
	Account  = "account"
	official = "https://api.deepseek.com"
)

var (
	ErrDuplicate   = errors.New("DUPLICATE_CONNECTION")
	ErrUnresolved  = errors.New("UNRESOLVED_CONNECTION")
	ErrDestination = errors.New("INVALID_DESTINATION")
	ErrRevoked     = errors.New("REVOKED")
)

type Connection struct{ BaseURL, Reference string }
type Request struct {
	Route, Billing         string
	Accepts, APIKeyHeaders []string
	Path, URL              string
	Connections            map[string]Connection
}
type Candidate struct {
	Kind, Endpoint, Reference, Unresolved string
}
type AccountAccess struct {
	Headers map[string]string `json:"-"`
	Revoked <-chan struct{}   `json:"-"`
	Reject  func() error      `json:"-"`
}

func (AccountAccess) String() string   { return "[account access]" }
func (AccountAccess) GoString() string { return "[account access]" }

type Authorization struct {
	Kind, Endpoint, Reference string
	Revoked                   <-chan struct{}
	Reject                    func() error
	headers                   map[string]string
}

func (a *Authorization) String() string   { return "[authorization]" }
func (a *Authorization) GoString() string { return a.String() }
func (a *Authorization) Apply(req *http.Request) error {
	if req == nil || req.URL == nil || req.URL.String() != a.Endpoint || req.Host != "" && req.Host != req.URL.Host {
		return ErrDestination
	}
	select {
	case <-a.Revoked:
		return ErrRevoked
	default:
	}
	if req.Header == nil {
		req.Header = make(http.Header)
	}
	for k, v := range a.headers {
		req.Header.Set(k, v)
	}
	return nil
}

type connectionSlot struct {
	kind, route string
	read        func() (Connection, error)
}
type ResolveAccount func(context.Context, string) (*AccountAccess, error)
type Router struct {
	mu      sync.RWMutex
	slots   []*connectionSlot
	lookup  func(string) string
	account ResolveAccount
}

func NewRouter(lookup func(string) string, account ResolveAccount) *Router {
	if lookup == nil {
		lookup = func(string) string { return "" }
	}
	return &Router{lookup: lookup, account: account}
}
func (r *Router) Connect(kind, route string, read func() (Connection, error)) (func(), error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.slots {
		if s.kind == kind {
			return nil, ErrDuplicate
		}
	}
	if kind != APIKey && kind != Account || route == "" || read == nil {
		return nil, ErrUnresolved
	}
	slot := &connectionSlot{kind, route, read}
	r.slots = append(r.slots, slot)
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.slots = slices.DeleteFunc(r.slots, func(x *connectionSlot) bool { return x == slot })
	}, nil
}
func (r *Router) connections() []*connectionSlot {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return slices.Clone(r.slots)
}
func kindFor(slots []*connectionSlot, route string) string {
	for _, s := range slots {
		if s.route == route {
			return s.kind
		}
	}
	return ""
}
func (r *Router) RouteKind(route string) string { return kindFor(r.connections(), route) }
func order(billing, routeKind string) []string {
	if billing != "" && billing != "auto" {
		return []string{billing}
	}
	switch routeKind {
	case Account:
		return []string{Account, APIKey}
	case APIKey:
		return []string{APIKey}
	default:
		return []string{APIKey, Account}
	}
}
func originOf(raw string) (string, bool) {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" && u.Scheme != "http" || u.Hostname() == "" || u.User != nil {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if (port == "443" && u.Scheme == "https") || (port == "80" && u.Scheme == "http") {
		port = ""
	}
	if port != "" {
		host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return u.Scheme + "://" + host, true
}
func (r *Router) deployment(kind string, q Request, slots []*connectionSlot) (Connection, string) {
	if override, ok := q.Connections[kind]; ok {
		return override, ""
	}
	for _, slot := range slots {
		if slot.kind == kind {
			value, e := slot.read()
			if e != nil {
				return Connection{}, "connection"
			}
			return value, ""
		}
	}
	if kind == Account {
		if base := r.lookup("DEEPSEEK_BASE_URL"); base != "" {
			if _, ok := originOf(base); !ok {
				return Connection{}, "deployment"
			}
			return Connection{BaseURL: base}, ""
		}
	}
	return Connection{BaseURL: official}, ""
}

// Snapshot deployment facts before resolving a credential. No value crosses
// an origin boundary, even when several deployments share the same host.
func (r *Router) Candidates(q Request) []Candidate {
	slots := r.connections()
	var choices []Candidate
	for _, kind := range order(q.Billing, kindFor(slots, q.Route)) {
		if kind != APIKey && kind != Account || !slices.Contains(q.Accepts, kind) {
			continue
		}
		base, bad := r.deployment(kind, q, slots)
		origin, ok := originOf(base.BaseURL)
		if !ok && bad == "" {
			bad = "connection"
		}
		if bad != "" {
			choices = append(choices, Candidate{Kind: kind, Unresolved: bad})
			continue
		}
		endpoint := q.URL
		if q.Path != "" {
			if !strings.HasPrefix(q.Path, "/") || q.URL != "" {
				continue
			}
			endpoint = origin + q.Path
		}
		if dest, ok := originOf(endpoint); !ok || dest != origin {
			continue
		}
		c := Candidate{Kind: kind, Endpoint: endpoint}
		if kind == APIKey {
			c.Reference = base.Reference
			if c.Reference == "" {
				c.Reference = DefaultRef
			}
			if !IsRef(c.Reference) {
				c.Unresolved = "connection"
			}
		}
		choices = append(choices, c)
	}
	return choices
}
func (r *Router) Authorize(ctx context.Context, q Request) (*Authorization, error) {
	for _, c := range r.Candidates(q) {
		if c.Unresolved != "" {
			return nil, ErrUnresolved
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		a := &Authorization{Kind: c.Kind, Endpoint: c.Endpoint, Reference: c.Reference}
		if c.Kind == Account {
			if r.account == nil {
				continue
			}
			access, err := r.account(ctx, c.Endpoint)
			if err != nil {
				return nil, err
			}
			if access == nil {
				continue
			}
			a.headers = make(map[string]string, len(access.Headers))
			for k, v := range access.Headers {
				a.headers[k] = v
			}
			a.Reject, a.Revoked = access.Reject, access.Revoked
			return a, nil
		}
		raw := r.lookup(c.Reference)
		if raw == "" {
			continue
		}
		value, err := Normalize(raw)
		if err != nil {
			return nil, err
		}
		a.headers = map[string]string{}
		keys := q.APIKeyHeaders
		if keys == nil {
			keys = []string{"authorization"}
		}
		for _, k := range keys {
			switch k {
			case "authorization":
				a.headers[k] = "Bearer " + value
			case "x-api-key":
				a.headers[k] = value
			default:
				return nil, ErrInvalid
			}
		}
		return a, nil
	}
	return nil, nil
}
