package acp

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
)

type record struct {
	session  Session
	mu       sync.Mutex
	inflight *prompt
}
type prompt struct {
	request string
	cancel  context.CancelFunc
	done    chan struct{}
}

func (r *record) cancel(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if q := r.inflight; q != nil && (id == "" || id == q.request) {
		q.cancel()
	}
}
func (r *record) close() error {
	r.mu.Lock()
	q := r.inflight
	if q != nil {
		q.cancel()
	}
	r.mu.Unlock()
	if q != nil {
		<-q.done
	}
	return r.session.Close()
}

type frame struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  Fields          `json:"params"`
	Result  Fields          `json:"result"`
	Error   json.RawMessage `json:"error"`
}

type server struct {
	host   Host
	ctx    context.Context
	stop   context.CancelFunc
	live   map[string]*record
	images bool
	// A transport mutex orders committed updates and the terminal response.
	mu       sync.Mutex
	output   *json.Encoder
	err      error
	pending  map[string]chan string
	sequence uint64
}

func (s *server) writeLocked(data Fields) error {
	if s.err == nil {
		s.err = s.output.Encode(data)
		if s.err != nil {
			s.stop()
		}
	}
	return s.err
}
func (s *server) write(data Fields) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeLocked(data)
}
func (s *server) answer(id json.RawMessage, result any, e error) {
	out := Fields{"jsonrpc": "2.0", "id": id}
	if e != nil {
		out["error"] = responseError(e)
	} else {
		out["result"] = result
	}
	_ = s.write(out)
}

func (s *server) requestApproval(ctx context.Context, sessionID, callID string) string {
	s.mu.Lock()
	s.sequence++
	key := fmt.Sprintf("permission-%d", s.sequence)
	reply := make(chan string, 1)
	s.pending[key] = reply
	e := s.writeLocked(Fields{"jsonrpc": "2.0", "id": key, "method": "session/request_permission", "params": Fields{
		"sessionId": sessionID, "toolCall": Fields{"toolCallId": callID},
		"options": []Fields{{"optionId": "allow-once", "name": "Allow once", "kind": "allow_once"}, {"optionId": "reject-once", "name": "Reject", "kind": "reject_once"}}}})
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.pending, key); s.mu.Unlock() }()
	if e != nil {
		return "cancelled"
	}
	select {
	case <-ctx.Done():
		return "cancelled"
	case <-s.ctx.Done():
		return "cancelled"
	case value := <-reply:
		return value
	}
}
func (s *server) receive(f frame) {
	var id string
	if json.Unmarshal(f.ID, &id) != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := s.pending[id]
	if ch == nil {
		return
	}
	delete(s.pending, id)
	decision := "rejected"
	out, _ := f.Result["outcome"].(Fields)
	if len(f.Error) == 0 {
		if out["outcome"] == "cancelled" {
			decision = "cancelled"
		}
		if out["outcome"] == "selected" && out["optionId"] == "allow-once" {
			decision = "allowed-once"
		}
	}
	ch <- decision
}
func uuid() string {
	var id [16]byte
	_, _ = rand.Read(id[:])
	id[6] = id[6]&15 | 64
	id[8] = id[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
}
func (s *server) open(p Fields, resume bool) (Fields, error) {
	cwd, ok := p["cwd"].(string)
	if !ok {
		return nil, Invalid("")
	}
	raw := p["mcpServers"]
	if resume && raw == nil {
		raw = []any{}
	}
	if _, ok := raw.([]any); !ok {
		return nil, Invalid("")
	}
	if !filepath.IsAbs(cwd) {
		return nil, Invalid("cwd must be an absolute path: " + cwd)
	}
	if extra := p["additionalDirectories"]; extra != nil {
		rows, ok := extra.([]any)
		if !ok {
			return nil, Invalid("")
		}
		if len(rows) > 0 {
			return nil, Invalid("additionalDirectories is not supported")
		}
	}
	id := uuid()
	if resume {
		var keyOK bool
		id, keyOK = p["sessionId"].(string)
		if !keyOK {
			return nil, Invalid("")
		}
		if s.live[id] != nil {
			return nil, Invalid("session is already active: " + id)
		}
		list, e := s.host.Headers()
		if e != nil {
			return nil, e
		}
		found := false
		for _, entry := range list {
			if entry.ID != id || entry.Origin == "subagent" {
				continue
			}
			if !SameDirectory(entry.CWD, cwd) {
				return nil, Invalid("session cwd does not match: " + cwd)
			}
			found = true
			break
		}
		if !found {
			return nil, Invalid("session is not resumable: " + id)
		}
	}
	if real, e := filepath.EvalSymlinks(cwd); e == nil {
		cwd = real
	} else {
		cwd = filepath.Clean(cwd)
	}
	fleet, e := Servers(raw, cwd)
	if e != nil {
		return nil, e
	}
	a := Activation{ID: id, CWD: cwd, Servers: fleet, Resume: resume,
		Notify: func(u Fields) error {
			return s.write(Fields{"jsonrpc": "2.0", "method": "session/update", "params": Fields{"sessionId": id, "update": u}})
		},
		Permission: func(ctx context.Context, call string) string { return s.requestApproval(ctx, id, call) }}
	agent, e := s.host.Activate(s.ctx, a)
	if e != nil {
		return nil, e
	}
	s.live[id] = &record{session: agent}
	result := Fields{"configOptions": agent.Options()}
	if !resume {
		result["sessionId"] = id
	}
	return result, nil
}

// While Prompt is running the reader must remain free to handle approvals,
// cancellation and prompts belonging to another agent.
func (s *server) begin(r *record, f frame) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.inflight != nil {
		return Invalid("a prompt is already in flight for this session")
	}
	content, e := Content(f.Params["prompt"], s.images)
	if e != nil {
		return e
	}
	ctx, cancel := context.WithCancel(s.ctx)
	active := &prompt{request: string(f.ID), cancel: cancel, done: make(chan struct{})}
	r.inflight = active
	go func() {
		defer close(active.done)
		defer cancel()
		stop, e := r.session.Prompt(ctx, content)
		r.mu.Lock()
		if ctx.Err() != nil {
			stop, e = "cancelled", nil
		}
		r.inflight = nil
		s.answer(f.ID, Fields{"stopReason": stop}, e)
		r.mu.Unlock()
	}()
	return nil
}
func (s *server) dispatch(f frame) (Fields, error) {
	id, hasID := f.Params["sessionId"].(string)
	switch f.Method {
	case "initialize":
		version, ok := f.Params["protocolVersion"].(float64)
		if !ok || version < 0 || version != float64(int(version)) {
			return nil, Invalid("")
		}
		s.images = s.host.Images
		return s.host.Capabilities(), nil
	case "authenticate":
		if _, ok := f.Params["methodId"].(string); !ok {
			return nil, Invalid("")
		}
		return Fields{}, nil
	case "session/list":
		return s.list(f.Params)
	case "session/new", "session/resume":
		return s.open(f.Params, f.Method == "session/resume")
	case "session/close", "session/set_config_option", "session/prompt":
		if !hasID {
			return nil, Invalid("")
		}
		r := s.live[id]
		if r == nil {
			return nil, Invalid("unknown session: " + id)
		}
		switch f.Method {
		case "session/close":
			e := r.close()
			delete(s.live, id)
			return Fields{}, e
		case "session/set_config_option":
			key, ok := f.Params["configId"].(string)
			value, v := f.Params["value"].(string)
			if !ok {
				return nil, Invalid("")
			}
			if !v {
				return nil, Invalid(key + " requires a select value")
			}
			if e := r.session.Select(key, value); e != nil {
				return nil, e
			}
			return Fields{"configOptions": r.session.Options()}, nil
		case "session/prompt":
			return nil, s.begin(r, f)
		}
	}
	return nil, &wireError{-32601, `"Method not found": ` + f.Method}
}

