package account

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"dsh-lesson/internal/credentials"
	"dsh-lesson/internal/discovery"
)

type Provider struct {
	base      string
	config    ProviderConfig
	service   *Service
	owns      bool
	directory *discovery.Cache
	settings  discovery.Settings
}

func (p *Provider) BaseURL() string { return p.base }
func (p *Provider) Close() {
	p.directory.Close()
	if p.owns {
		p.service.Close()
	}
}
func validateBase(raw string) (string, string, error) {
	u, e := originURL(raw)
	if e != nil || u.ForceQuery || u.RawQuery != "" || u.Scheme == "http" && !local(u.Hostname()) {
		return "", "", discovery.ErrConfig
	}
	return strings.TrimRight(u.String(), "/"), u.Scheme + "://" + u.Host, nil
}

// EnvironmentProvider is an explicit SDK host bridge. Neither setting comes
// from project YAML. No account data is imported from the user's home.
func EnvironmentProvider(cfg ProviderConfig, lookup func(string) string) (*Provider, error) {
	raw := lookup("DSH_ACCOUNT_BASE_URL")
	if raw == "" {
		raw = official + "/anthropic"
	}
	base, origin, e := validateBase(raw)
	if e != nil {
		return nil, e
	}
	host := Config{InferenceOrigin: origin, AllowLoopbackHTTP: true}
	if origin != official {
		host.PlatformOrigin = origin
		host.HarnessOrigin = origin
	}
	s, e := Open(host)
	if e != nil {
		return nil, discovery.ErrConfig
	}
	value := strings.TrimSpace(lookup("DSH_ACCOUNT_ACCESS_TOKEN"))
	if value != "" {
		if !usable(value) {
			s.Close()
			return nil, discovery.ErrConfig
		}
		data, _ := json.Marshal(grant{1, value, s.platform.config.PlatformOrigin})
		if s.store.Set(key, credentials.Record{Kind: credentials.Grant, Payload: data}) != nil {
			s.Close()
			return nil, ErrStorage
		}
	}
	p, e := NewProvider(s, base, cfg)
	if e != nil {
		s.Close()
		return nil, e
	}
	p.owns = true
	return p, nil
}

// NewProvider binds the same service that accepts interactive browser logins.
func NewProvider(s *Service, raw string, cfg ProviderConfig) (*Provider, error) {
	base, origin, e := validateBase(raw)
	if s == nil || e != nil || origin != s.platform.config.InferenceOrigin {
		return nil, discovery.ErrConfig
	}
	p := &Provider{base: base, service: s, config: cfg, settings: discovery.Settings{URL: origin + "/models", Timeout: cfg.Timeout, MaxAge: cfg.MaxAge}}
	p.directory = discovery.NewCache(discovery.Dependencies{
		Credential: func(ctx context.Context, target string) (discovery.Headers, error) {
			a, e := s.ResolveRequestCredential(ctx, target)
			if e != nil || a == nil {
				return nil, e
			}
			return discovery.Headers(a.Headers), nil
		},
	})
	return p, nil
}
func (p *Provider) Catalog(ctx context.Context) (discovery.Catalog, bool, error) {
	view, e := p.directory.View(ctx, p.settings)
	if e != nil {
		return discovery.Catalog{}, false, e
	}
	return discovery.Resolve(view.Listing, discovery.Builtin(), p.config.Override, p.config.MaxTokens, discovery.Version), view.Authenticated, nil
}
func (p *Provider) Prepare(ctx context.Context, id, endpoint string) (*credentials.AccountAccess, discovery.Model, string) {
	u, e := url.Parse(endpoint)
	if e != nil || u.User != nil {
		return nil, discovery.Model{}, SignInRequired
	}
	catalog, signed, e := p.Catalog(ctx)
	if e != nil || !signed {
		return nil, discovery.Model{}, SignInRequired
	}
	if reason := catalog.Refusal(id); reason != "" {
		return nil, discovery.Model{}, reason
	}
	a, e := p.service.ResolveRequestCredential(ctx, endpoint)
	if e != nil || a == nil {
		return nil, discovery.Model{}, SignInRequired
	}
	return a, catalog.Find(id), ""
}
func (p *Provider) DefaultMaxTokens(model discovery.Model) int64 {
	return p.config.DefaultMaxTokens(model)
}
func (p *Provider) Directory(ctx context.Context) ([]map[string]any, error) {
	c, available, err := p.Catalog(ctx)
	if !available || err != nil {
		return []map[string]any{}, err
	}
	return p.config.Directory(ProviderName, c), nil
}
