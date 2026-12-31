package main

import (
	"encoding/json"
	"slices"

	"dsh-lesson/harness"
	"dsh-lesson/internal/projection"
)

// Keep typed values between events. Values loaded from JSON take the decode
// path once. Only a successfully checked state can replace a cold replay.
func meterUnit[T any](key string, version int, initial T, valid func(any) bool, apply func(*T, sdkEvent) error, view func(T) any) projection.Definition {
	decode := func(raw any) (T, bool) {
		if typed, ok := raw.(T); ok {
			return typed, true
		}
		var value T
		if !valid(raw) {
			return value, false
		}
		b, e := json.Marshal(raw)
		if e != nil {
			return value, false
		}
		err := json.Unmarshal(b, &value)
		return value, err == nil
	}
	def := projection.Definition{Key: key, Version: version,
		Init:  func(projection.Header) any { return initial },
		Valid: func(v any) bool { _, ok := decode(v); return ok },
		Apply: func(v any, e projection.Event) (any, error) {
			state, ok := decode(v)
			if !ok {
				return nil, projection.ErrState
			}
			raw, err := json.Marshal(e.Data)
			if err != nil {
				return nil, projection.ErrState
			}
			if err = apply(&state, sdkEvent{Seq: e.Seq, Type: e.Type, Data: raw, SurfaceOp: e.SurfaceOp}); err != nil {
				return nil, err
			}
			return state, nil
		}}
	if view != nil {
		def.View = func(v any) any { state, _ := decode(v); return view(state) }
	}
	return def
}
func cellNumbers(v any, keys ...string) bool {
	m := cellMap(v)
	for _, key := range keys {
		if !cellNatural(m[key]) {
			return false
		}
	}
	return true
}
func usageUnit() projection.Definition {
	buckets := func(v any) bool {
		return cellNumbers(v, "uncachedInputTokens", "outputTokens", "cacheReadTokens", "cacheWriteTokens")
	}
	return meterUnit("tokenUsage", 2, harness.UsageCheckpoint{}, func(v any) bool {
		s := cellMap(v)
		last := s["last"]
		return cellFields(s, "totals", "last") && buckets(s["totals"]) && (last == nil || cellNumbers(last, "turn", "step") && buckets(cellMap(last)["buckets"]))
	}, func(state *harness.UsageCheckpoint, e sdkEvent) error {
		p := state.Projection()
		if err := p.Apply(harness.TurnUsageEvent{Type: e.Type, Data: e.Data}); err != nil {
			return err
		}
		*state = p.Checkpoint()
		return nil
	}, func(state harness.UsageCheckpoint) any { return state.Totals })
}

type priceClaim struct {
	Start  int64 `json:"start"`
	End    int64 `json:"end"`
	Tokens int64 `json:"tokens"`
}

func (c *priceClaim) price() *sdkShadowPriceClaim {
	if c == nil {
		return nil
	}
	return &sdkShadowPriceClaim{start: c.Start, end: c.End, tokens: c.Tokens}
}
func asPriceClaim(c *sdkShadowPriceClaim) *priceClaim {
	if c == nil {
		return nil
	}
	return &priceClaim{c.start, c.end, c.tokens}
}

type pressureCheckpoint struct {
	Window  *int64      `json:"contextWindow,omitempty"`
	Sample  *int64      `json:"pressureTokens,omitempty"`
	Surface int64       `json:"surfaceTokens"`
	Sampled *int64      `json:"sampledSurfaceTokens,omitempty"`
	Claim   *priceClaim `json:"claim,omitempty"`
}

func (s pressureCheckpoint) projection() sdkContextPressureProjection {
	p := sdkContextPressureProjection{window: s.Window, sample: s.Sample, surface: s.Surface, claim: s.Claim.price()}
	if s.Sampled != nil {
		p.sampledSurface = *s.Sampled
	}
	return p
}
func pressureUnit() projection.Definition {
	return meterUnit("contextPressure", 6, pressureCheckpoint{}, func(v any) bool {
		m := cellMap(v)
		if !cellNumbers(v, "surfaceTokens") {
			return false
		}
		for _, k := range []string{"contextWindow", "pressureTokens", "sampledSurfaceTokens"} {
			if val, ok := m[k]; ok && !cellNatural(val) {
				return false
			}
		}
		return m["claim"] == nil || cellNumbers(m["claim"], "start", "end", "tokens")
	}, func(s *pressureCheckpoint, e sdkEvent) error {
		p := s.projection()
		if err := p.apply(e); err != nil {
			return err
		}
		s.Window = p.window
		s.Sample = p.sample
		s.Surface = p.surface
		s.Claim = asPriceClaim(p.claim)
		if p.sample != nil {
			n := p.sampledSurface
			s.Sampled = &n
		}
		return nil
	}, func(s pressureCheckpoint) any { v, _ := s.projection().view(); return v })
}

