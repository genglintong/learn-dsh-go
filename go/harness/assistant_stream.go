package harness

import (
	"errors"
	"time"
)

// AssistantStreamRecord holds a timed control chunk or a run of adjacent deltas.
type AssistantStreamRecord map[string]any

type assistantStream struct {
	observe  func(map[string]any)
	records  []AssistantStreamRecord
	lastTime int64
}

func (stream *assistantStream) push(chunk map[string]any) {
	if stream.observe != nil {
		stream.observe(chunk)
	}
	now := time.Now().UnixMilli()
	var last AssistantStreamRecord
	if len(stream.records) > 0 {
		last = stream.records[len(stream.records)-1]
	}
	gap := now - stream.lastTime
	stream.lastTime = now
	switch chunk["type"] {
	case "text-delta", "reasoning-delta":
		kind := "text-chunks"
		if chunk["type"] == "reasoning-delta" {
			kind = "reasoning-chunks"
		}
		if last["type"] == kind && last["index"] == chunk["index"] {
			last["dt"] = append(last["dt"].([]int64), gap)
			last["texts"] = append(last["texts"].([]string), chunk["text"].(string))
			return
		}
		stream.records = append(stream.records, AssistantStreamRecord{
			"type": kind, "time0": now, "index": chunk["index"], "dt": []int64{}, "texts": []string{chunk["text"].(string)},
		})
	case "tool-call-delta":
		if last["type"] == "tool-call-chunks" && last["index"] == chunk["index"] && last["id"] == chunk["id"] && last["name"] == chunk["name"] {
			last["dt"] = append(last["dt"].([]int64), gap)
			last["args"] = append(last["args"].([]string), chunk["argumentsDelta"].(string))
			return
		}
		record := AssistantStreamRecord{"type": "tool-call-chunks", "time0": now, "index": chunk["index"], "dt": []int64{},
			"id": chunk["id"], "args": []string{chunk["argumentsDelta"].(string)}}
		if name, present := chunk["name"]; present {
			record["name"] = name
		}
		stream.records = append(stream.records, record)
	default:
		stream.records = append(stream.records, AssistantStreamRecord{"type": "chunk", "time": now, "chunk": chunk})
	}
}

type AssistantStreamFailure struct {
	Cause   error
	Stream  []AssistantStreamRecord
	Partial *Message
}

func (err *AssistantStreamFailure) Error() string { return err.Cause.Error() }
func (err *AssistantStreamFailure) Unwrap() error { return err.Cause }

type ProviderFacts struct {
	Code          string  `json:"code"`
	Message       string  `json:"message"`
	Status        int     `json:"status,omitempty"`
	RetryAfterMs  float64 `json:"providerRetryAfterMs,omitempty"`
	OffloadImages int     `json:"offloadImages,omitempty"`
}

func ProviderErrorFacts(err error) ProviderFacts {
	facts := ProviderFacts{Code: "UNKNOWN", Message: err.Error()}
	var failure *ProviderError
	if errors.As(err, &failure) {
		facts.Code, facts.Status, facts.RetryAfterMs = failure.Code, failure.Status, failure.RetryAfterMs
	} else {
		var budget ImageOffloadRequired
		if errors.As(err, &budget) {
			facts.Code, facts.OffloadImages = "IMAGE_OFFLOAD_REQUIRED", budget.Count
		}
	}
	return facts
}
