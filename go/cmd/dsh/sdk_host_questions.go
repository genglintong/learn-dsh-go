package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"dsh-lesson/harness"
)

type sdkHostReply struct {
	value       json.RawMessage
	failed      bool
	interrupted bool
}

const sdkQuestionMaxSeconds = 2_147_483
const sdkPendingQuestionNotice = "No answer batch arrived before the timeout. This is pending, not a skipped answer. " +
	"Continue useful independent work. The user can still answer; their reply will be a user message " +
	"identified as answer_to_pending_question with this callId and the original questions. " +
	"Do not treat this as permission."

// Zero means legacy tool mode; timed mode has a positive wait or -1.
func sdkQuestionConfig(fields map[string]any) (int, bool) {
	mode, seconds := "legacy", 120
	for key, value := range fields {
		switch key {
		case "mode":
			var ok bool
			mode, ok = value.(string)
			if !ok || mode != "legacy" && mode != "timed" {
				return 0, false
			}
		case "timeout":
			switch value {
			case -1, int64(-1), float64(-1):
				seconds = -1
			default:
				n, ok := catalogInteger(value)
				if !ok || n > sdkQuestionMaxSeconds {
					return 0, false
				}
				seconds = int(n)
			}
		default:
			return 0, false
		}
	}
	if mode == "legacy" {
		return 0, true
	}
	return seconds, true
}

type sdkHostRequests struct {
	conn    *sdkConnection
	mu      sync.Mutex
	pending map[string]chan sdkHostReply
}

func (host *sdkHostRequests) take(id string) chan sdkHostReply {
	host.mu.Lock()
	defer host.mu.Unlock()
	reply := host.pending[id]
	delete(host.pending, id)
	return reply
}

func (host *sdkHostRequests) accept(id string, received sdkHostReply) {
	if reply := host.take(id); reply != nil {
		reply <- received
	}
}

type sdkHostQuestion struct {
	ID          string            `json:"id"`
	Question    string            `json:"question"`
	Header      *string           `json:"header,omitempty"`
	Options     *[]map[string]any `json:"options,omitempty"`
	MultiSelect *bool             `json:"multiSelect,omitempty"`
	Detail      string            `json:"detail,omitempty"`
	Intent      map[string]string `json:"intent,omitempty"`
}

func (host *sdkHostRequests) request(ctx context.Context, method string, params, cancellation any) sdkHostReply {
	if ctx.Err() != nil {
		return sdkHostReply{interrupted: true}
	}
	var transportID [16]byte
	_, _ = rand.Read(transportID[:])
	id := "req_" + hex.EncodeToString(transportID[:])
	reply := make(chan sdkHostReply, 1)
	host.mu.Lock()
	host.pending[id] = reply
	host.mu.Unlock()
	if !host.conn.frame(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}, true) {
		host.take(id)
		return sdkHostReply{failed: true}
	}
	select {
	case answer := <-reply:
		return answer
	case <-ctx.Done():
		if host.take(id) == nil {
			return <-reply
		}
		if cancellation != nil {
			host.conn.frame(cancellation, false)
		}
		return sdkHostReply{interrupted: true}
	}
}

func sdkRequestUUID() string {
	var id [16]byte
	_, _ = rand.Read(id[:])
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	return uuidFromMessageID("msg-" + hex.EncodeToString(id[:]))
}

