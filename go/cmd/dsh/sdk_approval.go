package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"dsh-lesson/harness"
)

const (
	preToolUse    = "PreToolUse"
	postToolUse   = "PostToolUse"
	sdkHookSource = "hooks-claude-code"
)

type sdkApprovalConfig struct {
	policy      string
	bashLocal   bool
	hooks       map[string][]sdkCommandHook
	projectDir  *string
	stderrLimit int
}

type sdkCommandHook struct {
	command string
	timeout time.Duration
	matcher *regexp.Regexp
	pattern *string
}

func (config *sdkApprovalConfig) insert(id string, fields map[string]any) bool {
	switch id {
	case "approval":
		policy := "ask"
		if value, ok := fields["policy"]; ok {
			policy, _ = value.(string)
			if policy != "ask" && policy != "never" {
				return false
			}
		}
		config.policy = policy
		return len(fields) == 0 || len(fields) == 1 && fields["policy"] != nil
	case "bash-local":
		config.bashLocal = true
		return len(fields) == 0
	case "hooks-claude-code":
		path, ok := fields["configPath"].(string)
		if !ok || path == "" {
			return false
		}
		timeout := 600 * time.Second
		config.stderrLimit = 500
		var pluginRoot *string
		for key, value := range fields {
			switch key {
			case "configPath":
			case "pluginRoot", "projectDir":
				dir, ok := value.(string)
				if !ok {
					return false
				}
				if key == "projectDir" {
					config.projectDir = &dir
				} else {
					pluginRoot = &dir
				}
			case "defaultTimeoutMs", "stderrSummaryMaxChars":
				number, ok := catalogInteger(value)
				if !ok || number > 2147483647 {
					return false
				}
				if key == "defaultTimeoutMs" {
					timeout = min(600*time.Second, time.Duration(number)*time.Millisecond)
				} else {
					config.stderrLimit = int(number)
				}
			default:
				return false
			}
		}
		config.hooks = sdkReadCommandHooks(path, timeout, pluginRoot, config.projectDir)
		return true
	default:
		return false
	}
}

func sdkReadCommandHooks(path string, timeout time.Duration, pluginRoot, projectDir *string) map[string][]sdkCommandHook {
	raw, err := os.ReadFile(path)
	var config map[string]any
	if err != nil || json.Unmarshal(raw, &config) != nil {
		return nil // The upstream bridge registers no hooks on an unreadable file.
	}
	if nested, ok := config["hooks"].(map[string]any); ok {
		config = nested
	}
	byPoint := make(map[string][]sdkCommandHook)
	for _, point := range []string{preToolUse, postToolUse, sessionStart, userPromptSubmit, hookStop, subagentStart, subagentStop} {
		groups, _ := config[point].([]any)
		byPoint[point] = parseSDKCommandHooks(groups, timeout, pluginRoot, projectDir)
	}
	return byPoint
}

func parseSDKCommandHooks(groups []any, timeout time.Duration, pluginRoot, projectDir *string) []sdkCommandHook {
	var result []sdkCommandHook
	for _, value := range groups {
		group, _ := value.(map[string]any)
		rawHooks, _ := group["hooks"].([]any)
		var hooks []sdkCommandHook
		for _, entry := range rawHooks {
			hook, _ := entry.(map[string]any)
			command, ok := hook["command"].(string)
			kind, _ := hook["type"].(string)
			if !ok || kind != "" && kind != "command" {
				continue
			}
			if pluginRoot != nil {
				command = strings.ReplaceAll(command, "${CLAUDE_PLUGIN_ROOT}", *pluginRoot)
			}
			if projectDir != nil {
				command = strings.ReplaceAll(command, "${CLAUDE_PROJECT_DIR}", *projectDir)
			}
			limit := timeout
			if seconds, ok := hook["timeout"].(float64); ok && seconds > 0 {
				limit = max(time.Millisecond, time.Duration(min(seconds, 600)*float64(time.Second)))
			}
			hooks = append(hooks, sdkCommandHook{command: command, timeout: limit})
		}
		if len(hooks) == 0 {
			continue
		}
		if pattern, ok := group["matcher"].(string); ok {
			var matcher *regexp.Regexp
			if pattern != "" && pattern != "*" {
				var err error
				matcher, err = regexp.Compile(pattern)
				if err != nil {
					return nil
				}
			}
			for i := range hooks {
				hooks[i].pattern, hooks[i].matcher = &pattern, matcher
			}
		}
		result = append(result, hooks...)
	}
	return result
}

