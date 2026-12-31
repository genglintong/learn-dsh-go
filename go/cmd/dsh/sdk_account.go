package main

import (
	"encoding/json"
	"os"
	"slices"

	"dsh-lesson/harness"
	"dsh-lesson/internal/account"
	"dsh-lesson/internal/discovery"
)

func sdkMessagesProvider(name string) bool {
	return name == "deepseek-official" || name == account.ProviderName
}

func (r *sdkRuntime) openAccount(selection *sdkRequestContext) error {
	if r.accountConfig == nil {
		return harness.Code("unsupported_provider")
	}
	if r.account == nil {
		provider, e := account.EnvironmentProvider(*r.accountConfig, os.Getenv)
		if e != nil {
			return harness.Code("invalid_config")
		}
		r.account = provider
	}
	catalog, signed, e := r.account.Catalog(r.ctx)
	if e != nil {
		return harness.Code("invalid_config")
	}
	if signed {
		if refusal := catalog.Refusal(selection.Model); refusal != "" {
			return harness.Code(refusal)
		}
	}
	r.accountModels = catalog
	r.accountContext(selection)
	return nil
}
func (r *sdkRuntime) accountContext(selection *sdkRequestContext) {
	m := r.accountModels.Find(selection.Model)
	if r.accountConfig != nil && r.accountConfig.DefaultContextWindow != 1000000 {
		selection.ContextWindow = r.accountConfig.DefaultContextWindow
	}
	if m.ContextWindow > 0 {
		selection.ContextWindow = m.ContextWindow
	}
	selection.SystemPromptUpdate = m.SystemPromptUpdate
}
func accountImages(m discovery.Model) *harness.RequestImagePolicy {
	if !slices.Contains(m.InputModalities, "image") {
		return nil
	}
	pixels, _ := m.ImagePixelBudget.(int64)
	if m.ImagePixelBudget == "low" {
		pixels = 512 * 512
	}
	return &harness.RequestImagePolicy{PixelBudget: pixels, TargetBytes: int(m.ImageTargetBytes)}
}

// The controller exposes only public selection facts. It never returns access
// records, account identities, authentication material or deployment addresses.
func (r *sdkRuntime) modelDirectory(raw json.RawMessage) (any, error) {
	var req struct {
		Provider string `json:"provider"`
	}
	if r.provider == "" {
		return nil, harness.Code(sdkNotInitialized)
	}
	if len(raw) != 0 && json.Unmarshal(raw, &req) != nil {
		return nil, harness.Code("gateway/bad-request")
	}
	if req.Provider != "" && req.Provider != r.provider {
		return nil, harness.Code("unsupported_provider")
	}
	var items []map[string]any
	var e error
	switch {
	case r.provider == account.ProviderName && r.account != nil:
		items, e = r.account.Directory(r.ctx)
	case r.provider == discovery.OfficialProvider && r.official != nil:
		items, e = r.official.Directory(r.ctx)
	default:
		return nil, harness.Code("unsupported_provider")
	}
	if e != nil {
		return nil, harness.Code("directory_unavailable")
	}
	return map[string]any{"models": items}, nil
}
