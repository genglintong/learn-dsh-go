package main

import (
	cryptorand "crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"time"

	"dsh-lesson/harness"
)

const sdkMaxRetries = 5
const sdkMaximumRetryDelay = 10000
const sdkRetryPolicyKey = `["normal",5,["EMPTY_RESPONSE","INVALID_TOOL_ARGUMENTS","RATE_LIMIT","SERVER","TIMEOUT","TRANSPORT"],500,10000,0.1]`

type sdkRetryBoundary struct {
	sdkStepBoundary
	ID    string `json:"retryId"`
	Retry int    `json:"retry"`
}

type sdkRetryEvent struct {
	sdkRetryBoundary
	Provider   string                `json:"provider"`
	Mode       string                `json:"mode"`
	PolicyKey  string                `json:"policyKey"`
	MaxRetries int                   `json:"maxRetries"`
	DelayMs    float64               `json:"delayMs"`
	Failure    harness.ProviderFacts `json:"failure"`
}

type sdkStepRetry struct {
	id        string
	count     int
	compacted bool
}

func (s *sdkSession) retryStep(at sdkStepBoundary, err error, state *sdkStepRetry) (harness.SDKRetryAction, error) {
	var attempt *harness.AssistantStreamFailure
	var imageBudget harness.ImageOffloadRequired
	if s.runtime.ctx.Err() == nil && errors.As(err, &attempt) && errors.As(attempt.Cause, &imageBudget) {
		if err := s.writeAssistantAttempt(at, attempt.Stream); err != nil {
			return harness.SDKRetryAction{}, err
		}
		if err := s.recordImageOffload(imageBudget.Count, 0); err != nil {
			return harness.SDKRetryAction{}, err
		}
		history, err := s.projectedMessages()
		return harness.SDKRetryAction{Retry: err == nil, History: history}, err
	}
	if !state.compacted && s.runtime.ctx.Err() == nil &&
		errors.As(err, &attempt) && harness.ProviderErrorFacts(err).Code == "CONTEXT_WINDOW_EXCEEDED" {
		state.compacted = true
		if err := s.writeAssistantAttempt(at, attempt.Stream); err != nil {
			return harness.SDKRetryAction{}, err
		}
		pruned, err := s.pruneOverflow()
		if err != nil {
			return harness.SDKRetryAction{}, err
		}
		result := s.compactHistory("", &at.Turn, nil)
		if err := s.runtime.ctx.Err(); err != nil {
			return harness.SDKRetryAction{}, err
		}
		if result.SourceSeq != 0 {
			history, err := s.rebaseAfterCompaction(at)
			return harness.SDKRetryAction{Retry: err == nil, History: history}, err
		}
		if pruned {
			history, err := s.projectedMessages()
			return harness.SDKRetryAction{Retry: err == nil, History: history}, err
		}
		return harness.SDKRetryAction{}, attempt.Cause
	}
	retry, err := s.retryModel(at, err, state.count+1, &state.id)
	if retry {
		state.count++
	}
	return harness.SDKRetryAction{Retry: retry}, err
}

func sdkRetryable(code string) bool {
	switch code {
	case "EMPTY_RESPONSE", "INVALID_TOOL_ARGUMENTS", "RATE_LIMIT", "SERVER", "TIMEOUT", "TRANSPORT":
		return true
	default:
		return false
	}
}

func (s *sdkSession) retryModel(at sdkStepBoundary, err error, retry int, id *string) (bool, error) {
	var attempt *harness.AssistantStreamFailure
	ctx := s.runtime.ctx
	if !errors.As(err, &attempt) || ctx.Err() != nil || retry > sdkMaxRetries {
		return false, nil
	}
	failure := harness.ProviderErrorFacts(err)
	delay := failure.RetryAfterMs
	if !sdkRetryable(failure.Code) || delay > sdkMaximumRetryDelay {
		return false, nil
	}
	if delay == 0 {
		delay = math.Min(500*math.Exp2(float64(retry-1))*(0.9+0.2*rand.Float64()), sdkMaximumRetryDelay)
	}
	if *id == "" {
		var bytes [16]byte
		if _, err := cryptorand.Read(bytes[:]); err != nil {
			return false, harness.Code("retry_id_failed")
		}
		bytes[6] = bytes[6]&0x0f | 0x40
		bytes[8] = bytes[8]&0x3f | 0x80
		*id = fmt.Sprintf("%x-%x-%x-%x-%x", bytes[:4], bytes[4:6], bytes[6:8], bytes[8:10], bytes[10:])
	}
	if err := s.writeAssistantAttempt(at, attempt.Stream); err != nil {
		return false, err
	}
	boundary := sdkRetryBoundary{sdkStepBoundary: at, ID: *id, Retry: retry}
	if err := s.event("llm/retry", sdkRetryEvent{sdkRetryBoundary: boundary, Provider: s.routeOwner().provider, Mode: "normal",
		PolicyKey: sdkRetryPolicyKey, MaxRetries: sdkMaxRetries, DelayMs: delay, Failure: failure}); err != nil {
		return false, err
	}
	timer := time.NewTimer(time.Duration(delay * float64(time.Millisecond)))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-timer.C:
		if err := ctx.Err(); err != nil {
			return false, err
		}
		return true, s.event("llm/retry-started", boundary)
	}
}

type sdkRetryProgress struct {
	id      string
	count   int
	waiting bool
}

func (p *sdkProjection) restoreRetry(event sdkEvent) error {
	var data sdkRetryEvent
	open := &p.open
	corrupt := harness.Code("session_corrupt")
	if json.Unmarshal(event.Data, &data) != nil || !open.stepActive || open.answered || data.Turn != open.turn || data.Step != open.step ||
		event.SurfaceOp != nil || len(event.SourceEventSeqs) != 0 || data.ID == "" || data.Retry < 1 || data.Retry > sdkMaxRetries {
		return corrupt
	}
	previous := open.retry
	if event.Type == "llm/retry-started" {
		if !previous.waiting || data.ID != previous.id || data.Retry != previous.count {
			return corrupt
		}
		open.retry.waiting = false
		return nil
	}
	if previous.waiting || previous.id != "" && data.ID != previous.id || data.Retry != previous.count+1 ||
		!sdkMessagesProvider(data.Provider) || data.Mode != "normal" || data.PolicyKey != sdkRetryPolicyKey || data.MaxRetries != sdkMaxRetries ||
		!(data.DelayMs > 0 && data.DelayMs <= sdkMaximumRetryDelay) || !sdkRetryable(data.Failure.Code) || data.Failure.Message == "" ||
		data.Failure.RetryAfterMs != 0 && data.Failure.RetryAfterMs != data.DelayMs {
		return corrupt
	}
	open.retry = sdkRetryProgress{id: data.ID, count: data.Retry, waiting: true}
	return nil
}
