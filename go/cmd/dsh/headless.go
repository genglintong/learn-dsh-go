package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/headless"
	"dsh-lesson/internal/launcher"
	"dsh-lesson/internal/preset"
	"dsh-lesson/profiles"
)

func oneShotID() (string, error) {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", harness.Code("session_io")
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	return fmt.Sprintf("session-%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

func validateAdoption(cwd string, log *sdkTimeline, rows []sdkEventRow) error {
	if !log.native {
		return errors.New("headless requires a persisted Session")
	}
	if log.origin == "" {
		return errors.New("session recorded no working directory, so it cannot be adopted")
	}
	if cwd != log.origin {
		return errors.New("session was recorded in another working directory")
	}
	if log.initialPreset != "" || log.deliveryHeader["agentPreset"] != nil {
		return errors.New("session runs under an agent preset the one-shot runner does not compose")
	}
	for _, row := range rows {
		if row.Event.Type == preset.Selected {
			return errors.New("session has an agent preset this runner cannot compose")
		}
	}
	return nil
}

// Don't reflect arbitrary CLI input, HTTP bodies, environment or filesystem
// paths into a startup diagnostic.
func oneShotFailure(e error) string {
	switch e.Error() {
	case "unknown_session":
		return "session does not exist; omit --session-id to start a new Session"
	case "session_already_open":
		return "session is already open"
	case "session was recorded in another working directory", "session recorded no working directory, so it cannot be adopted",
		"headless requires a persisted Session", "session runs under an agent preset the one-shot runner does not compose",
		"session has an agent preset this runner cannot compose", "session_corrupt", "session_io", "invalid_config", "session_format_unsupported", "invalid_session":
		return e.Error()
	}
	if strings.HasPrefix(e.Error(), "subagent session ") {
		return "a subagent session cannot be driven directly"
	}
	return "could not complete headless task"
}

func (r *sdkRuntime) runOnce(opts headless.Options, task, cwd string, p *headless.Projection) error {
	init, _ := json.Marshal(map[string]string{"cwd": cwd, "provider": "deepseek-official", "model": "deepseek-flash"})
	if e := r.initialize(init); e != nil {
		return e
	}
	if !r.sessionStorage.validID(p.ID) {
		return harness.Code("invalid_session")
	}
	r.oneShot = true
	r.systemSections[sdkHarnessIdentity] = "You are an AI agent powered by DeepSeek Harness."
	r.systemSections[sdkPersonaSection] = "You are a coding agent powered by the deepseek-flash model."
	r.beforeRestore = func(log *sdkTimeline, rows []sdkEventRow) error { return validateAdoption(cwd, log, rows) }
	s, e := r.openSession(p.ID, opts.SessionID != "", opts.Permission)
	if e != nil {
		return e
	}
	if e = s.wait(r.ctx); e != nil {
		return e
	}
	if e = s.applyRunPolicy(opts.Approval); e != nil {
		return e
	}
	s.mu.Lock()
	e = p.Begin(cwd, s.seq+1)
	if !p.JSON {
		s.observeChunk = p.Stream
	}
	s.observe = func(id string, event sdkEvent) error {
		if id != s.id {
			return nil
		}
		return p.Observe(id, event.Seq, event.Type, event.Data, event.SurfaceOp == "append")
	}
	s.mu.Unlock()
	if e != nil {
		return e
	}
	// Direct follow-up: slash-like text stays user input, never a query.
	if e = s.admitPrompt(json.RawMessage("1"), "session/prompt", "", task, []sdkBlock{{Type: "text", Text: &task}}); e != nil {
		return e
	}
	return s.wait(r.ctx)
}
func (s *sdkSession) applyRunPolicy(policy string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if policy == "" || s.permissions.approval == policy {
		return nil
	}
	if e := s.recordLocked("approval/policy", map[string]string{"policy": policy}, false); e != nil {
		return e
	}
	s.permissions.approval = policy
	return nil
}

func runHeadless(start launcher.Start) int {
	info, err := os.Stdin.Stat()
	opts, e := headless.Parse(start.Args, err == nil && info.Mode()&os.ModeCharDevice != 0)
	p := headless.Projection{Out: os.Stdout, Diagnostic: os.Stderr, JSON: opts.JSON, ID: opts.SessionID}
	if e != nil {
		return p.Fail(e.Error(), true)
	}
	if opts.Help {
		fmt.Print(headless.Help)
		return 0
	}
	if os.Getenv("DSH_STORE") != "" {
		return p.Fail("headless requires native session storage", false)
	}
	if sdkDSHHome() == "" {
		home, e := os.UserHomeDir()
		if e != nil || os.Setenv("DSH_HOME", filepath.Join(home, ".dsh-lesson")) != nil {
			return p.Fail("no session directory", false)
		}
	}
	start.Paths = append(start.Paths, opts.Patches...)
	cfg, e := loadSDKLayers(start, profiles.Headless(runtime.GOOS))
	if e != nil {
		return p.Fail(oneShotFailure(e), false)
	}
	if opts.Permission != "" && cfg.permissions.resolve(opts.Permission) != nil {
		return p.Fail("permission: unknown preset (known: read-only, workspace-write, danger-full-access)", false)
	}
	if mode := os.Getenv("DSH_PERMISSION_MODE"); mode != "" {
		if !sdkSandboxMode(mode) {
			return p.Fail("invalid permission mode", false)
		}
		cfg.permissions.defaultPreset = mode
		cfg.permissions.mode = mode
		cfg.approval.policy = cfg.permissions.presets[mode].approval
	}
	cfg.permissions.additionalRoots = append(cfg.permissions.additionalRoots, opts.Roots...)
	task, e := opts.ReadTask(os.Stdin)
	if e != nil {
		return p.Fail(e.Error(), false)
	}
	if p.ID == "" {
		p.ID, e = oneShotID()
		if e != nil {
			return p.Fail(oneShotFailure(e), false)
		}
	}
	cwd, e := os.Getwd()
	if e == nil {
		cwd, e = filepath.EvalSymlinks(cwd)
	}
	if e != nil {
		return p.Fail("could not resolve the working directory", false)
	}
	app, e := boot(true)
	if e != nil {
		return p.Fail(oneShotFailure(e), false)
	}
	e = runSDKRuntime(context.Background(), nil, io.Discard, app, cfg, func(r *sdkRuntime) error { return r.runOnce(opts, task, cwd, &p) })
	if e != nil {
		return p.Fail(oneShotFailure(e), false)
	}
	status, e := p.Finish()
	if e != nil {
		return 1
	}
	return status
}
