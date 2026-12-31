package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/jobs"
	"dsh-lesson/internal/pwsh"
	"dsh-lesson/internal/toolinput"
)

func jobNotice(source map[string]any) bool {
	summary, ok := source["summary"].(string)
	return len(source) == 3 && source["kind"] == "tool-jobs" && source["form"] == "notice" && ok && summary != ""
}

func (s *sdkSession) sendJobNotice(n jobs.Notice) (string, error) {
	id, err := newSDKMessageID()
	if err != nil {
		return "", err
	}
	m := sdkUserMessage{ID: id, Role: "user", Source: map[string]any{"kind": "tool-jobs", "form": "notice", "summary": n.Summary}, Content: []sdkBlock{{Type: "text", Text: &n.Text}}}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runtime.ctx.Err() != nil {
		return "", context.Canceled
	}
	opts := s.runtime.commands
	if !opts.Quiet && s.idle == nil && s.maintenance == nil && (opts.MaxWakes == 0 || s.jobWakes < opts.MaxWakes) {
		if err := s.enqueueSDKJobLocked(sdkJob{prompt: n.Text, message: m}); err != nil {
			return "", err
		}
		s.jobWakes++
		s.kickLocked()
	} else if err := s.queueStepInputLocked(m); err != nil {
		return "", err
	}
	if s.jobPending == nil {
		s.jobPending = map[string]bool{}
	}
	s.jobPending[id] = true
	return id, nil
}

func (s *sdkSession) withdrawJobNotice(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	// A claim may still be rejected before user/message commits.
	pending := s.jobPending[id]
	delete(s.jobPending, id)
	for i, m := range s.directory.notices {
		if m.ID != id || !jobNotice(m.Source) {
			continue
		}
		change := nextStepSplice(i, 1)
		change.Outcome = "canceled"
		if err := s.recordLocked("agent/inbox/spliced", change, true); err != nil {
			return false
		}
		s.directory.notices = slices.Delete(s.directory.notices, i, i+1)
		return true
	}
	return pending
}

func (s *sdkSession) jobInput() (<-chan struct{}, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.directory.notices {
		if m.Source["kind"] == "user" {
			return nil, true
		}
	}
	if s.stepReady == nil {
		s.stepReady = make(chan struct{})
	}
	return s.stepReady, false
}

func (s *sdkSession) commandTool(spec toolinput.Spec) harness.Tool {
	tool := harness.Tool{Definition: spec.Definition()}
	if spec.Parallel {
		tool.ConcurrencySafe = func(any) bool { return true }
	}
	tool.RunCallContent = func(ctx context.Context, args map[string]any, callID string) harness.ToolOutput {
		if msg := spec.Issues(args); msg != "" {
			return toolinput.Invalid(msg)
		}
		if ctx.Err() != nil {
			return harness.ToolOutput{Text: "Error: tool call aborted", Code: "ABORTED"}
		}
		registry := s.runtime.jobs
		switch spec.Name {
		case "bash", "pwsh":
			return s.runCommand(ctx, callID, args)
		case "job_list":
			return harness.ToolOutput{Text: registry.List(s.id)}
		}
		id, _ := args["job_id"].(string)
		if trimSystemText(id) == "" {
			return toolinput.Invalid("invalid job_id: expected a non-empty string, got " + sdkJSONString(id))
		}
		if spec.Name == "job_kill" {
			reason, _ := args["reason"].(string)
			return registry.Kill(s.id, id, reason)
		}
		cfg := s.runtime.commands
		ms := float64(cfg.Wait)
		if n, ok := args["timeout_ms"].(float64); ok {
			if n <= 0 {
				return toolinput.Invalid("invalid timeout_ms: expected a positive number of milliseconds, got " + sdkJSONString(n))
			}
			ms = n
		}
		wait := 0
		if args["wait"] == true {
			wait = max(1, int(min(ms, float64(cfg.MaxWait))))
		}
		return registry.Read(ctx, s.id, id, wait)
	}
	return tool
}

