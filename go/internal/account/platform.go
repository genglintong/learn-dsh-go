// Package account owns browser sign-in and the lifetime of an in-memory grant.
// Only the host can select the three origins. A project patch has no access.
package account

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	Header    = "x-dsh-auth-token"
	bodyLimit = 65536
	official  = "https://api.deepseek.com"
)

var (
	ErrProtocol   = errors.New("protocol")
	ErrNetwork    = errors.New("network")
	ErrNoResponse = errors.New("no-response")
	ErrStorage    = errors.New("storage")
	ErrExpired    = errors.New("expired")
	errRejected   = errors.New("unauthorized")
	loopback      = regexp.MustCompile("(?i)^http://(localhost|127[.]0[.]0[.]1|\\[::1\\]):([0-9]+)/?$")
	validHeader   = regexp.MustCompile("^[a-zA-Z0-9!#$%&'*+.^_" + string(rune(96)) + "|~-]+$")
)

type Config struct {
	EmbeddedPageDist                               string
	PlatformOrigin, HarnessOrigin, InferenceOrigin string
	AllowLoopbackHTTP, RewriteBrowserOrigin        bool
	DesktopPlatform                                string
	RequestTimeout, BalanceTimeout, AttemptTimeout time.Duration
	LogoutMaxRetries                               *int
	LogoutRetryDelay                               time.Duration
	RequestHeaders, AccountRequestHeaders          map[string]string
}

type Client struct {
	Version, Locale       string
	TimezoneOffsetSeconds int
}

func (c Client) language() string {
	first, _, _ := strings.Cut(strings.ReplaceAll(c.Locale, "_", "-"), "-")
	if strings.EqualFold(first, "zh") {
		return "zh_CN"
	}
	return "en_US"
}
func hostOnly(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port != "" {
		n, e := strconv.ParseUint(port, 10, 16)
		if e != nil || n == 0 {
			return ""
		}
		if !(n == 80 && u.Scheme == "http" || n == 443 && u.Scheme == "https") {
			return net.JoinHostPort(host, strconv.Itoa(int(n)))
		}
	}
	if strings.Contains(host, ":") {
		return "[" + host + "]"
	}
	return host
}
func local(host string) bool {
	switch strings.ToLower(host) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}
func originURL(raw string) (*url.URL, error) {
	if strings.ContainsAny(raw, "\\\r\n\t#") {
		return nil, ErrProtocol
	}
	u, e := url.Parse(raw)
	if e != nil || u.User != nil || u.Hostname() == "" || hostOnly(u) == "" || u.Scheme != "http" && u.Scheme != "https" {
		return nil, ErrProtocol
	}
	u.Host = hostOnly(u)
	return u, nil
}
func platformOrigin(raw string, allow bool) (string, error) {
	u, e := originURL(raw)
	if e != nil || u.EscapedPath() != "" && u.EscapedPath() != "/" || u.ForceQuery || u.RawQuery != "" ||
		u.Scheme != "https" && !(allow && local(u.Hostname())) {
		return "", ErrProtocol
	}
	return u.Scheme + "://" + u.Host, nil
}
func loginOrigin(raw string) (string, error) {
	groups := loopback.FindStringSubmatch(raw)
	if len(groups) != 3 {
		return "", ErrProtocol
	}
	port, e := strconv.ParseUint(groups[2], 10, 16)
	if e != nil || port == 0 {
		return "", ErrProtocol
	}
	return "http://" + strings.ToLower(groups[1]) + ":" + strconv.Itoa(int(port)), nil
}
func browserURL(raw, origin, path string, rewrite bool) (string, error) {
	u, e := originURL(raw)
	if e != nil || u.EscapedPath() != path || u.Scheme+"://"+u.Host != origin && !(rewrite && u.Scheme == "https") {
		return "", ErrProtocol
	}
	return origin + u.RequestURI(), nil
}
func headers(source map[string]string) (http.Header, error) {
	out := make(http.Header)
	for key, v := range source {
		k := http.CanonicalHeaderKey(key)
		switch strings.ToLower(key) {
		case "authorization", Header, "host", "content-length", "transfer-encoding", "connection", "content-type":
			return nil, ErrProtocol
		}
		if !validHeader.MatchString(k) || out[k] != nil || !stringsSafe(v) {
			return nil, ErrProtocol
		}
		out.Set(k, strings.TrimSpace(v))
	}
	return out, nil
}
func stringsSafe(v string) bool {
	for i := 0; i < len(v); i++ {
		if v[i] < 32 && v[i] != '\t' || v[i] == 127 {
			return false
		}
	}
	return true
}
func mergeCookies(base, override string) string {
	pairs := map[string]string{}
	var keys []string
	for _, part := range strings.Split(base+";"+override, ";") {
		k, v, ok := strings.Cut(part, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			continue
		}
		if _, exists := pairs[k]; !exists {
			keys = append(keys, k)
		}
		pairs[k] = strings.TrimSpace(v)
	}
	for i, k := range keys {
		keys[i] = k + "=" + pairs[k]
	}
	return strings.Join(keys, "; ")
}

