package web

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type object = map[string]any

const responseBudget = 8 << 20

func badResponse() *Error {
	return fail("WEB_PROVIDER_ERROR", "DeepSeek returned an invalid response body")
}
func aborted() *Error { return fail("WEB_ABORTED", "web search aborted") }

// Do not follow redirects or reflect remote error bodies. The host grants
// provider access separately from any sites available to the GET tool.
func (s *Service) post(ctx context.Context, base, suffix, ref string, body object) (object, *Error) {
	endpoint, e := parseURL(strings.TrimRight(base, "/") + suffix)
	if e != nil || !allowed(endpoint, true) || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return nil, fail("WEB_BLOCKED_URL", "the host has not allowed this provider origin")
	}
	if ref != "DEEPSEEK_API_KEY" && (!strings.HasPrefix(ref, "DSH_WEB_") || !strings.HasSuffix(ref, "_API_KEY")) {
		return nil, fail("WEB_PROVIDER_MISCONFIGURED", "invalid web credential reference")
	}
	key := os.Getenv(ref)
	if key == "" {
		return nil, fail("WEB_PROVIDER_CREDENTIAL_MISSING", "no web provider credential is available")
	}
	if ctx.Err() != nil {
		return nil, aborted()
	}
	if suffix == "/search" && !s.reserve(ctx) {
		return nil, aborted()
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, badResponse()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), bytes.NewReader(raw))
	if err != nil {
		return nil, fail("WEB_INVALID_URL", "invalid web provider URL")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	if suffix == "/messages" {
		req.Header.Set("X-API-Key", key)
		req.Header.Set("Anthropic-Version", s.Version)
	}
	response, err := transport.RoundTrip(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, aborted()
		}
		return nil, fail("WEB_PROVIDER_ERROR", "DeepSeek web request failed")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fail("WEB_PROVIDER_ERROR", "DeepSeek API error (HTTP %d)", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, responseBudget+1))
	if ctx.Err() != nil {
		return nil, aborted()
	}
	var decoded object
	if err != nil || len(data) > responseBudget || json.Unmarshal(data, &decoded) != nil || decoded == nil {
		return nil, badResponse()
	}
	return decoded, nil
}

// The send timestamp is charged atomically. A waiting caller owns no
// slot, so a cancelled batch cannot consume a later query's budget.
func (s *Service) reserve(ctx context.Context) bool {
	for ctx.Err() == nil {
		s.mu.Lock()
		now := time.Now()
		for len(s.starts) > 0 && now.Sub(s.starts[0]) > time.Second {
			s.starts = s.starts[1:]
		}
		if len(s.starts) < s.PerSecond {
			s.starts = append(s.starts, now)
			s.mu.Unlock()
			return true
		}
		wait := s.starts[0].Add(1001 * time.Millisecond).Sub(now)
		s.mu.Unlock()
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return false
		case <-timer.C:
		}
	}
	return false
}

func (s *Service) apiFetch(ctx context.Context, raw string) (Page, *Error) {
	if _, e := parseURL(raw); e != nil {
		return Page{}, e
	}
	decoded, e := s.post(ctx, s.FetchBase, "/fetch", s.FetchKey, object{"url": raw})
	if e != nil {
		return Page{}, e
	}
	text, ok := decoded["content"].(string)
	if !ok {
		return Page{}, badResponse()
	}
	return Page{URL: raw, Status: 200, Body: text}, nil
}
func (s *Service) apiSearch(ctx context.Context, query, question string) (Result, *Error) {
	body := object{"query": query, "count": min(s.Results, s.Count), "need_content": false}
	if s.SendQuestion && os.Getenv("DSH_WEB_SEND_QUESTION") == "1" {
		text := []rune(strings.Join(strings.Fields(question), " "))
		if len(text) > 0 {
			body["ori_question"] = string(text[:min(128, len(text))])
		}
	}
	decoded, e := s.post(ctx, s.SearchBase, "/search", s.SearchKey, body)
	if e != nil {
		return Result{}, e
	}
	return mapAPI(decoded)
}

func mapAPI(decoded object) (Result, *Error) {
	rows, ok := decoded["results"].([]any)
	if !ok {
		return Result{}, badResponse()
	}
	out := Result{Sources: []Source{}}
	for _, row := range rows {
		r, _ := row.(object)
		link, a := r["url"].(string)
		title, b := r["title"].(string)
		snippet, c := r["snippet"].(string)
		summary, d := r["summary"].(string)
		_, hasSummary := r["summary"]
		date, f := r["date"].(string)
		rawDate, hasDate := r["date"]
		if !a || link == "" || !b || !c || hasSummary && !d || !hasDate || rawDate != nil && !f {
			return Result{}, badResponse()
		}
		out.Sources = append(out.Sources, Source{URL: link, Title: title, Snippet: snippet, Published: date, Summary: summary})
	}
	return out, nil
}

func (s *Service) nativeSearch(ctx context.Context, query string) (Result, *Error) {
	body := object{
		"model": s.Model, "max_tokens": s.Tokens,
		"messages": []object{{"role": "user", "content": []object{{"type": "text", "text": "Perform a web search for the query: " + query}}}},
		"tools":    []object{{"type": "web_search_20250305", "name": "web_search", "max_uses": s.Uses}},
		"thinking": object{"type": "disabled"},
	}
	decoded, e := s.post(ctx, s.Base, "/messages", s.KeyRef, body)
	if e != nil {
		return Result{}, e
	}
	return mapNative(decoded)
}

func mapNative(decoded object) (Result, *Error) {
	blocks, _ := decoded["content"].([]any)
	var groups [][]any
	cited := map[string]string{}
	for _, value := range blocks {
		block, _ := value.(object)
		switch block["type"] {
		case "web_search_tool_result":
			contents, ok := block["content"].([]any)
			if !ok {
				return Result{}, badResponse()
			}
			groups = append(groups, contents)
		case "text":
			items, _ := block["citations"].([]any)
			for _, v := range items {
				citation, _ := v.(object)
				link, _ := citation["url"].(string)
				excerpt, _ := citation["cited_text"].(string)
				if link != "" && excerpt != "" && cited[link] == "" {
					cited[link] = excerpt
				}
			}
		}
	}
	if len(groups) == 0 {
		return Result{}, fail("WEB_PROVIDER_ERROR", "DeepSeek returned no web_search_tool_result blocks; the request may not have triggered native web search")
	}
	out := Result{Sources: []Source{}}
	seen := map[string]bool{}
	for _, group := range groups {
		for _, v := range group {
			item, _ := v.(object)
			link, _ := item["url"].(string)
			if item["type"] != "web_search_result" || link == "" || seen[link] {
				continue
			}
			seen[link] = true
			title, _ := item["title"].(string)
			snippet, _ := item["snippet"].(string)
			date, _ := item["page_age"].(string)
			if snippet == "" {
				snippet = cited[link]
			}
			out.Sources = append(out.Sources, Source{URL: link, Title: title, Snippet: snippet, Published: date})
		}
	}
	return out, nil
}
