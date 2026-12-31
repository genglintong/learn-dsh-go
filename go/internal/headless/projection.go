package headless

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

type Projection struct {
	reasoningOpen, endsWithNewline bool
	streamErr                      error
	Out, Diagnostic                io.Writer
	ID                             string
	JSON                           bool
	first                          int
	started, partial, closed       bool
	text                           string
	reason                         Fields
	usage                          Fields
}

func (p *Projection) emit(row Fields) error {
	if !p.JSON || p.closed {
		return nil
	}
	raw, e := BoundLine(row)
	if e != nil {
		return e
	}
	_, e = p.Out.Write(raw)
	return e
}
func (p *Projection) Begin(cwd string, first int) error {
	p.first = first
	return p.emit(Fields{"type": "session", "sessionId": p.ID, "cwd": cwd})
}

func dict(value any) Fields { m, _ := value.(Fields); return m }
func str(value any) string  { v, _ := value.(string); return v }
func items(value any) []any { s, _ := value.([]any); return s }
func textOf(blocks []any) string {
	var out strings.Builder
	for _, block := range blocks {
		b := dict(block)
		if b["type"] == "text" {
			out.WriteString(str(b["text"]))
		}
	}
	return out.String()
}
func streamUsage(stream []any) Fields {
	for i := len(stream) - 1; i >= 0; i-- {
		chunk := dict(dict(stream[i])["chunk"])
		if chunk["type"] == "usage" {
			return dict(chunk["usage"])
		}
	}
	return nil
}

// Each retry counts. With incomplete data, omit the step total rather than
// returning a plausible number for only the final attempt.
func (p *Projection) addUsage(next Fields) {
	if next == nil {
		p.partial = true
		return
	}
	if p.usage == nil {
		p.usage = Fields{}
		for k, v := range next {
			p.usage[k] = v
		}
		return
	}
	for k, v := range p.usage {
		a, ok := v.(float64)
		b, present := next[k].(float64)
		if !ok || !present {
			delete(p.usage, k)
			continue
		}
		p.usage[k] = a + b
	}
}

func (p *Projection) endReasoning() {
	if p.reasoningOpen && !p.endsWithNewline && p.streamErr == nil {
		_, p.streamErr = fmt.Fprintln(p.Diagnostic)
	}
	p.reasoningOpen = false
}

// Stream receives live deltas before the durable assistant/message. The
// latter still owns JSON output and the final answer, never the live preview.
func (p *Projection) Stream(chunk Fields) {
	if p.JSON || p.closed || p.streamErr != nil {
		return
	}
	switch chunk["type"] {
	case "reasoning-delta":
		text := str(chunk["text"])
		if text == "" {
			return
		}
		if !p.reasoningOpen {
			text = "dsh: reasoning:\n" + text
			p.reasoningOpen = true
		}
		p.endsWithNewline = strings.HasSuffix(text, "\n")
		_, p.streamErr = io.WriteString(p.Diagnostic, text)
	case "block-start":
		if chunk["blockType"] != "reasoning" {
			p.endReasoning()
		}
	case "block-end":
		if dict(chunk["block"])["type"] != "reasoning" {
			p.endReasoning()
		}
	case "text-delta", "tool-call-delta", "finish":
		p.endReasoning()
	}
}

func (p *Projection) assistant(data Fields) error {
	next := dict(data["usage"])
	if next == nil {
		next = streamUsage(items(data["stream"]))
	}
	p.addUsage(next)
	blocks := items(dict(data["message"])["content"])
	if text := textOf(blocks); text != "" {
		p.text = text
	}
	for _, block := range blocks {
		b := dict(block)
		kind, text := str(b["type"]), str(b["text"])
		if kind == "reasoning" {
			kind = "thinking"
		} else if kind != "text" {
			continue
		}
		if e := p.emit(Fields{"type": kind, "text": text}); e != nil {
			return e
		}
	}
	return nil
}

func (p *Projection) Observe(id string, seq int, kind string, raw json.RawMessage, appendOnly bool) error {
	if p.closed || id != p.ID || seq < p.first {
		return nil
	}
	if kind != "turn/start" && !p.started {
		return nil
	}
	switch kind {
	case "turn/start", "step/start", "assistant/attempt", "assistant/message", "step/end", "turn/end", "tool/call", "tool/result":
	default:
		return nil
	}
	var data Fields
	if json.Unmarshal(raw, &data) != nil {
		return errors.New("invalid event")
	}
	row := Fields{"type": "status", "turn": data["turn"]}
	switch kind {
	case "turn/start":
		p.started = true
		p.reason = nil
		row["phase"] = "turn_start"
	case "step/start":
		row["phase"], row["step"] = "step_start", data["step"]
	case "assistant/attempt":
		p.addUsage(streamUsage(items(data["stream"])))
		return nil
	case "assistant/message":
		return p.assistant(data)
	case "step/end":
		row["phase"], row["step"] = "step_end", data["step"]
		if p.usage != nil && !p.partial {
			row["usage"] = p.usage
		}
		p.usage, p.partial = nil, false
	case "turn/end":
		p.reason = dict(data["reason"])
		row["phase"], row["reason"] = "turn_end", p.reason
	case "tool/call":
		row = Fields{"type": "tool_call", "tool": data["name"], "callId": data["callId"], "input": arguments(str(data["arguments"]))}
	case "tool/result":
		if !appendOnly {
			return nil
		}
		m := dict(data["message"])
		status := "completed"
		if m["isError"] == true {
			status = "error"
		}
		row = Fields{"type": "tool_result", "callId": m["toolCallId"], "status": status, "result": textOf(items(m["content"]))}
		if problem, ok := data["error"]; ok {
			row["error"] = problem
		}
	}
	return p.emit(row)
}
func (p *Projection) Finish() (int, error) {
	if p.closed {
		return 1, errors.New("run already finished")
	}
	p.endReasoning()
	if p.streamErr != nil {
		return 1, p.streamErr
	}
	p.closed = true
	if p.JSON {
		raw, e := encode(Fields{"type": "final", "sessionId": p.ID, "text": p.text, "reason": p.reason})
		if e != nil {
			return 1, e
		}
		if _, e = p.Out.Write(raw); e != nil {
			return 1, e
		}
	} else if _, e := fmt.Fprintln(p.Out, p.text); e != nil {
		return 1, e
	}
	if p.reason["kind"] == "completed" {
		return 0, nil
	}
	if issue := dict(p.reason["error"]); issue != nil {
		fmt.Fprintf(p.Diagnostic, "dsh: %s: %s\n", str(issue["code"]), str(issue["message"]))
	}
	return 1, nil
}
func (p *Projection) Fail(message string, startup bool) int {
	if p.JSON {
		_ = p.emit(Fields{"type": "error", "message": message})
	}
	if !p.JSON || !startup {
		fmt.Fprintln(p.Diagnostic, "dsh: "+message)
	}
	return 1
}
