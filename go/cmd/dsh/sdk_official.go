package main

import (
	"os"

	"dsh-lesson/harness"
	"dsh-lesson/internal/account"
	"dsh-lesson/internal/credentials"
	"dsh-lesson/internal/discovery"
)

func (r *sdkRuntime) openOfficial(selection *sdkRequestContext) error {
	if r.official == nil {
		key, _, e := credentials.ModelAccess(r.deepSeek.apiKeyEnv, os.Getenv)
		if e != nil {
			return harness.Code("invalid_config")
		}
		provider, e := discovery.NewOfficial(os.Getenv("DEEPSEEK_BASE_URL"), r.deepSeek.options, key, discovery.Dependencies{})
		if e != nil {
			return harness.Code("invalid_config")
		}
		r.official = provider
	}
	catalog, _, e := r.official.Catalog(r.ctx)
	if e != nil {
		return harness.Code("invalid_config")
	}
	if refusal := catalog.Refusal(selection.Model); refusal != "" {
		return harness.Code(refusal)
	}
	r.officialModels = catalog
	r.officialContext(selection)
	return nil
}
func (r *sdkRuntime) officialContext(selection *sdkRequestContext) {
	m := r.officialModels.Find(selection.Model)
	if m.ContextWindow > 0 || r.deepSeek.customWindow || r.deepSeek.options.Explicit {
		selection.ContextWindow = r.deepSeek.options.Window(m)
	}
	selection.SystemPromptUpdate = m.SystemPromptUpdate
}
func (r *sdkRuntime) routeDefaults(provider, model string) (string, int64) {
	switch {
	case provider == account.ProviderName && r.accountConfig != nil:
		return r.accountConfig.ReasoningEffort, r.accountConfig.DefaultMaxTokens(r.accountModels.Find(model))
	case provider == discovery.OfficialProvider && r.official != nil:
		return r.deepSeek.options.ReasoningEffort, r.deepSeek.options.DefaultMaxTokens(r.officialModels.Find(model))
	default:
		return "high", discovery.DefaultMaxTokens
	}
}
