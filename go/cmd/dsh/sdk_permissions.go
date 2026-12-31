package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"dsh-lesson/harness"
	"go.yaml.in/yaml/v3"
)

const (
	sdkReadOnly       = "read-only"
	sdkWorkspaceWrite = "workspace-write"
	sdkFullAccess     = "danger-full-access"
	sdkApprovalNotice = "user-approval"
)

type sdkPermissionSpec struct{ sandbox, approval string }

type sdkPermissionConfig struct {
	mode            string
	additionalRoots []string
	defaultPreset   string
	presets         map[string]sdkPermissionSpec
	names           []string
}

type sdkPermissions struct {
	preset string
	sdkPermissionSpec
}

func sdkApprovalNoticeName(policy string) string {
	if policy == "never" {
		return "never ask the user for approval"
	}
	return "ask the user for approval"
}

func (s *sdkSession) executePermission(request sdkCommandRequest, id, args string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := strings.TrimFunc(args, sdkCommandSpace)
	config := s.runtime.permissions
	if name == "" {
		current := config.current(s.permissions.preset, s.permissions.effective(config.defaults(s.runtime.approval.policy)))
		return s.finishCommandLocked(request, id, sdkCommandOutcome{Kind: "success", Text: fmt.Sprintf("current preset %s (available: %s)", current, strings.Join(config.names, ", "))})
	}
	spec, known := config.presets[name]
	if !known {
		text := fmt.Sprintf("unknown preset \"%s\" (available: %s)", name, strings.Join(config.names, ", "))
		return s.finishCommandLocked(request, id, sdkCommandOutcome{Kind: "error", Text: text})
	}
	state := &s.permissions
	current := state.effective(config.defaults(s.runtime.approval.policy))
	if name != config.current(state.preset, current) {
		if err := s.recordLocked("permission/preset", map[string]string{"preset": name}, true); err != nil {
			return err
		}
		state.preset = name
	}
	if current.sandbox != spec.sandbox {
		if s.bash.hasActivity() {
			text := fmt.Sprintf("cannot change sandbox mode from %q to %q while persistent terminal sessions are open or being created; wait for creation to settle and close them first", current.sandbox, spec.sandbox)
			if err := s.recordCommandDoneLocked(id, sdkCommandOutcome{Kind: "error", Text: text}); err != nil {
				return err
			}
			return harness.Code(text)
		}
		if err := s.recordLocked("sandbox/mode", map[string]string{"mode": spec.sandbox}, true); err != nil {
			return err
		}
		state.sandbox = spec.sandbox
	}
	if current.approval != spec.approval {
		text := fmt.Sprintf("The user changed the approval policy from %q to %q.", sdkApprovalNoticeName(current.approval), sdkApprovalNoticeName(spec.approval))
		notice, err := directoryMessage(sdkApprovalNotice, text)
		if err != nil {
			return err
		}
		policy, err := newSDKEvent(s.seq+1, "approval/policy", map[string]string{"policy": spec.approval})
		if err != nil {
			return err
		}
		queued, err := newSDKEvent(s.seq+2, "agent/inbox/spliced", nextStepSplice(len(s.directory.notices), 0, notice))
		if err != nil {
			return err
		}
		if err := s.appendLocked(sdkEventRow{Event: policy, AfterUser: []sdkEvent{queued}}, true); err != nil {
			return err
		}
		state.approval = spec.approval
		s.appendStepInputLocked(notice)
	}
	return s.finishCommandLocked(request, id, sdkCommandOutcome{Kind: "success", Text: "preset " + name})
}

func sdkSandboxMode(mode string) bool {
	return mode == sdkReadOnly || mode == sdkWorkspaceWrite || mode == sdkFullAccess
}

func sdkApprovalPolicy(policy string) bool {
	return policy == "ask" || policy == "never"
}

func (config *sdkPermissionConfig) patchSandbox(fields map[string]any) bool {
	mode := sdkReadOnly
	var roots []string
	for key, value := range fields {
		switch key {
		case "mode":
			mode, _ = value.(string)
			if !sdkSandboxMode(mode) {
				return false
			}
		case "workspaceRoot":
			path, _ := value.(string)
			if !sdkAbsoluteSandboxPath(path) {
				return false
			}
		case "additionalWritableRoots":
			items, ok := value.([]any)
			if !ok {
				return false
			}
			for _, item := range items {
				path, _ := item.(string)
				if !sdkAbsoluteSandboxPath(path) {
					return false
				}
				roots = append(roots, path)
			}
		default:
			return false
		}
	}
	config.mode, config.additionalRoots = mode, roots
	return true
}

func sdkAbsoluteSandboxPath(path string) bool {
	return filepath.IsAbs(path) && !strings.ContainsRune(path, 0)
}

