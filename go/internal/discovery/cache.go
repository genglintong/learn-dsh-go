package discovery

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"sync"
	"time"
)

var (
	ErrTransport = errors.New("TRANSPORT")
	ErrStatus    = errors.New("HTTP_ERROR")
)

type Settings struct {
	URL     string
	Timeout time.Duration
	MaxAge  time.Duration
}
type Headers map[string]string

func (Headers) String() string   { return "[headers]" }
func (Headers) GoString() string { return "[headers]" }

type Dependencies struct {
	Settings      func() *Settings
	Credential    func(context.Context, string) (Headers, error)
	Load          func(context.Context, string, Headers) (*Listing, error)
	Now           func() time.Time
	Changed, Warn func()
}
type View struct {
	Authenticated bool
	Listing       *Listing
}
type fetch struct {
	cancel context.CancelFunc
	done   chan struct{}
}
type Cache struct {
	deps                           Dependencies
	mu                             sync.Mutex
	group                          sync.WaitGroup
	lifetime                       context.Context
	close                          context.CancelFunc
	auth, settled, failing, closed bool
	scope                          [32]byte
	at                             time.Time
	listing                        *Listing
	flight                         *fetch
	stopRefresh                    context.CancelFunc
	generation                     uint64
}

func NewCache(d Dependencies) *Cache {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Load == nil {
		d.Load = RequestListing
	}
	if d.Changed == nil {
		d.Changed = func() {}
	}
	if d.Warn == nil {
		d.Warn = func() {}
	}
	ctx, stop := context.WithCancel(context.Background())
	return &Cache{deps: d, lifetime: ctx, close: stop}
}
func (c *Cache) viewLocked() View { return View{c.auth, c.listing.clone()} }
func (c *Cache) Current() View    { c.mu.Lock(); defer c.mu.Unlock(); return c.viewLocked() }
func (c *Cache) stopLocked() {
	if c.stopRefresh != nil {
		c.stopRefresh()
		c.stopRefresh = nil
	}
	if c.flight != nil {
		c.flight.cancel()
		c.flight = nil
	}
	c.generation++
}
func (c *Cache) invalidateLocked() {
	c.stopLocked()
	c.settled = false
	c.failing = false
	c.listing = nil
}
func (c *Cache) Invalidate() { c.mu.Lock(); defer c.mu.Unlock(); c.invalidateLocked() }
func (c *Cache) Close() {
	c.mu.Lock()
	if !c.closed {
		c.closed = true
		c.stopLocked()
		c.close()
	}
	c.mu.Unlock()
	c.group.Wait()
}
func scopeOf(target string, headers Headers) [32]byte {
	// The JSON encoder sorts map keys. Never expose the resulting cache scope.
	raw, _ := json.Marshal(map[string]string(headers))
	return sha256.Sum256(append(append([]byte(target), '\n'), raw...))
}
func (c *Cache) View(ctx context.Context, settings Settings) (View, error) {
	if settings.Timeout <= 0 || settings.MaxAge < 0 || c.deps.Credential == nil {
		return View{}, ErrConfig
	}
	headers, err := c.deps.Credential(ctx, settings.URL)
	if err != nil {
		return View{}, err
	}
	if e := ctx.Err(); e != nil {
		return View{}, e
	}
	scope := scopeOf(settings.URL, headers)
	c.mu.Lock()
	if !c.closed {
		auth := headers != nil
		if auth != c.auth || auth && scope != c.scope {
			c.invalidateLocked()
			c.auth, c.scope = auth, scope
		}
		if auth && (!c.settled || c.deps.Now().Sub(c.at) >= settings.MaxAge) {
			task := c.startLocked(settings, headers)
			if !c.settled {
				c.mu.Unlock()
				select {
				case <-ctx.Done():
					return View{}, ctx.Err()
				case <-task.done:
					return c.Current(), nil
				}
			}
		}
	}
	defer c.mu.Unlock()
	return c.viewLocked(), nil
}
func (c *Cache) startLocked(settings Settings, headers Headers) *fetch {
	if c.flight != nil {
		return c.flight
	}
	c.stopLocked()
	generation := c.generation
	ctx, stop := context.WithTimeout(c.lifetime, settings.Timeout)
	task := &fetch{stop, make(chan struct{})}
	c.flight = task
	c.group.Go(func() {
		defer close(task.done)
		defer stop()
		listing, e := c.deps.Load(ctx, settings.URL, headers)
		if ctx.Err() != nil {
			e = ctx.Err()
		}
		c.mu.Lock()
		if generation != c.generation || c.closed {
			c.mu.Unlock()
			return
		}
		c.at, c.settled = c.deps.Now(), true
		changed, warn := false, false
		if e == nil && listing != nil {
			changed = !reflect.DeepEqual(c.listing, listing)
			c.listing, c.failing = listing.clone(), false
		} else {
			warn = !c.failing
			c.failing = true
		}
		c.flight = nil
		c.scheduleLocked(settings)
		c.mu.Unlock()
		if warn {
			c.deps.Warn()
		}
		if changed {
			c.deps.Changed()
		}
	})
	return task
}
func (c *Cache) scheduleLocked(settings Settings) {
	if settings.MaxAge == 0 || c.closed {
		return
	}
	if c.stopRefresh != nil {
		c.stopRefresh()
	}
	generation := c.generation
	ctx, stop := context.WithCancel(c.lifetime)
	c.stopRefresh = stop
	delay := max(time.Millisecond, settings.MaxAge-c.deps.Now().Sub(c.at))
	c.group.Go(func() {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if ctx.Err() != nil {
			return
		}
		if c.deps.Settings != nil {
			next := c.deps.Settings()
			if next == nil {
				c.mu.Lock()
				if c.closed || c.generation != generation {
					c.mu.Unlock()
					return
				}
				c.invalidateLocked()
				c.mu.Unlock()
				c.deps.Changed()
				return
			}
			settings = *next
		}
		previous := c.Current()
		view, e := c.View(ctx, settings)
		c.mu.Lock()
		// A credential disappearing during this refresh increments generation
		// itself. It still invalidates the directory the UI previously showed.
		lost := !c.closed && e == nil && previous.Authenticated && !view.Authenticated && !c.auth
		if c.closed || generation != c.generation {
			c.mu.Unlock()
			if lost {
				c.deps.Changed()
			}
			return
		}
		warn := false
		if e != nil {
			warn = !c.failing
			c.failing = true
			c.settled = true
			c.at = c.deps.Now()
		}
		c.scheduleLocked(settings)
		c.mu.Unlock()
		if warn {
			c.deps.Warn()
		}
		if lost {
			c.deps.Changed()
		}
	})
}

// RequestListing never follows a redirect with authentication headers.
func RequestListing(ctx context.Context, endpoint string, h Headers) (*Listing, error) {
	expected, e := ModelListingURL(endpoint)
	if e != nil || expected != endpoint {
		return nil, ErrConfig
	}
	r, e := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if e != nil {
		return nil, ErrConfig
	}
	if r.URL.Scheme == "http" {
		switch r.URL.Hostname() {
		case "localhost", "127.0.0.1", "::1":
		default:
			return nil, ErrConfig
		}
	}
	r.Header.Set("Accept", "application/json")
	for k, v := range h {
		r.Header.Set(k, v)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return ErrTransport }}
	resp, e := client.Do(r)
	if e != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrTransport
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, ErrStatus
	}
	const limit = 4 << 20
	data, e := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if e != nil || len(data) > limit {
		return nil, ErrInvalid
	}
	return Parse(data)
}