type sdkHookOutput struct {
	decision, reason, stderr, additionalContext string
	exitCode                                    *int
}

// Retain the same bounded output used by the local Bash executor.
type sdkHookBuffer struct{ data bytes.Buffer }

func (buffer *sdkHookBuffer) Write(data []byte) (int, error) {
	_, _ = buffer.data.Write(data[:min(len(data), 64000-buffer.data.Len())])
	return len(data), nil
}

func runSDKCommandHook(ctx context.Context, hook sdkCommandHook, point, cwd, projectDir, payload string) sdkHookOutput {
	ctx, cancel := context.WithTimeout(ctx, hook.timeout)
	defer cancel()
	command := exec.CommandContext(ctx, "bash", "-c", hook.command)
	configureHookProcess(command)
	command.WaitDelay = time.Second
	command.Dir, command.Stdin = cwd, strings.NewReader(payload+"\n")
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if !sdkPrivateEnv(name) {
			command.Env = append(command.Env, entry)
		}
	}
	command.Env = append(command.Env, "CLAUDE_PROJECT_DIR="+projectDir, "NO_COLOR=1", "TERM=dumb", "PAGER=cat", "GIT_PAGER=cat", "DSH_SHELL=1")
	var stdout, stderr sdkHookBuffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	output := sdkHookOutput{stderr: strings.TrimSpace(stderr.data.String())}
	if command.ProcessState != nil && command.ProcessState.ExitCode() >= 0 {
		code := command.ProcessState.ExitCode()
		output.exitCode = &code
	}
	if ctx.Err() != nil {
		return output
	}
	if err != nil {
		var exited *exec.ExitError
		if errors.As(err, &exited) && exited.ExitCode() == 2 {
			output.decision, output.reason = "block", output.stderr
		}
		return output
	}
	decoded, _ := object(json.RawMessage(stdout.data.Bytes()))
	decision, _ := stringValue(decoded["decision"])
	if decision == "approve" || decision == "block" {
		output.decision = decision
	}
	output.reason, _ = stringValue(decoded["reason"])
	specific, _ := object(decoded["hookSpecificOutput"])
	if event, _ := stringValue(specific["hookEventName"]); event == point {
		output.additionalContext, _ = stringValue(specific["additionalContext"])
		if decision, _ := stringValue(specific["permissionDecision"]); slices.Contains([]string{"allow", "ask", "deny"}, decision) {
			output.decision = decision
		}
		if reason, ok := stringValue(specific["permissionDecisionReason"]); ok {
			output.reason = reason
		}
	}
	if output.decision == "" && string(decoded["continue"]) == "false" {
		output.decision = "stop"
	}
	return output
}

func sdkHookRank(decision string) int {
	switch decision {
	case "deny", "block":
		return 2
	case "ask":
		return 1
	}
	return 0
}

func sdkGateError(name string, code harness.Code, message string) *harness.ToolOutput {
	return &harness.ToolOutput{Text: "Error: " + message, Code: code, ErrorName: name, OmitErrorReason: true}
}

type sdkHookDecision struct {
	rank   int
	reason string
	hints  []string
}

// Keep reasons at the strongest rank. Context is orthogonal to permission.
type sdkHookMerge struct {
	rank    int
	reasons []string
	hints   []string
}

func (m *sdkHookMerge) add(out sdkHookOutput) {
	if out.additionalContext != "" {
		m.hints = append(m.hints, out.additionalContext)
	}
	rank := sdkHookRank(out.decision)
	if rank == 0 || rank < m.rank {
		return
	}
	if rank > m.rank {
		m.rank = rank
		m.reasons = nil
	}
	if out.reason != "" {
		m.reasons = append(m.reasons, out.reason)
	}
}

