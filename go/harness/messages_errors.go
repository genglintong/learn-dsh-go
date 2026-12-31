package harness

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type messagesErrorFields struct {
	Code    any `json:"code"`
	Message any `json:"message"`
	Type    any `json:"type"`
}

func (fields messagesErrorFields) detail() string {
	var values []string
	for _, field := range []any{fields.Code, fields.Type, fields.Message} {
		if text, ok := field.(string); ok {
			values = append(values, text)
		}
	}
	return strings.Join(values, " ")
}

var messagesQuota = regexp.MustCompile(`(?i)\binsufficient[\s_-]+(quota|balance|credits?)\b|\b(quota|usage[\s_-]+limit)[\s_-]+(exceeded|exhausted|reached)\b|\bexceed(ed|s)?[\s_-]+((your|the)[\s_-]+)?(current[\s_-]+)?quota\b|\b(balance|credits?)[\s_-]+(exhausted|depleted)\b|\bout[\s_-]+of[\s_-]+(credits?|budget)\b`)
var messagesContextOverflow = regexp.MustCompile(`(?i)(^|[^a-z0-9])context[\s_-](length|window)[\s_-](exceed(ed|s)?|overflow(ed)?|limit[\s_-]exceeded)($|[^a-z0-9])|\b(maximum|max)(\s+(allowed|supported))?\s+context\s+(length|window)\b|\b(request|prompt|input|messages?)\s+(is\s+|are\s+)?too\s+(large|long)\s+for\s+((this|the)\s+)?(model('s)?\s+)?context(\s+window)?\b|\b(input|prompt|request)\s+(is\s+)?too\s+(long|large)\s+for\s+(this|the)\s+model\b|\b(input|prompt|request|messages?)\b.{0,40}\b(exceed(s|ed)?|overflows?|is\s+larger\s+than)\b.{0,40}\b(the\s+)?(model('s)?\s+)?context(\s+(length|window))?\b`)
var retrySeconds = regexp.MustCompile(`^\d+(\.\d+)?$`)

func messagesRetryAfter(value string) float64 {
	if retrySeconds.MatchString(value) {
		seconds, err := strconv.ParseFloat(value, 64)
		if err == nil && seconds > 0 && seconds <= math.MaxFloat64/1000 {
			return seconds * 1000
		}
		return 0
	}
	if when, err := http.ParseTime(value); err == nil {
		if millis := when.UnixMilli() - time.Now().UnixMilli(); millis > 0 {
			return float64(millis)
		}
	}
	return 0
}

func messagesProviderFailure(fields messagesErrorFields, status int, retryAfter string) error {
	kind, _ := fields.Type.(string)
	detail := fields.detail()
	code := "SERVER"
	switch {
	case status == 401 || status == 403 || kind == "authentication_error" || kind == "permission_error":
		code = "AUTH"
	case status == 402 || messagesQuota.MatchString(detail):
		code = "QUOTA"
	case status == 429 || kind == "rate_limit_error":
		code = "RATE_LIMIT"
	case messagesContextOverflow.MatchString(detail):
		code = "CONTEXT_WINDOW_EXCEEDED"
	case status == 400 || status == 413 || kind == "invalid_request_error":
		code = "INVALID_REQUEST"
	case status == 0 || status >= 500 || kind == "api_error" || kind == "overloaded_error":
		code = "SERVER"
	default:
		code = fmt.Sprintf("HTTP_%d", status)
	}
	message := "DeepSeek Messages request failed (stream error)"
	if status != 0 {
		message = fmt.Sprintf("DeepSeek Messages request failed (%d)", status)
	}
	return &ProviderError{Code: code, Detail: message, Status: status, RetryAfterMs: messagesRetryAfter(retryAfter)}
}

func messagesTransportFailure(request, caller context.Context) error {
	if caller.Err() != nil {
		return Code("provider_transport")
	}
	if request.Err() != nil {
		return &ProviderError{Code: "TIMEOUT", Detail: "DeepSeek Messages request timed out"}
	}
	return &ProviderError{Code: "TRANSPORT", Detail: "DeepSeek Messages transport failed"}
}