func Serve(parent context.Context, in io.Reader, out io.Writer, host Host) error {
	ctx, stop := context.WithCancel(parent)
	defer stop()
	s := &server{ctx: ctx, stop: stop, host: host, output: json.NewEncoder(out), live: make(map[string]*record), pending: make(map[string]chan string)}
	s.output.SetEscapeHTML(false)
	if c, ok := in.(io.Closer); ok {
		unbind := context.AfterFunc(ctx, func() { _ = c.Close() })
		defer unbind()
	}
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64<<10), 270<<20)
	for scanner.Scan() && ctx.Err() == nil {
		var f frame
		if json.Unmarshal(scanner.Bytes(), &f) != nil || f.JSONRPC != "2.0" {
			continue
		}
		if f.Method == "" {
			s.receive(f)
			continue
		}
		if len(f.ID) == 0 {
			switch f.Method {
			case "session/cancel":
				id, _ := f.Params["sessionId"].(string)
				if r := s.live[id]; r != nil {
					r.cancel("")
				}
			case "$/cancel_request", "$/cancelRequest":
				if key, ok := f.Params["requestId"]; ok {
					for _, r := range s.live {
						r.cancel(wireJSON(key))
					}
				}
			}
			continue
		}
		result, e := s.dispatch(f)
		if e != nil || result != nil {
			s.answer(f.ID, result, e)
		}
	}
	// Cancel everyone before waiting on any one agent's descendants or writer.
	for _, record := range s.live {
		record.cancel("")
	}
	stop()
	var first error
	for _, r := range s.live {
		if e := r.close(); e != nil && first == nil {
			first = e
		}
	}
	if first != nil {
		return first
	}
	if s.err != nil {
		return s.err
	}
	if e := scanner.Err(); e != nil && e != os.ErrClosed {
		return e
	}
	return nil
}
func wireJSON(v any) string { b, _ := json.Marshal(v); return string(b) }