func (m sdkHookMerge) result() sdkHookDecision {
	return sdkHookDecision{rank: m.rank, reason: strings.Join(m.reasons, "\n\n"), hints: m.hints}
}

// Every matched handler is audited. Only reasons at the winning rank survive,
// while additional context always keeps handler order.
func (s *sdkSession) runHooks(ctx context.Context, turn int, point, subject string, data map[string]any) (sdkHookDecision, error) {
	config := s.runtime.approval
	if !config.bashLocal {
		return sdkHookDecision{}, nil
	}

	var merged sdkHookMerge
	var cwd, projectDir, payload string
	for _, hook := range config.hooks[point] {
		if hook.matcher != nil && !hook.matcher.MatchString(subject) {
			continue
		}
		if ctx.Err() != nil {
			return sdkHookDecision{}, nil
		}
		if cwd == "" {
			var err error
			s.mu.Lock()
			if point == subagentStart || point == subagentStop {
				cwd = s.directory.current
			} else {
				cwd, err = s.ensureDirectoryLocked()
			}
			s.mu.Unlock()
			if err != nil {
				return sdkHookDecision{}, err
			}
			projectDir = cwd
			if config.projectDir != nil {
				projectDir = *config.projectDir
			}
			data["session_id"], data["transcript_path"] = s.id, ""
			data["hook_event_name"], data["cwd"] = point, cwd
			payload = sdkJSONString(data)
		}
		handler := fmt.Sprintf("claude-code:%s:%d", point, s.runtime.hookID.Add(1))
		event := map[string]any{"turn": turn, "point": point, "handlerId": handler, "dialect": "claude-code"}
		if hook.pattern != nil {
			event["matcher"] = *hook.pattern
		}
		if turn > 0 {
			if err := s.event("hook/invoked", event); err != nil {
				return sdkHookDecision{}, err
			}
		}
		started := time.Now()
		output := runSDKCommandHook(ctx, hook, point, cwd, projectDir, payload)

		decision := output.decision
		if decision == "" {
			decision = "pass"
		}
		event = map[string]any{"turn": turn, "point": point, "handlerId": handler,
			"decision": decision, "durationMs": float64(time.Since(started)) / float64(time.Millisecond)}
		if output.exitCode != nil {
			event["exitCode"] = *output.exitCode
		}
		if output.stderr != "" {
			event["stderrSummary"] = sdkHookSummary(output.stderr, config.stderrLimit)
		}
		if turn > 0 {
			if err := s.event("hook/result", event); err != nil {
				return sdkHookDecision{}, err
			}
		}
		merged.add(output)
	}
	if ctx.Err() != nil {
		return sdkHookDecision{}, nil
	}
	return merged.result(), nil
}

func (s *sdkSession) runToolHooks(ctx context.Context, turn int, point string, call harness.ToolCall, args map[string]any, response string) (sdkHookDecision, error) {
	name := call.Function.Name
	data := map[string]any{"tool_name": name, "tool_input": args, "tool_use_id": call.ID}
	if point == postToolUse {
		data["tool_response"] = response
	}
	return s.runHooks(ctx, turn, point, name, data)
}

func (s *sdkSession) beforeTool(ctx context.Context, turn int, call harness.ToolCall, args map[string]any) (*harness.ToolOutput, error) {
	decision, err := s.runToolHooks(ctx, turn, preToolUse, call, args, "")
	if err != nil {
		return nil, err
	}
	reason := decision.reason
	switch decision.rank {
	case 2:
		if reason == "" {
			reason = "blocked by PreToolUse hook"
		}
		return sdkGateError("HookError", "HOOK_DENIED", reason), nil
	case 1:
		return s.requestToolApproval(ctx, call, reason)
	}
	return nil, nil
}

func (s *sdkSession) afterTool(ctx context.Context, turn int, call harness.ToolCall, response string) (harness.SDKToolReview, error) {
	args := map[string]any{}
	if raw := call.Function.Arguments; raw != "" && (json.Unmarshal([]byte(raw), &args) != nil || args == nil) {
		return harness.SDKToolReview{}, nil
	}
	decision, err := s.runToolHooks(ctx, turn, postToolUse, call, args, response)
	if err != nil {
		return harness.SDKToolReview{}, err
	}
	return decision.review(), nil
}

