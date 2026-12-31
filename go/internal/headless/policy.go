package headless

import "dsh-lesson/internal/wiretext"

// Policy is a rendered reminder. It never grants access or changes a permission.
type Policy struct{ Sandbox, Approval string }

// RenderPolicy follows sandbox-policy and user-approval in the pinned DSH.
// Preserve execution-world path spellings, order and the first grant per path.
func RenderPolicy(cwd, mode, approval string, additional []string) Policy {
	p := Policy{Approval: "Approval prompts are enabled in this session: operations that require approval may ask through the configured answerers; without an available answerer, the request fails closed."}
	if approval == "never" {
		p.Approval = "Approval prompts are disabled in this session: actions that require approval are rejected automatically — do not request sandbox escalation (do not set `sandbox_permissions`)."
	}
	switch mode {
	case "read-only":
		p.Sandbox = "Current DSH file policy: read-only. Any available operation enforced by the DSH file sandbox cannot modify files in the standing mode. Do not refuse a required modification from this policy alone: try an available tool normally and follow any denial and escalation guidance it returns."
	case "danger-full-access":
		p.Sandbox = "Current DSH file policy: danger-full-access. The DSH file sandbox does not restrict file modifications by available operations."
	case "workspace-write":
		extra := ""
		if len(additional) > 0 {
			seen := make(map[string]bool, len(additional))
			roots := make([]string, 0, len(additional))
			for _, root := range additional {
				if !seen[root] {
					roots = append(roots, root)
					seen[root] = true
				}
			}
			extra = " Additional writable directories: " + wiretext.JSON(roots) + ". On Windows, these additional grants apply to file tools only, not sandboxed processes."
		}
		p.Sandbox = "Current DSH file policy: workspace-write. Any available operation enforced by the DSH file sandbox may modify files under the session workspace: " + wiretext.JSON(cwd) + "." + extra + " Some platform temporary areas may also be writable."
	}
	return p
}
