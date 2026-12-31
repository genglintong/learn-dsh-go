package plugin

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// PackageOptions is supplied only by the trusted host. An SDK request may
// select a package but cannot supply an executable, environment or extra args.
type PackageOptions struct {
	Command                             string
	Args                                []string
	Registry                            *string
	Fallbacks                           []string
	ListLimit, Concurrency, OutputBytes int
	LookupTimeout, IdleTimeout          time.Duration
	Progress                            func(PackageProgress)
	// LocalRoot limits inspected path packages to a tree reserved by the host.
	LocalRoot string
	// CheckOrigin is an optional reachability check for a pinned Git update.
	CheckOrigin func(context.Context, Spec) error
}

func setupPackageOptions(p *PackageOptions) (*PackageOptions, error) {
	if p == nil {
		return nil, nil
	}
	cfg := *p
	if !filepath.IsAbs(cfg.Command) || cfg.LocalRoot != "" && !filepath.IsAbs(cfg.LocalRoot) {
		return nil, ErrManifest
	}
	cfg.Args = slices.Clone(cfg.Args)
	if cfg.Registry != nil {
		v, e := NormalizeRegistry(*cfg.Registry)
		if e != nil {
			return nil, e
		}
		cfg.Registry = &v
	}
	cfg.Fallbacks = slices.Clone(cfg.Fallbacks)
	if cfg.Fallbacks == nil {
		cfg.Fallbacks = []string{MirrorRegistry}
	}
	for i, s := range cfg.Fallbacks {
		v, e := NormalizeRegistry(s)
		if e != nil {
			return nil, e
		}
		cfg.Fallbacks[i] = v
	}
	if cfg.ListLimit <= 0 {
		cfg.ListLimit = 20
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 4
	}
	if cfg.OutputBytes <= 0 {
		cfg.OutputBytes = 16384
	}
	if cfg.LookupTimeout <= 0 {
		cfg.LookupTimeout = 20 * time.Second
	}
	if cfg.IdleTimeout <= 0 {
		cfg.IdleTimeout = 10 * time.Minute
	}
	if cfg.ListLimit > 1000 || cfg.Concurrency > 64 || cfg.OutputBytes > 4<<20 {
		return nil, ErrManifest
	}
	return &cfg, nil
}

type PackageIdentity struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}
type InstallOptions struct {
	RequestID      string
	Enabled        *bool
	SaveExact      bool
	Expected       *PackageIdentity
	ApprovedBuilds []string
	Registry       []*string
}
type UpdateOptions struct {
	RequestID      string
	Registry       []*string
	Spec           string
	ApprovedBuilds []string
}
type UpdateResult struct {
	From    string  `json:"from"`
	To      string  `json:"to"`
	Step    string  `json:"step"`
	Result  Change  `json:"result"`
	Restore *Change `json:"restore,omitempty"`
}
type PackageAttempt struct {
	Registry *string `json:"registry"`
	Index    int     `json:"index"`
	Total    int     `json:"total"`
}
type PackageProgress struct {
	RequestID string          `json:"requestId"`
	Phase     string          `json:"phase,omitempty"`
	Step      string          `json:"step,omitempty"`
	Attempt   *PackageAttempt `json:"attempt,omitempty"`
}

// Raw package output is transient. Only these facts can cross the host boundary.
type PackageResult struct {
	ExitCode  int    `json:"exitCode"`
	Truncated bool   `json:"truncated"`
	TimedOut  bool   `json:"timedOut,omitempty"`
	Kind      string `json:"kind,omitempty"`
}

func (r PackageResult) ok() bool { return r.ExitCode == 0 && !r.TimedOut }

type PackageReceipt struct {
	Bundle         string         `json:"bundle,omitempty"`
	Version        string         `json:"version,omitempty"`
	PackageResult  *PackageResult `json:"packageResult,omitempty"`
	Registries     []*string      `json:"registries,omitempty"`
	FailedAt       string         `json:"failedAt,omitempty"`
	PendingBuilds  []string       `json:"pendingBuilds,omitempty"`
	ApprovedBuilds []string       `json:"approvedBuilds,omitempty"`
	Repair         string         `json:"repair,omitempty"`
}

type installControl struct {
	ctx      context.Context
	cancel   context.CancelFunc
	done     chan struct{}
	applying bool
	result   Change
	err      error
}
type packageState struct {
	ctx  context.Context
	stop context.CancelFunc
	// Control messages must make progress while a mutation owns the file lock
	// and the manager's write lock. Never take the manager lock under this mutex.
	mu       sync.Mutex
	installs map[string]*installControl
	// Protected by the manager lock, not mu.
	installedFrom map[string]*string
}

func newPackageState() *packageState {
	ctx, cancel := context.WithCancel(context.Background())
	return &packageState{ctx: ctx, stop: cancel, installs: map[string]*installControl{}, installedFrom: map[string]*string{}}
}
func (m *Manager) announce(p PackageProgress) {
	if p.RequestID == "" || m.opts.Packages == nil || m.opts.Packages.Progress == nil {
		return
	}
	defer func() { _ = recover() }()
	if p.Attempt != nil && p.Attempt.Registry != nil {
		v := *p.Attempt.Registry
		a := *p.Attempt
		a.Registry = &v
		p.Attempt = &a
	}
	m.opts.Packages.Progress(p)
}
func (s *packageState) begin(ctx context.Context, id string) (*installControl, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.installs[id]; id != "" && exists {
		return nil, false
	}
	child, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(s.ctx, cancel)
	if s.ctx.Err() != nil {
		cancel()
	}
	c := &installControl{ctx: child, cancel: func() { stop(); cancel() }, done: make(chan struct{})}
	if id != "" {
		s.installs[id] = c
	}
	return c, true
}
func (s *packageState) commit(c *installControl) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.ctx.Err() != nil {
		return context.Canceled
	}
	c.applying = true
	return nil
}
func (s *packageState) end(id string, c *installControl, r Change, e error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c.cancel()
	if id != "" {
		// Waiters own a separate snapshot even if the caller edits its receipt.
		raw, _ := json.Marshal(r)
		_ = json.Unmarshal(raw, &c.result)
		c.result.Warnings = slices.Clone(r.Warnings)
		c.err = e
		delete(s.installs, id)
	}
	close(c.done)
}
func (m *Manager) WaitForInstall(ctx context.Context, id string) (*Change, error) {
	s := m.packages
	s.mu.Lock()
	c := s.installs[id]
	s.mu.Unlock()
	if c == nil {
		return nil, nil
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.done:
		if c.err != nil {
			return nil, c.err
		}
		var copy Change
		raw, _ := json.Marshal(c.result)
		_ = json.Unmarshal(raw, &copy)
		copy.Warnings = slices.Clone(c.result.Warnings)
		return &copy, nil
	}
}
func (m *Manager) CancelInstall(ctx context.Context, id string) string {
	s := m.packages
	s.mu.Lock()
	c := s.installs[id]
	if c == nil {
		s.mu.Unlock()
		return "not-running"
	}
	if c.applying {
		s.mu.Unlock()
		return "too-late"
	}
	first := c.ctx.Err() == nil
	c.cancel()
	s.mu.Unlock()
	if first {
		m.announce(PackageProgress{RequestID: id, Phase: "cancelling"})
	}
	select {
	case <-ctx.Done():
		return "cancelling"
	case <-c.done:
		return "cancelled"
	}
}