// A post-execution block changes what is published, not what was executed.
// Never decorate the original result: its success metadata would leak through.
func (decision sdkHookDecision) review() harness.SDKToolReview {
	review := harness.SDKToolReview{Context: decision.hints}
	if decision.rank == 2 {
		reason := decision.reason
		if reason == "" {
			reason = "blocked by PostToolUse hook"
		}
		review.Replacement = &harness.ToolOutput{Text: reason, Code: "HOOK_BLOCKED", ErrorName: "HookError", OmitErrorReason: true}
	}
	return review
}

func sdkHookMessage(texts []string) (sdkUserMessage, error) {
	id, err := newSDKMessageID()
	if err != nil {
		return sdkUserMessage{}, err
	}
	content := make([]sdkBlock, len(texts))
	for i := range texts {
		content[i] = sdkBlock{Type: "text", Text: &texts[i]}
	}
	message := sdkUserMessage{ID: id, Role: "user", Content: content, Source: map[string]any{"kind": sdkHookSource}}
	return message, nil
}

func (s *sdkSession) enqueueHookContext(texts []string) error {
	message, err := sdkHookMessage(texts)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.queueStepInputLocked(message)
}

func sdkHookSummary(text string, limit int) string {
	count := 0
	for index, r := range text {
		count++
		if r > 0xffff {
			count++
		}
		if count > limit {
			return text[:index] + "…"
		}
	}
	return text
}

func (s *sdkSession) requestToolApproval(ctx context.Context, call harness.ToolCall, reason string) (*harness.ToolOutput, error) {
	name := call.Function.Name
	s.mu.Lock()
	policy := s.permissions.effective(s.runtime.permissions.defaults(s.runtime.approval.policy)).approval
	s.mu.Unlock()
	if policy == "" {
		if reason == "" {
			reason = fmt.Sprintf("tool %q requires approval (not yet supported)", name)
		}
		return sdkGateError("ApprovalError", "APPROVAL_UNAVAILABLE", reason), nil
	}
	id := sdkRequestUUID()
	params := map[string]string{"toolName": name, "callId": call.ID}
	if reason != "" {
		params["reason"] = reason
	}
	params["id"] = id
	if err := s.event("approval/asked", params); err != nil {
		return nil, err
	}
	delete(params, "id")
	params["sessionId"] = s.id
	outcome := "unavailable"
	switch {
	case ctx.Err() != nil:
		outcome = "cancelled"
	case policy == "never":
		outcome = "rejected"
	case s.runtime.acpPermission != nil:
		outcome = s.runtime.acpPermission(ctx, call.ID)
	case s.runtime.approvalRequests:
		reply := s.runtime.hostRequests.request(ctx, "approval/request", params, nil)
		// The SDK transport can close before the host answers. It then
		// stops being an answerer, so the pending decision is unavailable.
		if !reply.failed {
			value, _ := object(reply.value)
			answer, _ := stringValue(value["outcome"])
			if slices.Contains([]string{"allowed-once", "rejected", "cancelled"}, answer) {
				outcome = answer
			}
		}
	}
	if err := s.event("approval/decided", map[string]string{"id": id, "outcome": outcome}); err != nil {
		return nil, err
	}
	if outcome == "allowed-once" || ctx.Err() != nil && outcome == "cancelled" {
		return nil, nil
	}
	switch outcome {
	case "rejected":
		return sdkGateError("ApprovalError", "APPROVAL_REJECTED", fmt.Sprintf("the user rejected tool %q", name)), nil
	case "cancelled":
		return sdkGateError("ApprovalError", "APPROVAL_CANCELLED", fmt.Sprintf("approval for tool %q was cancelled", name)), nil
	default:
		return sdkGateError("ApprovalError", "APPROVAL_UNAVAILABLE", fmt.Sprintf("tool %q requires approval, but no approval channel is available", name)), nil
	}
}
