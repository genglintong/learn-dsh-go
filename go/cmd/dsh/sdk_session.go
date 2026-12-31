package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"time"

	"dsh-lesson/harness"
)

var sdkSessionID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func validSDKSession(id string) bool { return sdkSessionID.MatchString(id) }

type sdkBlock struct {
	Type string  `json:"type"`
	Text *string `json:"text"`
}

type sdkJob struct {
	prompt  string
	message map[string]any
}

type sdkSession struct {
	id      string
	runtime *sdkRuntime

	mu    sync.Mutex
	queue []sdkJob
	idle  chan struct{} // Non-nil owns one active generation.
	seq   int
	turn  int
}

func newSDKMessageID() (string, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", harness.Code("message_id_failed")
	}
	return "msg-" + hex.EncodeToString(bytes[:]), nil
}

func (r *sdkRuntime) admit(id json.RawMessage, method string, raw json.RawMessage) error {
	if r.provider == "" {
		return harness.Code("not_initialized")
	}
	var params struct {
		Session string     `json:"sessionId"`
		Blocks  []sdkBlock `json:"contentBlocks"`
		Zone    string     `json:"timeZone"`
	}
	if json.Unmarshal(raw, &params) != nil || !validSDKSession(params.Session) || len(params.Blocks) == 0 {
		return harness.Code("invalid_prompt")
	}
	values, _ := object(raw)
	if zone, exists := values["timeZone"]; exists {
		name, ok := nonemptyString(zone)
		if !ok || (name != "UTC" && !strings.Contains(name, "/")) {
			return harness.Code("invalid_time_zone")
		}
		if _, err := time.LoadLocation(name); err != nil {
			return harness.Code("invalid_time_zone")
		}
	}
	var text strings.Builder
	for _, block := range params.Blocks {
		if block.Type != "text" || block.Text == nil {
			return harness.Code("unsupported_content_block")
		}
		text.WriteString(*block.Text)
	}
	prompt := text.String()
	if strings.TrimSpace(prompt) == "" {
		return harness.Code("invalid_prompt")
	}
	if method == "session/query" && strings.HasPrefix(strings.TrimSpace(prompt), "/") {
		return harness.Code("unsupported_command")
	}
	messageID, err := newSDKMessageID()
	if err != nil {
		return err
	}
	session := r.sessions[params.Session]
	if session == nil {
		records, err := r.app.Replay(params.Session)
		if err != nil {
			return err
		}
		if len(records) != 0 {
			return harness.Code("session_already_exists")
		}
		session = &sdkSession{id: params.Session, runtime: r}
		r.sessions[params.Session] = session
	}
	source := map[string]string{"kind": "user"}
	if params.Zone != "" {
		source["clientTimeZone"] = params.Zone
	}

	session.mu.Lock()
	defer session.mu.Unlock()
	message := map[string]any{"id": messageID, "role": "user", "content": params.Blocks, "source": source}
	session.eventLocked("agent/inbox/spliced", map[string]any{
		"target": "next-turn", "start": len(session.queue), "inserted": []any{message},
	})
	receipt := map[string]string{"messageId": messageID}
	if method == "session/query" {
		receipt["kind"] = "prompt"
	}
	r.conn.result(id, receipt)
	session.queue = append(session.queue, sdkJob{prompt: prompt, message: message})
	if session.idle == nil {
		session.idle = make(chan struct{})
		session.statusLocked("running")
		r.work.Add(1)
		go session.drain()
	}
	return nil
}

func (s *sdkSession) notification(method string, params map[string]any) {
	params["sessionId"] = s.id
	s.runtime.conn.frame(map[string]any{"jsonrpc": "2.0", "method": method, "params": params}, true)
}

func (s *sdkSession) eventLocked(kind string, data map[string]any) {
	s.seq++
	event := map[string]any{"seq": s.seq, "time": time.Now().UnixMilli(), "type": kind, "data": data}
	if kind == "user/message" || kind == "assistant/message" {
		event["surfaceOp"] = "append"
	}
	s.notification("session.event", map[string]any{"event": event})
}

func (s *sdkSession) event(kind string, data map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.eventLocked(kind, data)
}

func (s *sdkSession) statusLocked(status string) {
	s.notification("session.status", map[string]any{"status": status})
}

func (s *sdkSession) drain() {
	defer s.runtime.work.Done()
	for {
		s.mu.Lock()
		if len(s.queue) == 0 || s.runtime.ctx.Err() != nil {
			s.queue = nil
			s.statusLocked("idle")
			close(s.idle)
			s.idle = nil
			s.mu.Unlock()
			return
		}
		job := s.queue[0]
		s.queue[0] = sdkJob{}
		s.queue = s.queue[1:]
		s.turn++
		turn := s.turn
		s.eventLocked("turn/start", map[string]any{"turn": turn})
		s.eventLocked("agent/inbox/spliced", map[string]any{
			"target": "next-turn", "start": 0, "removedCount": 1, "inserted": []any{},
		})
		s.mu.Unlock()

		s.run(turn, job)
	}
}

func (s *sdkSession) run(turn int, job sdkJob) {
	step := 0
	boundary := func(kind string) {
		s.event(kind, map[string]any{"turn": turn, "step": step})
	}
	result, err := s.runtime.app.RunObserved(s.runtime.ctx, job.prompt, s.id, func(event harness.Event) error {
		if event.Type == "model.request" {
			if step != 0 {
				boundary("step/end")
			}
			step = event.Round
			boundary("step/start")
			if step == 1 {
				s.event("user/message", job.message)
			}
		}
		return s.runtime.ctx.Err()
	})
	reason := map[string]any{"kind": "completed"}
	if err == nil {
		id, idErr := newSDKMessageID()
		if idErr != nil {
			err = idErr
		} else {
			s.event("assistant/message", map[string]any{"turn": turn, "step": step, "stream": []any{}, "message": map[string]any{
				"id": id, "role": "assistant", "content": []any{map[string]string{"type": "text", "text": result.Text}},
				"source": map[string]string{"provider": s.runtime.provider, "model": s.runtime.model},
			}})
		}
	}
	if err != nil {
		reason = map[string]any{"kind": "error", "error": map[string]string{"code": "UNKNOWN", "message": err.Error()}}
	}
	if step != 0 {
		boundary("step/end")
	}
	s.event("turn/end", map[string]any{"turn": turn, "reason": reason})
	// A terminal error belongs to the turn; idle remains a barrier.
	// Out-of-band transport failures cancel the connection.
}

func (s *sdkSession) wait(ctx context.Context) error {
	for {
		s.mu.Lock()
		idle := s.idle
		s.mu.Unlock()
		if idle == nil {
			return nil
		}
		select {
		case <-idle:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