func (s *sdkSession) questionTool() harness.Tool {
	const skipped = "An answer item with empty selected and no custom means the user skipped that question: " +
		"continue without it, do not ask it again, and do not treat the skip as permission."
	description := "Ask the user a concise question when you need confirmation, a choice, or missing information before proceeding. " + skipped
	questionsDescription := "Questions to ask the user before continuing."
	defaultSeconds := s.runtime.questionTimeout
	if defaultSeconds != 0 {
		description = "Ask brief, direct, self-contained questions about missing information, preferences, or decisions. " +
			"Use user-facing terms; assume no knowledge of background work or internal names. " +
			"Use distinct stable question IDs. " + skipped + " " +
			"A pending result instead means no answer batch arrived before the timeout and the user can still answer."
		questionsDescription = "Questions to ask the user."
	}
	schema := map[string]any{
		"type": "object", "required": []string{"questions"},
		"properties": map[string]any{"questions": map[string]any{
			"type": "array", "description": questionsDescription,
			"items": map[string]any{
				"type": "object", "additionalProperties": true, "required": []string{"id", "question"},
				"properties": map[string]any{
					"id":       map[string]any{"type": "string", "description": "Stable id for this question; echoed in the answer."},
					"question": map[string]any{"type": "string", "description": "The specific question to ask the user."},
					"header":   map[string]any{"type": "string", "description": `Optional short heading for the question, such as "Confirm" or "Choose Mode".`},
					"options": map[string]any{
						"type": "array", "description": `Optional choices to show the user. If you recommend one, put it first and append "(Recommended)" to that label.`,
						"items": map[string]any{
							"type": "object", "additionalProperties": true, "required": []string{"label"},
							"properties": map[string]any{
								"label":       map[string]any{"type": "string", "description": "Short user-facing option label."},
								"description": map[string]any{"type": "string", "description": "One sentence explaining the tradeoff or impact."},
							},
						},
					},
					"multi_select": map[string]any{"type": "boolean", "description": "Whether the user may select more than one option. Defaults to false."},
				},
			},
		}},
	}
	if defaultSeconds != 0 {
		schema["properties"].(map[string]any)["timeout"] = map[string]string{
			"type":        "integer",
			"description": fmt.Sprintf("Wait seconds for the entire batch (default %d); omit unless the user specifies a duration. Use -1 only when an answer is required before proceeding.", defaultSeconds),
		}
	}
	return harness.Tool{
		Definition: harness.ToolDefinition{Type: "function", Function: harness.ToolSchema{
			Name: "ask_user_question", Parameters: schema, Description: description,
		}},
		RunCallContent: func(ctx context.Context, args map[string]any, callID string) harness.ToolOutput {
			questions, issues := readSDKHostQuestions(args)
			seconds := float64(defaultSeconds)
			if raw, present := args["timeout"]; defaultSeconds != 0 && present {
				var ok bool
				seconds, ok = raw.(float64)
				if !ok || math.Trunc(seconds) != seconds {
					issues = append(issues, `"timeout" must be an integer`)
				}
			}
			if len(issues) != 0 {
				return sdkQuestionArgsError(strings.Join(issues, "; "))
			}
			if defaultSeconds != 0 {
				if seconds != -1 && (seconds < 1 || seconds > sdkQuestionMaxSeconds) {
					return sdkQuestionArgsError("timeout must be -1 or a positive integer up to 2147483 seconds")
				}
				ids := make(map[string]bool, len(questions))
				for _, question := range questions {
					if ids[question.ID] {
						return sdkQuestionArgsError("question id " + sdkJSONString(question.ID) + " must be unique within this call")
					}
					ids[question.ID] = true
				}
			}
			if len(questions) == 0 {
				return sdkQuestionError("EMPTY_QUESTIONS", "ask_user_question requires at least one question")
			}
			return s.askHostQuestions(ctx, questions, callID, int(seconds))
		},
	}
}

func sdkQuestionArgsError(detail string) harness.ToolOutput {
	return harness.ToolOutput{Text: "Error: invalid arguments: " + detail, Code: "INVALID_ARGS",
		ErrorName: "ToolArgsError", OmitErrorReason: true}
}

func (s *sdkSession) askHostQuestions(ctx context.Context, questions []sdkHostQuestion, callID string, seconds int) harness.ToolOutput {
	wait := ctx
	if seconds > 0 {
		var cancel context.CancelFunc
		wait, cancel = context.WithTimeout(ctx, time.Duration(seconds)*time.Second)
		defer cancel()
	}
	var reply sdkHostReply
	if s.runtime.answerQuestions {
		requestID := sdkRequestUUID()
		reply = s.runtime.hostRequests.request(wait, "user-question/ask",
			map[string]any{"requestId": requestID, "sessionId": s.id, "questions": questions},
			map[string]any{"jsonrpc": "2.0", "method": "user-question.cancelled",
				"params": map[string]string{"requestId": requestID, "sessionId": s.id}})
	} else {
		if seconds <= 0 {
			return sdkQuestionError("NO_PROVIDER", "no user-questions answerer accepted the request")
		}
		<-wait.Done()
		reply.interrupted = true
	}
	if ctx.Err() != nil {
		if reply.interrupted && s.runtime.conn.isClosing() {
			if s.runtime.answerQuestions {
				return sdkQuestionError("ASK_ABORTED", "SDK server is shutting down")
			}
			return sdkQuestionError("ASK_ABORTED", "ask_user_question was aborted before the user answered")
		}
		return harness.ToolOutput{Text: "Error: tool call aborted", Code: harness.ToolAborted, ErrorName: "AbortError"}
	}
	if reply.interrupted && wait.Err() == context.DeadlineExceeded {
		return harness.ToolOutput{Text: sdkJSONString(struct {
			Pending bool   `json:"pending"`
			CallID  string `json:"callId"`
			Message string `json:"message"`
		}{true, callID, sdkPendingQuestionNotice})}
	}
	if reply.failed {
		return sdkQuestionError("PROVIDER_ERROR", "SDK host could not answer the user question")
	}
	return renderSDKHostAnswer(reply.value, questions)
}