func sdkYAMLField(node *yaml.Node, key string) *yaml.Node {
	if node != nil && node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	if node != nil && node.Kind == yaml.MappingNode {
		for index := 0; index < len(node.Content); index += 2 {
			if node.Content[index].Value == key {
				return node.Content[index+1]
			}
		}
	}
	return nil
}

func (config *sdkPermissionConfig) insertPresets(fields map[string]any, node *yaml.Node) bool {
	config.presets = map[string]sdkPermissionSpec{
		sdkWorkspaceWrite: {sdkWorkspaceWrite, "ask"},
		sdkFullAccess:     {sdkFullAccess, "never"},
	}
	config.names = []string{sdkWorkspaceWrite, sdkFullAccess}
	for key, value := range fields {
		switch key {
		case "defaultPreset":
			var ok bool
			config.defaultPreset, ok = value.(string)
			if !ok || config.defaultPreset == "" {
				return false
			}
		case "presets":
			specs, ok := value.(map[string]any)
			presetNode := sdkYAMLField(node, key)
			if presetNode != nil && presetNode.Kind == yaml.AliasNode {
				presetNode = presetNode.Alias
			}
			if !ok || presetNode == nil || presetNode.Kind != yaml.MappingNode || len(presetNode.Content) != 2*len(specs) {
				return false
			}
			config.presets = make(map[string]sdkPermissionSpec, len(specs))
			config.names = nil
			for i := 0; i < len(presetNode.Content); i += 2 {
				name := presetNode.Content[i].Value
				preset, ok := specs[name].(map[string]any)
				if !ok || name == "" || name == "custom" || name == "auto" {
					return false
				}
				sandbox, _ := preset["sandbox"].(string)
				approval, _ := preset["approval"].(string)
				if !sdkSandboxMode(sandbox) || !sdkApprovalPolicy(approval) {
					return false
				}
				for key, value := range preset {
					if key == "sandbox" || key == "approval" {
						continue
					}
					if _, ok := value.(string); !ok || key != "name" && key != "description" {
						return false
					}
				}
				config.presets[name] = sdkPermissionSpec{sandbox, approval}
				config.names = append(config.names, name)
			}
		default:
			return false
		}
	}
	return true
}

func (config sdkPermissionConfig) defaults(approval string) sdkPermissionSpec {
	mode := config.mode
	if mode == "" {
		mode = sdkFullAccess
	}
	return sdkPermissionSpec{mode, approval}
}

func (config sdkPermissionConfig) current(preferred string, effective sdkPermissionSpec) string {
	if preferred != "" && config.presets[preferred] == effective {
		return preferred
	}
	for _, name := range config.names {
		if config.presets[name] == effective {
			return name
		}
	}
	return ""
}

func (config sdkPermissionConfig) resolve(name string) error {
	if config.presets == nil {
		return harness.Code("session/resume permissionMode requires the permission-presets service")
	}
	if _, ok := config.presets[name]; !ok {
		return harness.Code(fmt.Sprintf("permission: unknown preset \"%s\" (known: %s)", name, strings.Join(config.names, ", ")))
	}
	return nil
}

type delegatedSetting struct {
	kind string
	data map[string]string
}

// The caller holds the parent's lock. Capture only explicit overrides,
// never a grant for a particular call or the parent's pending approvals.
func (s *sdkSession) delegationSettings() []delegatedSetting {
	var settings []delegatedSetting
	if mode := s.permissions.sandbox; mode != "" {
		settings = append(settings, delegatedSetting{"sandbox/mode", map[string]string{"mode": mode, "source": "delegation"}})
	}
	if s.runtime.approval.policy != "" {
		settings = append(settings, delegatedSetting{"approval/policy", map[string]string{"policy": "never", "source": "delegation"}})
	}
	config := s.runtime.permissions
	spec := s.permissions.effective(config.defaults(s.runtime.approval.policy))
	if preset := config.current(s.permissions.preset, spec); preset == sdkFullAccess {
		settings = append(settings, delegatedSetting{"permission/preset", map[string]string{"preset": preset}})
	}
	return settings
}

func (state *sdkPermissions) fold(event sdkEvent, child bool) error {
	field := "policy"
	switch event.Type {
	case "permission/preset":
		field = "preset"
	case "sandbox/mode":
		field = "mode"
	}
	data, ok := object(event.Data)
	value, present := nonemptyString(data[field])
	source, _ := nonemptyString(data["source"])
	delegated := child && source == "delegation" && len(data) == 2 && (field == "mode" || field == "policy" && value == "never")
	if !ok || !present || len(data) != 1 && !delegated {
		return harness.Code("session_corrupt")
	}
	switch field {
	case "preset":
		state.preset = value
	case "mode":
		if !sdkSandboxMode(value) {
			return harness.Code("session_corrupt")
		}
		state.sandbox = value
	case "policy":
		if !sdkApprovalPolicy(value) {
			return harness.Code("session_corrupt")
		}
		state.approval = value
	}
	return nil
}