type platform struct {
	config          Config
	common, details http.Header
	retries         int
	client          *http.Client
}

func newPlatform(c Config) (*platform, error) {
	if c.PlatformOrigin == "" {
		c.PlatformOrigin = "https://platform.deepseek.com"
	}
	if c.HarnessOrigin == "" {
		c.HarnessOrigin = "https://harness.deepseek.com"
	}
	if c.InferenceOrigin == "" {
		c.InferenceOrigin = official
	}
	for _, p := range []*string{&c.PlatformOrigin, &c.HarnessOrigin, &c.InferenceOrigin} {
		o, e := platformOrigin(*p, c.AllowLoopbackHTTP)
		if e != nil {
			return nil, e
		}
		*p = o
	}
	if c.DesktopPlatform != "" && c.DesktopPlatform != "darwin" && c.DesktopPlatform != "win32" {
		return nil, ErrProtocol
	}
	for _, f := range []struct {
		v        *time.Duration
		def, max time.Duration
	}{
		{&c.RequestTimeout, 30 * time.Second, 120 * time.Second}, {&c.BalanceTimeout, 30 * time.Second, 120 * time.Second},
		{&c.LogoutRetryDelay, time.Second, time.Minute}, {&c.AttemptTimeout, 10 * time.Minute, time.Hour}} {
		if *f.v == 0 {
			*f.v = f.def
		}
		if *f.v < time.Millisecond || *f.v > f.max {
			return nil, ErrProtocol
		}
	}
	retries := 5
	if c.LogoutMaxRetries != nil {
		retries = *c.LogoutMaxRetries
	}
	if retries < 0 || retries > 5 {
		return nil, ErrProtocol
	}
	common, e := headers(c.RequestHeaders)
	if e != nil {
		return nil, e
	}
	extra, e := headers(c.AccountRequestHeaders)
	if e != nil {
		return nil, e
	}
	details := common.Clone()
	for k := range extra {
		value := extra.Get(k)
		if k == "Cookie" {
			value = mergeCookies(common.Get(k), value)
		}
		details.Set(k, value)
	}
	c.RequestHeaders, c.AccountRequestHeaders = nil, nil
	return &platform{c, common, details, retries, &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return ErrNoResponse }}}, nil
}
func (p *platform) request(ctx context.Context, c Client, method, path, token string, body any) (json.RawMessage, error) {
	origin, timeout, h := p.config.PlatformOrigin, p.config.RequestTimeout, p.common.Clone()
	if token != "" {
		if path != "/auth-api/v0/users/logout" {
			h = p.details.Clone()
		}
		if strings.HasPrefix(path, "/api/v0/users/notifications/") {
			origin = p.config.HarnessOrigin
		}
		if path == "/api/v0/users/get_user_summary" {
			timeout = p.config.BalanceTimeout
		}
		h.Set(Header, token)
	}
	var payload io.Reader
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			return nil, ErrProtocol
		}
		payload = bytes.NewReader(b)
		h.Set("Content-Type", "application/json")
	}
	ctx, stop := context.WithTimeout(ctx, timeout)
	defer stop()
	r, e := http.NewRequestWithContext(ctx, method, origin+path, payload)
	if e != nil {
		return nil, ErrProtocol
	}
	h.Set("x-client-platform", map[string]string{"": "web", "darwin": "desktop-mac", "win32": "desktop-win"}[p.config.DesktopPlatform])
	h.Set("x-client-bundle-id", "")
	h.Set("x-client-version", c.Version)
	h.Set("x-client-locale", c.language())
	h.Set("x-client-timezone-offset", strconv.Itoa(c.TimezoneOffsetSeconds))
	r.Header = h
	res, e := p.client.Do(r)
	if e != nil {
		return nil, ErrNoResponse
	}
	defer res.Body.Close()
	if token != "" && res.StatusCode == http.StatusUnauthorized {
		return nil, errRejected
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 || res.StatusCode == 204 || res.StatusCode == 205 {
		return nil, ErrNetwork
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, bodyLimit+1))
	if e != nil || len(b) > bodyLimit || !utf8.Valid(b) {
		return nil, ErrProtocol
	}
	return envelope(b, token != "")
}
func envelope(b []byte, signed bool) (json.RawMessage, error) {
	var v struct {
		Code *int `json:"code"`
		Data struct {
			Code  *int            `json:"biz_code"`
			Value json.RawMessage `json:"biz_data"`
		} `json:"data"`
	}
	if json.Unmarshal(b, &v) != nil || v.Code == nil {
		return nil, ErrProtocol
	}
	if signed && *v.Code == 40003 {
		return nil, errRejected
	}
	if *v.Code != 0 || v.Data.Code == nil || *v.Data.Code != 0 {
		return nil, ErrProtocol
	}
	return v.Data.Value, nil
}