func readSDKHostQuestions(args map[string]any) ([]sdkHostQuestion, []string) {
	value, exists := args["questions"]
	if !exists {
		return nil, []string{`missing required property "questions"`}
	}
	raw, ok := value.([]any)
	if !ok {
		return nil, []string{`"questions" must be an array`}
	}
	var issues sdkQuestionIssues
	questions := make([]sdkHostQuestion, 0, len(raw))
	for index, entry := range raw {
		path := fmt.Sprintf("questions[%d]", index)
		item, ok := entry.(map[string]any)
		if !ok {
			issues = append(issues, fmt.Sprintf("%q must be an object", path))
			continue
		}
		issues.require(item, path, "id", "question")
		id := issues.stringField(item, path, "id")
		questionText := issues.stringField(item, path, "question")
		question := sdkHostQuestion{Header: issues.stringField(item, path, "header")}
		if value, exists := item["options"]; exists {
			question.Options = issues.options(value, path+".options")
		}
		if value, exists := item["multi_select"]; exists {
			multi, ok := value.(bool)
			if ok {
				question.MultiSelect = &multi
			} else {
				issues = append(issues, fmt.Sprintf("%q must be a boolean", path+".multi_select"))
			}
		}
		if id != nil && questionText != nil {
			question.ID, question.Question = *id, *questionText
			questions = append(questions, question)
		}
	}
	return questions, issues
}

type sdkQuestionIssues []string

func (issues *sdkQuestionIssues) require(fields map[string]any, path string, keys ...string) {
	for _, key := range keys {
		if _, exists := fields[key]; !exists {
			*issues = append(*issues, fmt.Sprintf("missing required property %q", path+"."+key))
		}
	}
}

func (issues *sdkQuestionIssues) stringField(fields map[string]any, path, key string) *string {
	value, exists := fields[key]
	if !exists {
		return nil
	}
	text, ok := value.(string)
	if !ok {
		*issues = append(*issues, fmt.Sprintf("%q must be a string", path+"."+key))
		return nil
	}
	return &text
}

func (issues *sdkQuestionIssues) options(value any, path string) *[]map[string]any {
	options, ok := value.([]any)
	if !ok {
		*issues = append(*issues, fmt.Sprintf("%q must be an array", path))
		return nil
	}
	choices := make([]map[string]any, 0, len(options))
	for index, option := range options {
		optionPath := fmt.Sprintf("%s[%d]", path, index)
		choice, ok := option.(map[string]any)
		if !ok {
			*issues = append(*issues, fmt.Sprintf("%q must be an object", optionPath))
			continue
		}
		issues.require(choice, optionPath, "label")
		issues.stringField(choice, optionPath, "label")
		issues.stringField(choice, optionPath, "description")
		choices = append(choices, choice)
	}
	return &choices
}

func sdkQuestionError(code harness.Code, text string) harness.ToolOutput {
	return harness.ToolOutput{Text: "Error: " + text, Code: code, ErrorName: "UserQuestionError", OmitErrorReason: true}
}

func renderSDKHostAnswer(value json.RawMessage, questions []sdkHostQuestion) harness.ToolOutput {
	bad := sdkQuestionError("BAD_ANSWER", "SDK host must answer each question id exactly once with selected labels and optional custom text")
	fields, ok := object(value)
	if !ok {
		return bad
	}
	if cancelled, exists := fields["cancelled"]; exists {
		if len(fields) == 1 && string(cancelled) == "true" {
			return sdkQuestionError("ASK_CANCELLED", "The user dismissed the SDK question")
		}
		return bad
	}
	var entries []json.RawMessage
	if json.Unmarshal(fields["answers"], &entries) != nil || len(entries) != len(questions) {
		return bad
	}
	type answer struct {
		ID       string   `json:"id"`
		Selected []string `json:"selected"`
		Custom   *string  `json:"custom,omitempty"`
	}
	answers := make([]answer, 0, len(entries))
	ids := make(map[string]bool, len(entries))
	for _, entry := range entries {
		item, ok := object(entry)
		if !ok {
			return bad
		}
		var id *string
		var selected []*string
		if json.Unmarshal(item["id"], &id) != nil || id == nil || ids[*id] ||
			json.Unmarshal(item["selected"], &selected) != nil || selected == nil {
			return bad
		}
		result := answer{ID: *id, Selected: make([]string, 0, len(selected))}
		for _, label := range selected {
			if label == nil {
				return bad
			}
			result.Selected = append(result.Selected, *label)
		}
		if custom, exists := item["custom"]; exists && (json.Unmarshal(custom, &result.Custom) != nil || result.Custom == nil) {
			return bad
		}
		ids[*id] = true
		answers = append(answers, result)
	}
	for _, question := range questions {
		if !ids[question.ID] {
			return bad
		}
	}
	return harness.ToolOutput{Text: sdkJSONString(struct {
		Answers []answer `json:"answers"`
	}{answers})}
}