type systemPrice struct {
	Seq    int64 `json:"seq"`
	Tokens int64 `json:"tokens"`
}
type breakdownClaim struct {
	priceClaim
	SystemSeqs []int64 `json:"systemSeqs"`
}
type breakdownCheckpoint struct {
	Systems []systemPrice           `json:"systems"`
	Surface int64                   `json:"surfaceTokens"`
	Values  sdkContextBreakdownView `json:"breakdown"`
	Claim   *breakdownClaim         `json:"claim,omitempty"`
}

func validBreakdown(v any) bool {
	m := cellMap(v)
	if !cellNumbers(v, "surfaceTokens") || !cellList(m["systems"]) || !cellNumbers(m["breakdown"], "systemTokens", "toolsTokens", "messageTokens") {
		return false
	}
	for _, row := range cellArray(m["systems"]) {
		if !cellNumbers(row, "seq", "tokens") {
			return false
		}
	}
	return m["claim"] == nil || cellNumbers(m["claim"], "start", "end", "tokens") && cellList(cellMap(m["claim"])["systemSeqs"])
}
func breakdownUnit() projection.Definition {
	return meterUnit("contextBreakdown", 7, breakdownCheckpoint{Systems: []systemPrice{}}, validBreakdown, func(s *breakdownCheckpoint, e sdkEvent) error {
		p := sdkContextBreakdownProjection{systems: map[int64]int64{}, surface: s.Surface, tools: s.Values.ToolsTokens}
		for _, row := range s.Systems {
			p.systems[row.Seq] = row.Tokens
		}
		if s.Claim != nil {
			p.claim = &sdkBreakdownClaim{sdkShadowPriceClaim: s.Claim.price(), sourceSeqs: s.Claim.SystemSeqs}
		}
		if err := p.apply(e); err != nil {
			return err
		}
		s.Values = p.view()
		s.Surface = p.surface
		s.Systems = make([]systemPrice, 0, len(p.systems))
		for seq, price := range p.systems {
			s.Systems = append(s.Systems, systemPrice{seq, price})
		}
		slices.SortFunc(s.Systems, func(a, b systemPrice) int { return int(a.Seq - b.Seq) })
		s.Claim = nil
		if p.claim != nil {
			s.Claim = &breakdownClaim{*asPriceClaim(p.claim.sdkShadowPriceClaim), append([]int64{}, p.claim.sourceSeqs...)}
		}
		return nil
	}, func(s breakdownCheckpoint) any { return s.Values })
}
func measurementUnit() projection.Definition {
	return projection.Definition{Key: "tokenMeasurement", Version: 2,
		Init: cellInitial(func() any { return cellObject{"headerSeq": nil, "stepStart": nil, "anchor": nil, "invalidSeq": nil} }),
		Valid: func(v any) bool {
			m := cellMap(v)
			if !cellFields(m, "headerSeq", "stepStart", "anchor", "invalidSeq") {
				return false
			}
			return (m["headerSeq"] == nil || cellNatural(m["headerSeq"])) && (m["invalidSeq"] == nil || cellNatural(m["invalidSeq"])) &&
				(m["stepStart"] == nil || cellNumbers(m["stepStart"], "turn", "step")) && (m["anchor"] == nil || cellNumbers(m["anchor"], "assistantTokens"))
		}, Apply: foldMeasurement}
}
func foldMeasurement(v any, e projection.Event) (any, error) {
	state := cellMap(v)
	if state["invalidSeq"] != nil {
		return state, nil
	}
	invalid := func() (any, error) { state["invalidSeq"] = e.Seq; return state, nil }
	switch e.Type {
	case "request/header":
		state["headerSeq"] = e.Seq
	case "step/start":
		if state["stepStart"] != nil {
			return invalid()
		}
		state["stepStart"] = cellObject{"turn": e.Data["turn"], "step": e.Data["step"]}
	case "step/end", "assistant/message":
		start := cellMap(state["stepStart"])
		if start == nil || start["turn"] != e.Data["turn"] || start["step"] != e.Data["step"] {
			return invalid()
		}
		if e.Type == "step/end" {
			state["stepStart"] = nil
			break
		}
		var usage any
		var tokens int
		var err error
		if e.Data["usage"] != nil && state["headerSeq"] != nil {
			var stream []sdkAnchorRecord
			raw, _ := json.Marshal(e.Data["stream"])
			if json.Unmarshal(raw, &stream) != nil {
				return invalid()
			}
			tokens, err = sdkAssistantStreamTokens(stream)
			usage = e.Data["usage"]
		} else {
			raw, _ := json.Marshal(e.Data)
			tokens, err = sdkSurfaceMessageTokens(sdkEvent{Seq: e.Seq, Type: e.Type, Data: raw, SurfaceOp: e.SurfaceOp})
		}
		if err != nil {
			return invalid()
		}
		state["anchor"] = cellObject{"headerSeq": state["headerSeq"], "assistantTokens": tokens, "usage": usage}
	}
	return state, nil
}
