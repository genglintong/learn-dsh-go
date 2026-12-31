package web

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html/charset"
	"golang.org/x/net/idna"
)

const maxURL = 2048

func parseURL(input string) (*url.URL, *Error) {
	if units(input) > maxURL {
		return nil, fail("WEB_INVALID_URL", "URL exceeds the maximum length of %d", maxURL)
	}
	u, err := url.Parse(strings.TrimSpace(input))
	if err != nil || u.Scheme == "" {
		return nil, fail("WEB_INVALID_URL", "invalid URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fail("WEB_INVALID_URL", `unsupported URL scheme "%s:" (only http and https are allowed)`, u.Scheme)
	}
	if u.User != nil {
		return nil, fail("WEB_BLOCKED_URL", "credentials in URLs are not allowed")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || strings.Contains(host, "%") {
		return nil, fail("WEB_INVALID_URL", "invalid URL")
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	} else {
		host, err = idna.Lookup.ToASCII(host)
		if err != nil {
			return nil, fail("WEB_INVALID_URL", "invalid hostname")
		}
	}
	port := u.Port()
	u.Host = host
	if port != "" && !(port == "80" && u.Scheme == "http") && !(port == "443" && u.Scheme == "https") {
		u.Host += ":" + port
	}
	if u.Path == "" {
		u.Path = "/"
	}
	return u, nil
}

func origin(u *url.URL) string { return u.Scheme + "://" + u.Host }

// Authorize against operator input, never against model text or a redirect.
// A website receiving GETs has no access to provider credentials.
func allowed(u *url.URL, provider bool) bool {
	key := "DSH_WEB_ALLOWED_ORIGINS"
	if provider {
		key = "DSH_WEB_API_ORIGINS"
		if u.Scheme != "https" && !net.ParseIP(u.Hostname()).IsLoopback() {
			return false
		}
	}
	for _, raw := range strings.Split(os.Getenv(key), ",") {
		if a, err := parseURL(raw); err == nil && a.Path == "/" && a.RawQuery == "" && a.Fragment == "" && origin(a) == origin(u) {
			return true
		}
	}
	return false
}

func redirect(u *url.URL, location string) (*url.URL, *Error) {
	next, err := u.Parse(location)
	if err != nil {
		return nil, fail("WEB_REDIRECT_BLOCKED", "invalid redirect target")
	}
	target, rejected := parseURL(next.String())
	if rejected != nil {
		return nil, rejected
	}
	if origin(target) != origin(u) {
		return nil, fail("WEB_REDIRECT_BLOCKED", "cross-origin redirect to %s is not followed automatically; retry against that URL directly", origin(target))
	}
	return target, nil
}

var transport = &http.Transport{Proxy: nil, MaxIdleConns: 8, IdleConnTimeout: 30 * time.Second, TLSHandshakeTimeout: 10 * time.Second, MaxResponseHeaderBytes: 64 << 10}

func (s *Service) get(parent context.Context, input string) (Page, *Error) {
	ctx, stop := context.WithTimeout(parent, time.Duration(s.TimeoutMS)*time.Millisecond)
	defer stop()
	u, rejected := parseURL(input)
	if rejected != nil {
		return Page{}, rejected
	}
	for count := 0; ; count++ {
		if !allowed(u, false) {
			return Page{}, fail("WEB_BLOCKED_URL", "the host has not allowed this web origin")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return Page{}, fail("WEB_INVALID_URL", "invalid URL")
		}
		req.Header.Set("User-Agent", s.UserAgent)
		req.Header.Set("Accept", "text/html,application/xhtml+xml,text/*;q=0.9,application/json;q=0.8")
		res, err := transport.RoundTrip(req)
		if err != nil {
			return Page{}, network(ctx, err)
		}
		status := res.StatusCode
		switch status {
		case 301, 302, 303, 307, 308:
			res.Body.Close()
			if count >= s.Redirects {
				return Page{}, fail("WEB_REDIRECT_BLOCKED", "exceeded the maximum of %d redirects", s.Redirects)
			}
			if res.Header.Get("Location") == "" {
				return Page{}, fail("WEB_PROVIDER_ERROR", "redirect response (HTTP %d) without a Location header", status)
			}
			u, rejected = redirect(u, res.Header.Get("Location"))
			if rejected != nil {
				return Page{}, rejected
			}
		default:
			defer res.Body.Close()
			page := Page{URL: u.String(), Status: status}
			if status < 200 || status >= 300 {
				page.Body = "[HTTP error body omitted.]"
				return page, nil
			}
			return s.read(ctx, res, page)
		}
	}
}

var labelPattern = regexp.MustCompile(`(?i);\s*charset\s*=\s*"?([^";]+)`)
var safeLabel = regexp.MustCompile(`^[a-zA-Z0-9_.:/+ -]{1,90}$`)

func typeError(what, label string) *Error {
	if !safeLabel.MatchString(label) {
		label = "unknown"
	}
	return fail("WEB_UNSUPPORTED_CONTENT_TYPE", "unsupported %s %q", what, label)
}
func (s *Service) read(ctx context.Context, res *http.Response, page Page) (Page, *Error) {
	ctype := res.Header.Get("Content-Type")
	base, _, _ := strings.Cut(ctype, ";")
	mime := strings.ToLower(strings.TrimSpace(base))
	page.HTML = mime == "text/html" || mime == "application/xhtml+xml"
	if !page.HTML && !strings.HasPrefix(mime, "text/") && mime != "application/json" && mime != "application/xml" && !strings.HasSuffix(mime, "+json") && !strings.HasSuffix(mime, "+xml") {
		return Page{}, typeError("content type", mime)
	}
	label := "utf-8"
	if match := labelPattern.FindStringSubmatch(ctype); len(match) > 1 {
		label = strings.ToLower(strings.TrimSpace(match[1]))
	}
	decoder, name := charset.Lookup(label)
	strict := false
	if decoder == nil {
		for _, piece := range strings.Fields(strings.ReplaceAll(label, ",", " ")) {
			if _, n := charset.Lookup(piece); n == "utf-8" {
				strict = true
				name = n
				break
			}
		}
		if !strict {
			return Page{}, typeError("charset", label)
		}
	}
	if res.ContentLength > int64(s.MaxBytes) {
		return Page{}, fail("WEB_FETCH_TOO_LARGE", "response exceeds the maximum of %d bytes", s.MaxBytes)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, int64(s.MaxBytes)+1))
	if err != nil {
		return Page{}, network(ctx, err)
	}
	if len(data) > s.MaxBytes {
		data = data[:s.MaxBytes]
		page.Truncated = true
	}
	if name == "utf-8" {
		data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
		if strict {
			if page.Truncated {
				for i := max(0, len(data)-3); i < len(data); i++ {
					if utf8.RuneStart(data[i]) && !utf8.FullRune(data[i:]) {
						data = data[:i]
						break
					}
				}
			}
			if !utf8.Valid(data) {
				return Page{}, fail("WEB_UNSUPPORTED_CONTENT_TYPE", "response body is not valid UTF-8 for the malformed charset declaration")
			}
		}
		page.Body = string(bytes.ToValidUTF8(data, []byte("�")))
	} else {
		raw, err := decoder.NewDecoder().Bytes(data)
		if err != nil {
			return Page{}, typeError("charset", label)
		}
		page.Body = strings.TrimPrefix(string(raw), "\ufeff")
	}
	content, cut := clip(page.Body, s.MaxChars)
	page.Body = content
	page.Truncated = page.Truncated || cut
	return page, nil
}

func network(ctx context.Context, err error) *Error {
	var dns *net.DNSError
	var netErr net.Error
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fail("WEB_FETCH_TIMEOUT", "web fetch timed out")
	case ctx.Err() != nil:
		return fail("WEB_ABORTED", "web fetch aborted")
	case errors.As(err, &dns):
		return fail("WEB_FETCH_DNS_FAILED", "web fetch failed: hostname lookup failed")
	case errors.Is(err, syscall.ECONNREFUSED):
		return fail("WEB_FETCH_CONNECTION_REFUSED", "web fetch failed: the server refused the connection")
	case errors.As(err, &netErr) && netErr.Timeout():
		return fail("WEB_FETCH_CONNECTION_TIMEOUT", "web fetch failed: the connection timed out")
	case errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH):
		return fail("WEB_FETCH_NETWORK_UNREACHABLE", "web fetch failed: the network is unreachable")
	case errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.ECONNRESET):
		return fail("WEB_FETCH_CONNECTION_INTERRUPTED", "web fetch failed: the connection was interrupted")
	case errors.As(err, new(x509.UnknownAuthorityError)) || errors.As(err, new(x509.CertificateInvalidError)) || errors.As(err, new(x509.HostnameError)):
		return fail("WEB_FETCH_CERTIFICATE_INVALID", "web fetch failed: invalid certificate")
	default:
		return fail("WEB_FETCH_NETWORK_ERROR", "web fetch failed: the network request failed")
	}
}