// Rebuild the managed values for this owner. In particular a provider key,
// inherited DSH_* variable or noninteractive startup script is not a shell input.
func (s *sdkSession) commandEnvironment() []string {
	var env []string
	for _, v := range os.Environ() {
		k, _, _ := strings.Cut(v, "=")
		if sdkPrivateEnv(k) {
			continue
		}
		// Keep ordinary shell settings. In particular do not inherit
		// provider configuration, startup hooks or credential helpers.
		switch strings.ToUpper(k) {
		case "SYSTEMROOT", "USERPROFILE", "WINDIR", "PROGRAMFILES", "PATHEXT", "COMSPEC", "LOCALAPPDATA", "APPDATA", "PATH", "HOME", "TMPDIR", "TMP", "TEMP", "LANG", "LC_ALL", "LC_CTYPE", "LC_MESSAGES", "TZ", "TERM", "SHELL", "USER", "LOGNAME", "NO_COLOR", "COLORTERM":
		default:
			continue
		}
		if strings.Contains(v, "://") && strings.Contains(v, "@") {
			continue
		}
		env = append(env, v)
	}
	env = append(env, "DSH_HOME="+sdkDSHHome(), "DSH_SESSION_ID="+s.id, "DSH_SHELL=1", "DSH_PROFILE=sdk-minimal")
	if node, err := exec.LookPath("node"); err == nil {
		env = append(env, "DSH_NODE_EXECUTABLE="+node)
	}
	return env
}

func (s *sdkSession) runCommand(ctx context.Context, callID string, args map[string]any) harness.ToolOutput {
	cfg := s.runtime.commands
	kind := "bash"
	if cfg.Power {
		kind = "pwsh"
	}
	command, _ := args["command"].(string)
	if trimSystemText(command) == "" || strings.ContainsRune(command, 0) {
		return toolinput.Invalid("invalid command: expected a non-empty string")
	}
	if trimSystemText(args["description"].(string)) == "" {
		return toolinput.Invalid("invalid description: expected a non-empty string")
	}
	ms := float64(cfg.Timeout)
	if n, ok := args["timeoutMs"].(float64); ok {
		if n <= 0 {
			return toolinput.Invalid("invalid timeoutMs: expected a positive number, got " + sdkJSONString(n))
		}
		ms = n
	}
	bg := args["run_in_background"] == true
	if bg && !cfg.AllowsBackground() {
		return toolinput.Invalid("run_in_background is disabled for this deployment (enableRunInBackground: false)")
	}
	s.mu.Lock()
	root := s.directory.current
	mode := s.permissions.effective(s.runtime.permissions.defaults(s.runtime.approval.policy)).sandbox
	s.mu.Unlock()
	cwd := root
	if wd, ok := args["workdir"].(string); ok {
		if strings.ContainsRune(wd, 0) {
			return toolinput.Invalid("invalid workdir")
		}
		if filepath.IsAbs(wd) {
			cwd = filepath.Clean(wd)
		} else {
			cwd = filepath.Join(root, wd)
		}
	}
	requested, _ := args["sandbox_permissions"].(string)
	why, hasWhy := args["justification"].(string)
	invalid := func(text string) harness.ToolOutput {
		return *sdkGateError("SandboxEscalationError", "SANDBOX_ESCALATION_INVALID_ARGUMENT", "invalid escalation: "+text)
	}
	if requested == "" && hasWhy {
		return invalid("justification is only valid together with sandbox_permissions")
	}
	if requested != "" && requested != mode {
		if trimSystemText(why) == "" {
			return invalid("sandbox_permissions requires a justification")
		}
		if mode != sdkFullAccess {
			var call harness.ToolCall
			call.ID, call.Function.Name, call.Function.Arguments = callID, kind, sdkJSONString(args)
			result, err := s.requestToolApproval(ctx, call, why)
			if err != nil {
				return *sdkGateError("ApprovalError", "APPROVAL_UNAVAILABLE", "sandbox approval failed")
			}
			if result != nil {
				return *result
			}
			mode = requested
		}
	}
	// Workdir controls the child process only. Changing it must never widen
	// the workspace root passed to the file sandbox.
	shell, argv, env := "bash", []string{"-c", command}, s.commandEnvironment()
	if cfg.Power {
		shell, argv = pwsh.Command(cfg.Program, command)
		env = pwsh.Environment(env)
	}
	program, params, err := sdkSandboxCommand(root, mode, s.runtime.permissions.additionalRoots, shell, argv)
	if err != nil {
		var issue *sdkSandboxError
		if errors.As(err, &issue) {
			return *sdkGateError(issue.name, harness.Code(issue.code), issue.message)
		}
		return *sdkGateError("SubprocessError", "SUBPROCESS_SPAWN_NOT_FOUND", fmt.Sprintf("cannot start %q", shell))
	}
	owner := jobs.Owner{ID: s.id, Record: s.event, Deliver: s.sendJobNotice, Withdraw: s.withdrawJobNotice, UserInput: s.jobInput}
	return s.runtime.jobs.Run(ctx, jobs.Command{Owner: owner, ID: callID, Label: command, Cwd: cwd, Kind: kind, Program: program, Args: params, Env: env, Background: bg, Timeout: max(1, int(min(ms, float64(cfg.MaxTimeout))))})
}
