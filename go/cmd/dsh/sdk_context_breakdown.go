package main

import (
	"encoding/json"

	"dsh-lesson/harness"
)

type sdkContextBreakdownView struct {
	SystemTokens  int64 `json:"systemTokens"`
	ToolsTokens   int64 `json:"toolsTokens"`
	MessageTokens int64 `json:"messageTokens"`
}

type sdkBreakdownClaim struct {
	*sdkShadowPriceClaim
	sourceSeqs []int64
}

type sdkContextBreakdownProjection struct {
	systems map[int64]int64
	surface int64
	tools   int64
	claim   *sdkBreakdownClaim
}

func (p *sdkContextBreakdownProjection) apply(event sdkEvent) error {
	if event.Type == "compaction/summary" || event.Type == "compaction/prune" {
		price, err := shadowPrice(event.Data)
		if err != nil {
			return err
		}
		var marker struct {
			Seqs []*float64 `json:"shadowedSeqs"`
		}
		if json.Unmarshal(event.Data, &marker) != nil {
			return harness.Code("session_corrupt")
		}
		claim := sdkBreakdownClaim{sdkShadowPriceClaim: price}
		for _, seq := range marker.Seqs {
			if seq == nil || !sdkTokenCount(*seq) {
				return harness.Code("session_corrupt")
			}
			if _, isSystem := p.systems[int64(*seq)]; isSystem {
				claim.sourceSeqs = append(claim.sourceSeqs, int64(*seq))
			}
		}
		p.claim = &claim
		return nil
	}
	claim := p.claim
	p.claim = nil
	if event.Type == "request/header" {
		tokens, err := sdkHeaderToolsTokens(event.Data)
		p.tools = tokens
		return err
	}
	if event.SurfaceOp == nil || !canPriceSurfaceEvent(event.Type) {
		return nil
	}
	price, err := sdkSurfaceMessageTokens(event)
	if err != nil {
		return err
	}
	system := event.Type == "system/message"
	delta := int64(price)
	if event.SurfaceOp != "append" {
		op, ok := event.SurfaceOp.(map[string]any)
		if !ok || op["op"] != "replace" {
			return harness.Code("session_corrupt")
		}
		start, startOK := op["startSeq"].(float64)
		end, endOK := op["endSeq"].(float64)
		if !startOK || !endOK || !sdkTokenCount(start) || !sdkTokenCount(end) {
			return harness.Code("session_corrupt")
		}
		if claim != nil {
			if int64(start) != claim.start || int64(end) != claim.end || system {
				return harness.Code("session_corrupt")
			}
			for _, seq := range claim.sourceSeqs {
				delete(p.systems, seq)
			}
			delta -= claim.tokens
		} else {
			old, present := p.systems[int64(start)]
			if start != end || !present {
				return nil // Historical unmetered ranges have no known price.
			}
			delete(p.systems, int64(start))
			delta -= old
		}
	}
	if system {
		if p.systems == nil {
			p.systems = make(map[int64]int64)
		}
		p.systems[int64(event.Seq)] = int64(price)
	}
	p.surface = max(0, p.surface+delta)
	if p.surface > maxSafeSDKInteger {
		return harness.Code("session_corrupt")
	}
	return nil
}

func (p sdkContextBreakdownProjection) view() sdkContextBreakdownView {
	var system int64
	for _, price := range p.systems {
		system += price
	}
	return sdkContextBreakdownView{system, p.tools, max(0, p.surface-system)}
}

func sdkHeaderToolsTokens(data json.RawMessage) (int64, error) {
	var request struct {
		Header *struct {
			Tools []any `json:"tools"`
		} `json:"header"`
	}
	if json.Unmarshal(data, &request) != nil || request.Header == nil {
		return 0, harness.Code("session_corrupt")
	}
	if len(request.Header.Tools) == 0 {
		return 0, nil
	}
	length, err := sdkJSONStringLength(request.Header.Tools)
	return 4 + int64((length+3)/4), err
}
