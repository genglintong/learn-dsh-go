package discovery

import (
	"context"
	"encoding/json"
	"maps"
	"net/url"
	"reflect"
	"strings"
)

const OfficialProvider = "deepseek-official"
const PublicBase = "https://api.deepseek.com/anthropic"
const publicListing = "https://api.deepseek.com/models"

type OfficialConfig struct {
	Options
	Models   []Model
	Explicit bool
}

// ParseModels resolves a complete ordered replacement. Unlike an override
// entry, explicitly empty input modalities cannot inherit a previous value.
func ParseModels(input any) ([]Model, error) {
	b, err := json.Marshal(input)
	var rows []map[string]any
	if err != nil || json.Unmarshal(b, &rows) != nil || rows == nil {
		return nil, ErrConfig
	}
	seen := map[string]bool{}
	models := make([]Model, 0, len(rows))
	for _, row := range rows {
		id := flag(row["id"])
		if id == "" || seen[id] {
			return nil, ErrConfig
		}
		seen[id] = true
		delete(row, "id")
		if inputs, ok := row["inputModalities"].([]any); ok && len(inputs) == 0 {
			return nil, ErrConfig
		}
		m, valid := applyOverride(Model{ID: id, InputModalities: []string{"text"}}, row)
		if !valid {
			return nil, ErrConfig
		}
		models = append(models, m)
	}
	return models, nil
}

func ParseOfficial(fields map[string]any) (OfficialConfig, error) {
	local := maps.Clone(fields)
	raw, explicit := local["models"]
	delete(local, "models")
	o, err := ParseOptions(local)
	if err != nil {
		return OfficialConfig{}, err
	}
	models := Builtin()
	if explicit {
		models, err = ParseModels(raw)
		if err != nil {
			return OfficialConfig{}, err
		}
	}
	return OfficialConfig{o, models, explicit}, nil
}

// FollowsPublicListing compares the origin and the normalized entries. A
// deployment that supplies identical defaults still follows the public list.
func FollowsPublicListing(base string, models []Model) bool {
	u, err := url.Parse(base)
	return err == nil && u.User == nil && u.Scheme == "https" && strings.EqualFold(u.Hostname(), "api.deepseek.com") &&
		(u.Port() == "" || u.Port() == "443") && reflect.DeepEqual(models, Builtin())
}

type Official struct {
	config    OfficialConfig
	settings  Settings
	directory *Cache
	signed    bool
}

func NewOfficial(base string, cfg OfficialConfig, key string, deps Dependencies) (*Official, error) {
	if base == "" {
		base = PublicBase
	}
	u, err := url.Parse(base)
	if err != nil || u.ForceQuery || u.RawQuery != "" || strings.Contains(base, "#") {
		return nil, ErrConfig
	}
	if _, e := ModelListingURL(base); e != nil {
		return nil, e
	}
	p := &Official{config: cfg, signed: key != ""}
	if FollowsPublicListing(base, cfg.Models) {
		p.settings = Settings{URL: publicListing, Timeout: cfg.Timeout, MaxAge: cfg.MaxAge}
		deps.Credential = func(_ context.Context, endpoint string) (Headers, error) {
			if endpoint != publicListing {
				return nil, ErrConfig
			}
			if key == "" {
				return nil, nil
			}
			return Headers{"x-api-key": key}, nil
		}
		p.directory = NewCache(deps)
	}
	return p, nil
}
func (p *Official) Listed() bool { return p.directory != nil && p.directory.Current().Listing != nil }
func (p *Official) Close() {
	if p.directory != nil {
		p.directory.Close()
	}
}
func (p *Official) Catalog(ctx context.Context) (Catalog, bool, error) {
	v := View{Authenticated: p.signed}
	if p.directory != nil {
		var err error
		v, err = p.directory.View(ctx, p.settings)
		if err != nil {
			return Catalog{}, false, err
		}
	}
	return Resolve(v.Listing, p.config.Models, nil, p.config.MaxTokens, Version), v.Authenticated, nil
}
func (p *Official) Directory(ctx context.Context) ([]map[string]any, error) {
	c, signed, err := p.Catalog(ctx)
	if !signed || err != nil {
		return []map[string]any{}, err
	}
	return p.config.Options.Directory(OfficialProvider, c), nil
}
