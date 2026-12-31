package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"dsh-lesson/harness"
)

type sdkConnection struct {
	output  *json.Encoder
	mu      sync.Mutex
	err     error
	closing bool
	cancel  context.CancelFunc
}

func (connection *sdkConnection) frame(value any, notification bool) {
	connection.mu.Lock()
	defer connection.mu.Unlock()
	if connection.err == nil && (!notification || !connection.closing) {
		connection.err = connection.output.Encode(value)
		if connection.err != nil {
			connection.cancel()
		}
	}
}

func (connection *sdkConnection) stop() {
	connection.mu.Lock()
	connection.closing = true
	connection.mu.Unlock()
	connection.cancel()
}

func (connection *sdkConnection) result(id json.RawMessage, value any) {
	connection.frame(map[string]any{"jsonrpc": "2.0", "id": id, "result": value}, false)
}

func (connection *sdkConnection) failure(id json.RawMessage, message string) {
	connection.frame(map[string]any{"jsonrpc": "2.0", "id": id,
		"error": rpcError{-32603, message}}, false)
}

type sdkRuntime struct {
	ctx      context.Context
	app      harness.App
	conn     *sdkConnection
	provider string
	model    string
	sessions map[string]*sdkSession // Owned by the stdio reader.
	work     sync.WaitGroup
}

func serveSDK(ctx context.Context, in io.Reader, out io.Writer, app harness.App) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	conn := &sdkConnection{output: json.NewEncoder(out), cancel: cancel}
	runtime := sdkRuntime{ctx: ctx, app: app, conn: conn, sessions: make(map[string]*sdkSession)}
	if closer, ok := in.(io.Closer); ok {
		stopClosing := context.AfterFunc(ctx, func() { _ = closer.Close() })
		defer stopClosing()
	}
	scanner := bufio.NewScanner(in)
	scanner.Split(sdkLine)
	scanner.Buffer(make([]byte, 4096), (1<<20)+3)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) > 1<<20 {
			conn.stop()
			runtime.work.Wait()
			return harness.Code("rpc_input")
		}
		if !utf8.Valid(line) {
			continue
		}
		var request struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(line, &request) != nil || len(request.ID) == 0 ||
			string(request.ID) == "null" || !validID(request.ID) || request.Method == "" {
			continue // The pinned upstream transport ignores malformed lines and notices.
		}
		if request.Method == "shutdown" {
			conn.stop()
			runtime.work.Wait()
			conn.result(request.ID, map[string]any{})
			if conn.err != nil {
				return harness.Code("rpc_output")
			}
			return nil
		}
		runtime.dispatch(request.ID, request.Method, request.Params)
	}
	conn.stop()
	runtime.work.Wait()
	if conn.err != nil {
		return harness.Code("rpc_output")
	}
	if scanner.Err() != nil {
		return harness.Code("rpc_input")
	}
	return nil
}

func sdkLine(data []byte, eof bool) (int, []byte, error) {
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		return i + 1, bytes.TrimSuffix(data[:i], []byte("\r")), nil
	}
	if eof {
		return len(data), nil, nil
	}
	return 0, nil, nil
}

func (r *sdkRuntime) dispatch(id json.RawMessage, method string, params json.RawMessage) {
	switch method {
	case "initialize":
		if err := r.initialize(params); err != nil {
			r.conn.failure(id, err.Error())
		} else {
			r.conn.result(id, map[string]any{"serverInfo": map[string]string{
				"name": "deepseek-harness-sdk-runtime", "version": "0.0.1",
			}})
		}
	case "session/prompt", "session/query":
		if err := r.admit(id, method, params); err != nil {
			r.conn.failure(id, err.Error())
		}
	case "session/wait", "session/resume":
		if err := r.sessionRequest(id, method, params); err != nil {
			r.conn.failure(id, err.Error())
		}
	default:
		r.conn.failure(id, "unknown_method")
	}
}

func (r *sdkRuntime) initialize(raw json.RawMessage) error {
	var params struct {
		CWD      string `json:"cwd"`
		Provider string `json:"provider"`
		Model    string `json:"model"`
	}
	if json.Unmarshal(raw, &params) != nil || params.CWD == "" || strings.TrimSpace(params.Model) == "" {
		return harness.Code("invalid_initialize")
	}
	if r.provider != "" {
		return harness.Code("already_initialized")
	}
	values, _ := object(raw)
	for _, option := range []string{"maxTokens", "reasoningEffort", "approvalRequests", "capabilities"} {
		if values[option] != nil {
			return harness.Code("unsupported_initialize_option")
		}
	}
	switch params.Provider {
	case "scripted":
		r.app.Model = harness.Scripted{}
	case "deepseek-official":
		model, err := harness.NewMessagesDeepSeek(os.Getenv("DEEPSEEK_BASE_URL"), params.Model, os.Getenv("DEEPSEEK_API_KEY"))
		if err != nil {
			return err
		}
		r.app.Model = model
	default:
		return harness.Code("unsupported_provider")
	}
	r.provider, r.model = params.Provider, params.Model
	return nil
}

func (r *sdkRuntime) sessionRequest(id json.RawMessage, method string, raw json.RawMessage) error {
	if r.provider == "" {
		return harness.Code("not_initialized")
	}
	var params struct {
		Session string `json:"sessionId"`
	}
	if json.Unmarshal(raw, &params) != nil || !validSDKSession(params.Session) {
		return harness.Code("invalid_session")
	}
	session := r.sessions[params.Session]
	if method == "session/resume" {
		values, _ := object(raw)
		if values["permissionMode"] != nil {
			return harness.Code("unsupported_permission_mode")
		}
		if session != nil {
			return harness.Code("session_already_open")
		}
		records, err := r.app.Replay(params.Session)
		if err != nil {
			return err
		}
		if len(records) == 0 {
			return harness.Code("unknown_session")
		}
		r.sessions[params.Session] = &sdkSession{id: params.Session, runtime: r, turn: len(records)}
		r.conn.result(id, map[string]any{})
		return nil
	}
	if session == nil {
		return harness.Code("unknown_session")
	}
	r.work.Add(1)
	go func() {
		defer r.work.Done()
		if err := session.wait(r.ctx); err != nil {
			r.conn.failure(id, err.Error())
		} else {
			r.conn.result(id, map[string]any{})
		}
	}()
	return nil
}

func sdkStoreFallback(store *harness.Journal) {
	if store.Root != "" {
		return
	}
	if home := os.Getenv("DSH_HOME"); home != "" {
		store.Root = filepath.Join(home, "lesson-sdk")
	}
}
