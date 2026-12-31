// Package web separates model-selected targets from operator-selected
// provider endpoints. The SDK owns one rate limiter per web service.
package web

import (
	"math"
	"os"
	"strings"
)

type Config struct {
	Enabled, Tools, HTTP, Native, API                        bool
	Search, Fetch                                            bool
	SearchProvider, FetchProvider                            string
	Results, Queries, Summary, FetchLimit, FetchMS, SearchMS int
	MaxBytes, MaxChars, TimeoutMS, Redirects                 int
	UserAgent                                                string
	Base, KeyRef, Model, Version                             string
	Tokens, Uses                                             int
	SearchBase, FetchBase, SearchKey, FetchKey               string
	Count, PerSecond                                         int
	SendQuestion                                             bool
}

const (
	NativeSearch = "deepseek-official"
	APISearch    = "deepseek-search-api"
	APIFetch     = "deepseek-fetch-api"
	HTTPFetch    = "http"
)

func Default() Config {
	base := "https://api.deepseek.com/v1/tools"
	native := os.Getenv("DEEPSEEK_SEARCH_BASE_URL")
	if native == "" {
		native = "https://api.deepseek.com/anthropic/v1"
	}
	return Config{
		Search: true, Fetch: true,
		SearchProvider: os.Getenv("DSH_WEB_SEARCH_PROVIDER"), FetchProvider: os.Getenv("DSH_WEB_FETCH_PROVIDER"),
		Results: 10, Queries: 10, Summary: 800, FetchLimit: 200000, FetchMS: 30000, SearchMS: 30000,
		MaxBytes: 5000000, MaxChars: 100000, TimeoutMS: 30000, Redirects: 5, UserAgent: "deepseek-harness/0.0.1 (+https://github.com/deepseek-ai)",
		Base: native, KeyRef: "DEEPSEEK_API_KEY", Model: "deepseek-v4-flash", Version: "2023-06-01", Tokens: 4096, Uses: 5,
		SearchBase: base, FetchBase: base, SearchKey: "DEEPSEEK_API_KEY", FetchKey: "DEEPSEEK_API_KEY", Count: 10, PerSecond: 5, SendQuestion: true,
	}
}

// Configure accepts credential references only. An unrecognised plugin
// setting must fail at launch rather than silently widening permissions.
func (c *Config) Configure(id string, fields map[string]any) bool {
	nums := map[string]*int{}
	text := map[string]*string{}
	flags := map[string]*bool{}
	switch id {
	case "web":
		c.Enabled = true
		text = map[string]*string{"searchProvider": &c.SearchProvider, "fetchProvider": &c.FetchProvider}
	case "web-fetch-http":
		c.HTTP = true
		nums = map[string]*int{"timeoutMs": &c.TimeoutMS, "maxResponseBytes": &c.MaxBytes, "maxBodyChars": &c.MaxChars, "maxRedirects": &c.Redirects}
		text["userAgent"] = &c.UserAgent
	case "web-search-deepseek":
		c.Native = true
		text = map[string]*string{"baseURL": &c.Base, "apiKeyEnv": &c.KeyRef, "model": &c.Model, "apiVersion": &c.Version}
		nums = map[string]*int{"maxTokens": &c.Tokens, "maxUses": &c.Uses}
	case "web-deepseek-api":
		c.API = true
		text = map[string]*string{"searchBaseURL": &c.SearchBase, "fetchBaseURL": &c.FetchBase, "searchApiKeyEnv": &c.SearchKey, "fetchApiKeyEnv": &c.FetchKey}
		nums = map[string]*int{"count": &c.Count, "searchRequestsPerSecond": &c.PerSecond}
		flags["sendOriginalQuestion"] = &c.SendQuestion
	case "tool-web":
		c.Tools = true
		flags = map[string]*bool{"fetch": &c.Fetch, "search": &c.Search}
		nums = map[string]*int{"searchMaxResults": &c.Results, "searchMaxQueries": &c.Queries, "searchSummaryMaxChars": &c.Summary, "fetchTimeoutMs": &c.FetchMS, "searchTimeoutMs": &c.SearchMS, "fetchMaxOutputChars": &c.FetchLimit}
	default:
		return false
	}
	for k, val := range fields {
		if dst := flags[k]; dst != nil {
			v, ok := val.(bool)
			if !ok {
				return false
			}
			*dst = v
			continue
		}
		if dst := text[k]; dst != nil {
			v, ok := val.(string)
			if !ok || strings.TrimSpace(v) == "" || strings.ContainsAny(v, "\r\n\x00") {
				return false
			}
			*dst = v
			continue
		}
		if id == "web-deepseek-api" && (k == "searchBilling" || k == "fetchBilling") && (val == "api-key" || val == "auto") {
			continue
		}
		dst := nums[k]
		if dst == nil {
			return false
		}
		n := 0
		switch v := val.(type) {
		case int:
			n = v
		case float64:
			if v > math.MaxInt32 || v != math.Trunc(v) {
				return false
			}
			n = int(v)
		default:
			return false
		}
		if n < 0 || n > math.MaxInt32 || n == 0 && k != "maxRedirects" || k == "count" && n > 50 {
			return false
		}
		*dst = n
	}
	return true
}
