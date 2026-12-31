package main

import (
	"bytes"
	"encoding/json"
	"os"

	"dsh-lesson/harness"
	"dsh-lesson/internal/delivery"
)

// The persisted header and the provider header intentionally have different
// vocabularies. Do not leak arbitrary properties from a migrated header.
func (s *sdkTimeline) rememberHeader(header map[string]any) {
	s.deliveryHeader = make(map[string]any)
	for _, key := range []string{"version", "id", "createdAt", "cwd", "parentSession", "origin", "agentPreset", "delegationDepth"} {
		if v, ok := header[key]; ok {
			if key == "delegationDepth" && (v == 0 || v == float64(0)) {
				continue
			}
			s.deliveryHeader[key] = v
		}
	}
	if header["isSeeded"] == true {
		s.deliveryHeader["seedLength"] = 0
	}
}

func (s *sdkTimeline) readHeader(data []byte) {
	// The timeline is bound to one immutable generation. Pressure checks
	// read it again before every request, without replaying observeDelivery.
	// Never overwrite the inherited length folded from this generation.
	if s.deliveryHeader != nil {
		return
	}
	line, _, ok := bytes.Cut(data, []byte("\n"))
	var header map[string]any
	if ok && json.Unmarshal(line, &header) == nil {
		s.rememberHeader(header)
	}
}

func (s *sdkSession) observeDelivery(event sdkEvent) {
	if s.runtime == nil || s.timeline == nil || !s.timeline.native || s.runtime.delivery.LogOrigins == "" {
		return
	}
	if s.delivery == nil {
		endpoint := os.Getenv("DEEPSEEK_BASE_URL")
		if endpoint == "" {
			endpoint = "https://api.deepseek.com/anthropic"
		}
		if !s.runtime.delivery.Logs(endpoint) {
			return
		}
		s.delivery = &delivery.Log{}
	}
	wire, err := offsetSDKEvent(event, -1)
	if err != nil {
		s.delivery.Block()
		return
	}
	if event.Type == "session/end-seed" && s.timeline.deliveryHeader != nil {
		var marker struct{ Inherited bool }
		if _, ok := s.timeline.deliveryHeader["seedLength"]; ok && json.Unmarshal(event.Data, &marker) == nil && marker.Inherited {
			s.timeline.deliveryHeader["seedLength"] = wire.Seq
		}
	}
	s.delivery.Observe(s.id, wire.Seq, wire.Type, wire.Data, wire)
}

func (s *sdkSession) withDelivery(model harness.Model) harness.Model {
	cfg := s.runtime.delivery
	if !s.timeline.native || cfg.LogOrigins == "" && cfg.PackageOrigins == "" {
		return model
	}
	return harness.BindMessagesExtensions(model, func(endpoint string) harness.MessagesExtensions {
		var ext harness.MessagesExtensions
		if packages := cfg.List(endpoint); packages != nil {
			ext.Packages = packages
		}
		if !cfg.Logs(endpoint) {
			return ext
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.timeline.nativeParent != "" {
			ext.Parent = s.timeline.nativeParent
		}
		if s.delivery == nil || s.runtime.ctx.Err() != nil {
			return ext
		}
		batch := s.delivery.Prefix(s.timeline.deliveryHeader, cfg.MaxBytes)
		if batch == nil {
			return ext
		}
		ext.Log = json.RawMessage(delivery.Encode(batch))
		acceptance := delivery.Receipt{Session: s.id, Format: delivery.Format, Through: batch.Through}
		ext.Accept = func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.runtime.ctx.Err() == nil {
				_ = s.recordLocked(delivery.Accepted, acceptance, true)
			}
		}
		return ext
	})
}
