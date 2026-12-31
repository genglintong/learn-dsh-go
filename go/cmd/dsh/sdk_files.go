package main

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/appspec"
	"dsh-lesson/internal/project"
)

// disabled and config live on different fields of the same plugin row.
// Replacing one leaves the other unchanged until the final mount.
type fileToolSettings struct {
	config   map[string]any
	disabled bool
}

func (s *fileToolSettings) apply(row map[string]any) bool {
	var ok bool
	if len(row) < 2 {
		return false
	}
	for k, v := range row {
		switch k {
		case "id":
		case "disabled":
			if s.disabled, ok = v.(bool); !ok {
				return false
			}
		case "config":
			if s.config, ok = v.(map[string]any); !ok {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (s fileToolSettings) resolve() (*project.Config, error) {
	if s.disabled {
		// nil has a distinct meaning in sdk-minimal: offer read_image.
		return &project.Config{}, nil
	}
	if s.config == nil {
		return nil, nil
	}
	return parseProjectConfig(s.config)
}

// The profile has read_image only. An explicit tool-fs patch replaces the
// plugin config, so omitted switches take the plugin's own defaults.
func parseProjectConfig(fields map[string]any) (*project.Config, error) {
	c := project.Defaults()
	flags := map[string]*bool{"read": &c.Read, "readImage": &c.ReadImage, "write": &c.Write, "edit": &c.Edit, "applyPatch": &c.ApplyPatch}
	caps := map[string]*int{"readLimit": &c.ReadLimit, "readMaxLineLength": &c.MaxLineLength, "readMaxBytes": &c.MaxBytes, "readStreamMinSize": &c.StreamMinSize}
	for key, value := range fields {
		if flag, ok := flags[key]; ok {
			b, valid := value.(bool)
			if !valid {
				return nil, harness.Code("invalid_config")
			}
			*flag = b
			continue
		}
		n, valid := catalogInteger(value)
		dest, known := caps[key]
		if !known || !valid || n > 9007199254740991 || int64(int(n)) != n {
			return nil, harness.Code("invalid_config")
		}
		*dest = int(n)
	}
	if _, ok := fields["applyPatch"]; !ok {
		c.ApplyPatch = c.Edit
	}
	return &c, nil
}

func (s *sdkSession) projectFiles() project.Session {
	files := project.Session{ArchiveDir: s.archiveForRead, Store: &s.runtime.files, Config: *s.runtime.fileConfig, Current: func() project.Access {
		defaults := s.runtime.permissions.defaults(s.runtime.approval.policy)
		// A parent may tighten access after a delegation was admitted. Lock
		// from the root down, like message delivery, never from the leaf up.
		var parents []*sdkSession
		for node := s; node.child != nil; {
			node = node.child.parent
			parents = append(parents, node)
		}
		readOnly := false
		for i := len(parents) - 1; i >= 0; i-- {
			parent := parents[i]
			parent.mu.Lock()
			defer parent.mu.Unlock()
			readOnly = readOnly || parent.permissions.effective(defaults).sandbox == sdkReadOnly
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		return project.Access{CWD: s.directory.current, Additional: s.runtime.permissions.additionalRoots, ReadOnly: readOnly || s.permissions.effective(defaults).sandbox == sdkReadOnly}
	}}
	if s.runtime.skills != nil {
		files.DidWrite = s.runtime.skills.Observe
	}
	if s.runtime.observeFiles {
		files.Observed = &s.observations
	}
	if s.runtime.usesAppTools() {
		files.PermissionFields = appspec.FilePermissions()
		files.Permit = func(ctx context.Context, name, callID string, args map[string]any) (project.Access, *harness.ToolOutput) {
			return s.permitFile(ctx, name, callID, args, files.Current)
		}
	}
	return files
}

func (r *sdkRuntime) usesAppTools() bool {
	return r.application == "acp" || r.application == "sdk" || r.oneShot
}

func (s *sdkSession) permitFile(ctx context.Context, name, callID string, args map[string]any, current func() project.Access) (project.Access, *harness.ToolOutput) {
	access := current()
	mode, why := args["sandbox_permissions"], args["justification"]
	desired, hasMode := mode.(string)
	reason, hasWhy := why.(string)
	fail := func(code, text string) (project.Access, *harness.ToolOutput) {
		return access, sdkGateError("SandboxEscalationError", harness.Code("SANDBOX_ESCALATION_"+code), text)
	}
	if mode != nil && (!hasMode || desired != "workspace-write" && desired != sdkFullAccess) || why != nil && !hasWhy {
		return fail("INVALID_ARGUMENT", "invalid escalation: invalid permission or justification")
	}
	if !hasMode {
		if strings.TrimSpace(reason) != "" {
			return fail("INVALID_ARGUMENT", "invalid escalation: justification is only valid together with sandbox_permissions")
		}
		return access, nil
	}
	s.mu.Lock()
	active := s.permissions.effective(s.runtime.permissions.defaults(s.runtime.approval.policy)).sandbox
	s.mu.Unlock()
	if active == desired {
		return access, nil
	}
	if strings.TrimSpace(reason) == "" {
		return fail("INVALID_ARGUMENT", "invalid escalation: sandbox_permissions requires a justification")
	}
	if active == sdkFullAccess {
		return access, nil
	}
	var call harness.ToolCall
	call.ID, call.Function.Name, call.Function.Arguments = callID, name, sdkJSONString(args)
	result, e := s.requestToolApproval(ctx, call, reason)
	if e != nil || result != nil {
		if result != nil {
			switch result.Code {
			case "APPROVAL_REJECTED":
				return fail("REJECTED", fmt.Sprintf("the user rejected escalating this operation to %q; it stays denied, so stop and explain instead of working around it", desired))
			case "APPROVAL_CANCELLED":
				return fail("CANCELLED", fmt.Sprintf("approval for escalating to %q was cancelled", desired))
			}
		}
		return fail("UNAVAILABLE", fmt.Sprintf("sandbox escalation to %q requires approval, but no approval channel is available", desired))
	}
	// Recheck the active workspace and parent after asynchronous approval.
	next := current()
	if next.CWD != access.CWD || ctx.Err() != nil {
		return fail("CANCELLED", "the workspace or turn changed while waiting for permission")
	}
	if s.child != nil && s.child.parent.projectFiles().Current().ReadOnly {
		return next, nil
	}
	next.ReadOnly = false
	if desired == sdkFullAccess {
		next.Additional = append(slices.Clone(next.Additional), filepath.VolumeName(next.CWD)+string(filepath.Separator))
	}
	return next, nil
}
