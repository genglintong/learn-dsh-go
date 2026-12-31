package main

import (
	"encoding/json"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/commands"
)

type sdkCommandRequest struct {
	id   json.RawMessage
	host bool
}

func (s *sdkSession) replyCommand(request sdkCommandRequest, id string, outcome sdkCommandOutcome) {
	s.runtime.conn.result(request.id, commandResponse(request.host, s.timeline.native, id, outcome))
}

func commandResponse(host, native bool, id string, outcome sdkCommandOutcome) map[string]any {
	if native && outcome.SourceSeq != 0 {
		outcome.SourceSeq--
	}
	execution := map[string]any{"commandId": id, "result": outcome}
	if host {
		return execution
	}
	return map[string]any{"kind": "command", "execution": execution}
}

// The controller stands in for a local Host. These are not sdk-minimal methods.
func (r *sdkRuntime) hostCommand(id json.RawMessage, method string, params json.RawMessage, pending *sdkAdmissionBatch) error {
	if !r.controller {
		return harness.Code("unknown DeepSeek Harness SDK runtime method: " + method)
	}
	if r.provider == "" {
		return harness.Code(sdkNotInitialized)
	}
	values, _ := object(params)
	sessionID, _ := nonemptyString(values["sessionId"])
	if !r.sessionStorage.validID(sessionID) {
		return harness.Code("invalid sessionId")
	}
	session := r.sessions[sessionID]
	if method == "session-feedback/record" {
		return r.recordFeedback(id, sessionID, session, values)
	}
	var cmd commands.Command
	var raw []json.RawMessage
	if method == "commands/execute" {
		line, ok := stringValue(values["line"])
		if !ok {
			return harness.Code("command line must be a string")
		}
		if input, exists := values["attachments"]; exists && (json.Unmarshal(input, &raw) != nil || raw == nil) {
			return harness.Code("attachments must be an array")
		}
		cmd, ok = r.slash.Raw(sessionID, line)
		if !ok {
			r.conn.result(id, nil)
			return nil
		}
	}
	if session == nil {
		var err error
		if session, err = r.openSession(sessionID, false, ""); err != nil {
			return err
		}
	}
	if method == "commands/list" {
		r.conn.result(id, r.slash.List(sessionID))
		return nil
	}
	return r.runCommand(sdkCommandRequest{id: id, host: true}, session, cmd, nil, raw, pending)
}

func (r *sdkRuntime) recordFeedback(id json.RawMessage, sessionID string, s *sdkSession, values map[string]json.RawMessage) error {
	if !r.feedback {
		return harness.Code("feedback service is not enabled")
	}
	if s == nil {
		r.conn.result(id, map[string]any{"ok": false, "error": map[string]string{"code": "session-not-found", "sessionId": sessionID}})
		return nil
	}
	text, ok := stringValue(values["text"])
	if _, exists := values["text"]; exists && !ok {
		return harness.Code("feedback text must be a string")
	}
	category, _ := stringValue(values["category"])
	if _, exists := values["category"]; exists && !commands.ValidCategory(category) {
		return harness.Code("invalid feedback category")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.recordLocked("feedback/record", commands.Feedback(text, category), true); err != nil {
		return err
	}
	r.conn.result(id, map[string]any{"ok": true, "value": map[string]bool{"recorded": true}})
	return nil
}

func (r *sdkRuntime) runCommand(request sdkCommandRequest, session *sdkSession, cmd commands.Command, uploads []sdkInputBlock, raw []json.RawMessage, pending *sdkAdmissionBatch) error {
	if r.ctx.Err() != nil {
		return harness.Code("SDK server is shutting down")
	}
	hasAttachments := len(uploads)+len(raw) > 0
	id, err := r.nextCommandID()
	if err != nil {
		return err
	}
	if err := session.beginInputCommand(id, cmd); err != nil {
		return err
	}
	if hasAttachments && (cmd.Input == nil || !cmd.Input.Attachments) {
		return session.rejectCommand(request, id, "/"+cmd.Name+" does not accept attachments")
	}
	switch cmd.Action {
	case "compact":
		return session.startCompact(request, id, cmd.Args)
	case "permission":
		return session.executePermission(request, id, cmd.Args)
	case "feedback", "export":
		return session.localCommand(request, id, cmd)
	case "goal", "plan":
		execute := session.executeGoal
		if cmd.Action == "plan" {
			execute = session.executePlan
		}
		if !hasAttachments {
			return execute(request, id, cmd.Args, nil, nil)
		}
		if len(raw) > 0 {
			uploads, _, err = parseSDKInput(raw, true)
			if err != nil {
				return session.rejectCommand(request, id, err.Error())
			}
			for _, item := range uploads {
				if item.upload == nil {
					return session.rejectCommand(request, id, "Expected an encoded image.")
				}
			}
		}
		r.deferSDKAdmission(pending, request.id, true, func() error {
			if r.ctx.Err() != nil {
				return session.abortInputCommand(id)
			}
			attachments, err := publishSDKInput(r.images, uploads, r.imageLimits)
			if r.ctx.Err() != nil {
				return session.abortInputCommand(id)
			}
			return execute(request, id, cmd.Args, attachments, err)
		})
		return nil
	default:
		return session.rejectCommand(request, id, "Unknown command handler.")
	}
}

func (s *sdkSession) beginInputCommand(id string, cmd commands.Command) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.recordLocked("command/run", cmd.RunData(id), true)
}

func (s *sdkSession) rejectCommand(request sdkCommandRequest, id, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.finishCommandLocked(request, id, sdkCommandOutcome{Kind: "error", Text: text})
}

func (s *sdkSession) localCommand(request sdkCommandRequest, id string, cmd commands.Command) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	text := strings.TrimFunc(cmd.Args, commands.Space)
	finish := func(kind, reply string) error {
		return s.finishCommandLocked(request, id, sdkCommandOutcome{Kind: kind, Text: reply})
	}
	if cmd.Action == "export" {
		if text != "" {
			return finish("error", "The Web /export command does not accept a path.")
		}
		return finish("success", "Session log download requested.")
	}
	if text == "" {
		return finish("error", "Feedback text is required. Usage: /feedback <text>")
	}
	if err := s.recordLocked("feedback/record", commands.Feedback(text, ""), true); err != nil {
		return err
	}
	return finish("success", "Feedback recorded.")
}
