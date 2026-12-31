package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"math"
	"unicode/utf8"

	"dsh-lesson/harness"
)

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func serve(ctx context.Context, in io.Reader, out io.Writer, app harness.App) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 4096), (1<<20)+3)
	encoder := json.NewEncoder(out)
	for scanner.Scan() {
		if len(scanner.Bytes()) > 1<<20 {
			return harness.Code("rpc_input")
		}
		response, stop := dispatchRPC(ctx, scanner.Bytes(), app, encoder)
		if response != nil {
			if err := encoder.Encode(response); err != nil {
				return harness.Code("rpc_output")
			}
		}
		if stop {
			return nil
		}
	}
	if scanner.Err() != nil {
		return harness.Code("rpc_input")
	}
	return nil
}

func dispatchRPC(ctx context.Context, line []byte, app harness.App, encoder *json.Encoder) (map[string]any, bool) {
	var value json.RawMessage
	errorResponse := func(id any, code int, message string) map[string]any {
		return map[string]any{"jsonrpc": "2.0", "id": id, "error": rpcError{code, message}}
	}
	if !utf8.Valid(line) || json.Unmarshal(line, &value) != nil {
		return errorResponse(nil, -32700, "parse_error"), false
	}
	req, valid := object(value)
	version, _ := nonemptyString(req["jsonrpc"])
	method, methodOK := nonemptyString(req["method"])
	id, hasID := req["id"]
	if !valid || version != "2.0" || !methodOK || (hasID && !validID(id)) {
		return errorResponse(nil, -32600, "invalid_request"), false
	}

	params, paramsOK := object(req["params"])
	if _, hasParams := req["params"]; !hasParams {
		paramsOK = true
	}
	var result any
	var err error
	var wireError *rpcError
	stop := false
	badParams := &rpcError{-32602, "invalid_params"}
	switch method {
	case "run":
		prompt, promptOK := stringValue(params["prompt"])
		session, sessionOK := nonemptyString(params["session"])
		if _, hasSession := params["session"]; !hasSession {
			sessionOK = true
		}
		stream, eventsOK := optionalBool(params["events"])
		if !paramsOK || !promptOK || !sessionOK || !eventsOK {
			wireError = badParams
		} else {
			var observe harness.Observer
			if stream && hasID {
				observe = func(event harness.Event) error {
					frame := map[string]any{"jsonrpc": "2.0", "method": "run/event",
						"params": map[string]any{"requestId": id, "event": event}}
					if err := encoder.Encode(frame); err != nil {
						return harness.Code("rpc_output")
					}
					return nil
				}
			}
			result, err = app.RunObserved(ctx, prompt, session, observe)
		}
	case "replay":
		session, sessionOK := nonemptyString(params["session"])
		if !paramsOK || !sessionOK {
			wireError = badParams
		} else {
			result, err = app.Replay(session)
		}
	case "shutdown":
		if !paramsOK || len(params) != 0 {
			wireError = badParams
		} else {
			stop = true
		}
	default:
		wireError = &rpcError{-32601, "method_not_found"}
	}
	if !hasID {
		return nil, stop
	}
	if err != nil {
		wireError = &rpcError{-32000, err.Error()}
	}
	if wireError != nil {
		return errorResponse(id, wireError.Code, wireError.Message), stop
	}
	return map[string]any{"jsonrpc": "2.0", "id": id, "result": result}, stop
}

func object(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	var value map[string]json.RawMessage
	err := json.Unmarshal(raw, &value)
	return value, err == nil && value != nil
}

func nonemptyString(raw json.RawMessage) (string, bool) {
	value, ok := stringValue(raw)
	return value, ok && value != ""
}

func stringValue(raw json.RawMessage) (string, bool) {
	var value *string
	if err := json.Unmarshal(raw, &value); err != nil || value == nil {
		return "", false
	}
	return *value, true
}

func validID(raw json.RawMessage) bool {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return false
	}
	switch id := value.(type) {
	case nil, string:
		return true
	case float64:
		return math.Trunc(id) == id && math.Abs(id) <= (1<<53)-1
	default:
		return false
	}
}

func optionalBool(raw json.RawMessage) (bool, bool) {
	if raw == nil {
		return false, true
	}
	var value *bool
	if err := json.Unmarshal(raw, &value); err != nil || value == nil {
		return false, false
	}
	return *value, true
}
