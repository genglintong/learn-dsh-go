package account

import (
	"dsh-lesson/internal/discovery"
	"maps"
)

const (
	ProviderName   = "deepseek-account"
	ProviderPlugin = "llm-deepseek-account"
	SignInRequired = "ACCOUNT_SIGN_IN_REQUIRED"
	TokenInvalid   = "ACCOUNT_TOKEN_INVALID"
	Quota          = "ACCOUNT_QUOTA"
)

type ProviderConfig struct {
	discovery.Options
	Override discovery.Overrides
}

func ParseProvider(fields map[string]any) (ProviderConfig, error) {
	local := maps.Clone(fields)
	var overrides discovery.Overrides
	if raw, ok := local["modelOverrides"]; ok {
		var err error
		overrides, err = discovery.ParseOverrides(raw)
		if err != nil {
			return ProviderConfig{}, err
		}
		delete(local, "modelOverrides")
	}
	opts, err := discovery.ParseOptions(local)
	if err != nil {
		return ProviderConfig{}, err
	}
	if opts.FileQuotaCleanupBatch == 0 {
		opts.FileQuotaCleanupBatch = 100
	}
	return ProviderConfig{opts, overrides}, nil
}
