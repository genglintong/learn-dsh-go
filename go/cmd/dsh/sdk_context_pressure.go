package main

import (
	"encoding/json"
	"math"

	"dsh-lesson/harness"
)

type sdkContextPressureView struct {
	ContextWindow   *int64 `json:"contextWindow,omitempty"`
	PressureTokens  *int64 `json:"pressureTokens,omitempty"`
	ProjectedTokens *int64 `json:"projectedTokens,omitempty"`
}

type sdkShadowPriceClaim struct{ start, end, tokens int64 }

type sdkContextPressureProjection struct {
	window         *int64
	sample         *int64
	surface        int64
	sampledSurface int64
	claim          *sdkShadowPriceClaim
}

func sdkTokenCount(number float64) bool {
	return number >= 0 && number <= maxSafeSDKInteger && math.Trunc(number) == number
}

func shadowPrice(data json.RawMessage) (*sdkShadowPriceClaim, error) {
	var metering struct {
		Range struct {
			Start *float64 `json:"start"`
			End   *float64 `json:"end"`
		} `json:"shadowedRange"`
		Tokens *float64 `json:"shadowedTokenCount"`
	}
	if json.Unmarshal(data, &metering) != nil || metering.Range.Start == nil || metering.Range.End == nil || metering.Tokens == nil {
		return nil, harness.Code("session_corrupt")
	}
	start, end, tokens := *metering.Range.Start, *metering.Range.End, *metering.Tokens
	// These endpoints follow the surface's order after replacements, not sequence order.
	if !sdkTokenCount(start) || !sdkTokenCount(end) || !sdkTokenCount(tokens) {
		return nil, harness.Code("session_corrupt")
	}
	return &sdkShadowPriceClaim{int64(start), int64(end), int64(tokens)}, nil
}

func (p *sdkContextPressureProjection) apply(event sdkEvent) error {
	corrupt := harness.Code("session_corrupt")
	if event.Type == "compaction/summary" || event.Type == "compaction/prune" {
		claim, err := shadowPrice(event.Data)
		if err == nil {
			p.claim = claim
		}
		return err
	}
	var delta int64
	if event.SurfaceOp != nil && canPriceSurfaceEvent(event.Type) {
		appendOp := event.SurfaceOp == "append"
		op, replaceOp := event.SurfaceOp.(map[string]any)
		if !appendOp && (!replaceOp || op["op"] != "replace") {
			return corrupt
		}
		if appendOp || p.claim != nil {
			price, err := sdkSurfaceMessageTokens(event)
			if err != nil {
				return err
			}
			delta = int64(price)
		}
		if replaceOp && p.claim != nil {
			if op["startSeq"] != float64(p.claim.start) || op["endSeq"] != float64(p.claim.end) {
				return corrupt
			}
			delta -= p.claim.tokens
		}
	}
	if event.Type == "request/context" {
		fields, ok := object(event.Data)
		if !ok {
			return corrupt
		}
		p.window = nil
		if raw, present := fields["contextWindow"]; present {
			var size float64
			if json.Unmarshal(raw, &size) != nil || !sdkPositiveInteger(size) {
				return corrupt
			}
			window := int64(size)
			p.window = &window
		}
	}
	sample, err := harness.ReportedPromptPressure(harness.TurnUsageEvent{Type: event.Type, Data: event.Data})
	if err != nil {
		return err
	}
	if sample != nil {
		p.sample, p.sampledSurface = sample, p.surface
	}
	p.surface += delta
	p.claim = nil
	if p.surface < 0 || p.surface > maxSafeSDKInteger {
		return corrupt
	}
	return nil
}

func (p sdkContextPressureProjection) view() (sdkContextPressureView, error) {
	view := sdkContextPressureView{ContextWindow: p.window, PressureTokens: p.sample}
	if p.sample != nil {
		projected := max(0, *p.sample+(p.surface-p.sampledSurface))
		if projected > maxSafeSDKInteger {
			return sdkContextPressureView{}, harness.Code("session_corrupt")
		}
		view.ProjectedTokens = &projected
	}
	return view, nil
}