func (state sdkPermissions) effective(defaults sdkPermissionSpec) sdkPermissionSpec {
	if state.sandbox != "" {
		defaults.sandbox = state.sandbox
	}
	if state.approval != "" && defaults.approval != "" {
		defaults.approval = state.approval
	}
	return defaults
}

// The preset identity and the effective knobs are separate durable facts.
// A partially written switch therefore replays only the knob events on disk.
func (s *sdkSession) initializePermissions(override string, materialized bool) error {
	config := s.runtime.permissions
	if config.presets == nil || s.child != nil {
		return nil
	}
	state := &s.permissions
	defaults := config.defaults(s.runtime.approval.policy)
	effective := state.effective(defaults)
	current := config.current(state.preset, effective)
	record := func(kind, field, value string) error {
		return s.recordLocked(kind, map[string]string{field: value}, s.runtime.application == "sdk")
	}
	if !materialized && override == "" {
		override = config.defaultPreset
	}
	if override != "" {
		spec := config.presets[override]
		if !materialized || override != current {
			if err := record("permission/preset", "preset", override); err != nil {
				return err
			}
			state.preset = override
		}
		if !materialized || spec.sandbox != effective.sandbox {
			if err := record("sandbox/mode", "mode", spec.sandbox); err != nil {
				return err
			}
			state.sandbox = spec.sandbox
		}
		if !materialized || spec.approval != effective.approval {
			if err := record("approval/policy", "policy", spec.approval); err != nil {
				return err
			}
			state.approval = spec.approval
		}
	}
	effective = state.effective(defaults)
	if current = config.current(state.preset, effective); state.preset == "" && current != "" {
		if err := record("permission/preset", "preset", current); err != nil {
			return err
		}
		state.preset = current
	}
	if state.sandbox == "" {
		if err := record("sandbox/mode", "mode", effective.sandbox); err != nil {
			return err
		}
		state.sandbox = effective.sandbox
	}
	if state.approval == "" {
		if err := record("approval/policy", "policy", effective.approval); err != nil {
			return err
		}
		state.approval = effective.approval
	}
	return nil
}

type sdkSandboxError struct{ code, name, message string }

func (e *sdkSandboxError) Error() string { return e.message }

func sdkSandboxUnavailable(mode string) *sdkSandboxError {
	return &sdkSandboxError{"SANDBOX_UNAVAILABLE", "SandboxUnavailableError", fmt.Sprintf(
		"sandbox mode %q is requested but no sandbox backend is usable on this host; refusing to run the command unconfined. "+
			"Install bubblewrap or run a Landlock-enforcing kernel (Linux), ensure sandbox-exec is usable (macOS), "+
			"or ensure the ACL restricted-token runner can start (Windows) — otherwise switch the consumer to danger-full-access.", mode)}
}

func sdkSandboxCommand(cwd, mode string, extra []string, shell string, args []string) (string, []string, error) {
	if mode == sdkFullAccess {
		return shell, args, nil
	}
	if runtime.GOOS != "darwin" {
		return "", nil, sdkSandboxUnavailable(mode)
	}
	profile := `(version 1) (allow default) (deny file-write*) (allow file-write* (literal "/dev/null"))`
	if mode == sdkWorkspaceWrite {
		roots := []string{cwd}
		for _, path := range extra {
			physical, err := canonicalDirectory(path, cwd)
			if err != nil || filepath.Clean(path) != physical {
				detail := "expected an existing physical directory"
				if err == nil {
					detail = "use the physical directory path " + sdkJSONString(physical) + "; symlinked grants are not supported"
				}
				return "", nil, &sdkSandboxError{"SANDBOX_INVALID_ROOT", "SandboxInvalidRootError",
					"Invalid additional writable directory " + sdkJSONString(path) + ": " + detail}
			}
			roots = append(roots, physical)
		}
		for _, path := range []string{"/tmp", os.TempDir()} {
			physical, err := canonicalDirectory(path, cwd)
			if err == nil && !slices.Contains(roots, physical) {
				roots = append(roots, physical)
			}
		}
		var grant strings.Builder
		grant.WriteString(" (allow file-write*")
		for _, root := range roots {
			escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(root)
			grant.WriteString(` (subpath "` + escaped + `")`)
		}
		grant.WriteByte(')')
		profile += grant.String()
	}
	return "/usr/bin/sandbox-exec", append([]string{"-p", profile, "--", shell}, args...), nil
}
