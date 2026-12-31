package harness

import (
	"context"
	"errors"
	"strings"
	"time"

	"dsh-lesson/internal/account"
)

// accountError returns the displayed code and whether this grant was rejected.
func accountError(code string, status int) (string, bool) {
	if code == "QUOTA" {
		return account.Quota, false
	}
	if status == 401 {
		return account.TokenInvalid, true
	}
	return code, false
}

func accountFailure(ctx context.Context, code string) (Message, error) {
	return (&messagesResponse{}).failed(&ProviderError{Code: code, Detail: code}, ctx, ctx)
}
func (d *messagesDeepSeek) accountRequest(ctx context.Context, messages []Message, tools []ToolDefinition, maxTokens int64, timeout time.Duration, summary bool) (Message, error) {
	access, policy, refused := d.account.Prepare(ctx, d.model, d.endpoint)
	if refused != "" {
		return accountFailure(ctx, refused)
	}
	select {
	case <-access.Revoked:
		return accountFailure(ctx, account.SignInRequired)
	default:
	}
	work, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-access.Revoked:
			cancel()
		case <-work.Done():
		}
	}()
	// This request and its Files calls share a single scoped credential. The
	// next attempt resolves another one, including when the model is unchanged.
	bound := *d
	bound.account = nil
	bound.policy = &policy
	bound.authHeader = account.Header
	bound.key = access.Headers[account.Header]
	bound.uploadIndex = uploadIndexFor(d.uploadIndex.home, strings.TrimSuffix(d.endpoint, "/messages"), bound.authHeader, bound.key)
	result, err := bound.complete(work, messages, tools, maxTokens, timeout, summary)
	if ctx.Err() != nil {
		return result, err
	}
	select {
	case <-access.Revoked:
		return accountFailure(ctx, account.SignInRequired)
	default:
	}
	if err == nil {
		return result, nil
	}
	var upstream *ProviderError
	if !errors.As(err, &upstream) {
		return result, err
	}
	mapped := *upstream
	code, reject := accountError(upstream.Code, upstream.Status)
	if reject {
		_ = access.Reject()
	}
	if code == upstream.Code && !reject {
		return result, err
	}
	mapped.Code = code
	var attempt *AssistantStreamFailure
	if !errors.As(err, &attempt) || len(attempt.Stream) == 0 {
		return accountFailure(ctx, mapped.Code)
	}
	attempt.Cause = &mapped
	chunk, _ := attempt.Stream[len(attempt.Stream)-1]["chunk"].(map[string]any)
	reason, _ := chunk["reason"].(map[string]any)
	if reason != nil {
		reason["failure"] = ProviderErrorFacts(&mapped)
	}
	return result, attempt
}
