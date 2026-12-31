package main

import (
	"context"
	"dsh-lesson/harness"
	"dsh-lesson/internal/plugin"
	"dsh-lesson/internal/toolinput"
	"os"
)

func (s *sdkSession) canManagePlugins() bool {
	if s.child != nil || s.runtime.plugins == nil || s.runtime.desktop.disabled["tool-plugin-manager"] || (s.runtime.application != "sdk" && os.Getenv("DSH_LESSON_PLUGIN_TOOL") != "1") || os.Getenv("DSH_PROFILE") == "status-only" {
		return false
	}
	return os.Getenv("DSH_LESSON_HMR") != "1" || s.runtime.plugins.manager.ModuleActive("@deepseek-ai/dsh-plugin-manager/tools")
}

// Approval events are durable. Only retain the action and a validated target,
// never an arbitrary URL, a local path, unknown model fields or installer data.
func pluginReason(args map[string]any) string {
	detail := plugin.Fields{"action": args["action"]}
	target, _ := args["target"].(string)
	if plugin.SafeEntryID(target) || publicPackage(target) || plugin.ValidExemption(target, plugin.RuntimeVersion) {
		detail["target"] = target
	}
	for _, k := range []string{"limit", "offset", "enabled", "acceptRisk"} {
		if v, ok := args[k]; ok {
			detail[k] = v
		}
	}
	if args["runtimeVersion"] == plugin.RuntimeVersion {
		detail["runtimeVersion"] = plugin.RuntimeVersion
	}
	return "escalate sandbox to danger-full-access: plugin_manager " + sdkJSONString(detail) + ". Profile changes persist across sessions; installed Host code runs outside the workspace sandbox."
}

func pluginDenial(code harness.Code) harness.ToolOutput {
	const issue = "SandboxEscalationError"
	switch code {
	case "APPROVAL_REJECTED":
		return *sdkGateError(issue, "SANDBOX_ESCALATION_REJECTED", `the user rejected escalating this plugin management operation to "danger-full-access"; it stays denied, so stop and explain instead of working around it`)
	case "APPROVAL_CANCELLED":
		return *sdkGateError(issue, "SANDBOX_ESCALATION_CANCELLED", `approval for escalating to "danger-full-access" was cancelled`)
	default:
		return *sdkGateError(issue, "SANDBOX_ESCALATION_UNAVAILABLE", `sandbox escalation to "danger-full-access" requires approval, but no approval channel is available`)
	}
}

func (s *sdkSession) pluginTool() harness.Tool {
	spec := plugin.Specs[0]
	tool := harness.Tool{Definition: spec.Definition()}
	tool.RunCallContent = func(ctx context.Context, args map[string]any, callID string) harness.ToolOutput {
		if msg := spec.Issues(args); msg != "" {
			return toolinput.Invalid(msg)
		}
		s.mu.Lock()
		mode := s.permissions.effective(s.runtime.permissions.defaults(s.runtime.approval.policy)).sandbox
		s.mu.Unlock()
		if mode != sdkFullAccess {
			var call harness.ToolCall
			call.ID, call.Function.Name = callID, spec.Name
			result, err := s.requestToolApproval(ctx, call, pluginReason(args))
			if err != nil {
				return pluginDenial("APPROVAL_UNAVAILABLE")
			}
			if result != nil {
				return pluginDenial(result.Code)
			}
		}
		if ctx.Err() != nil {
			return *sdkGateError("AbortError", "ABORTED", "tool call aborted")
		}
		return s.runtime.plugins.runTool(ctx, args)
	}
	return tool
}

func pluginResult(value any, err error) harness.ToolOutput {
	if err != nil {
		return *sdkGateError("Error", "TOOL_ERROR", "plugin management operation unavailable")
	}
	return harness.ToolOutput{Text: sdkJSONString(value)}
}

func (p *sdkPlugins) runTool(ctx context.Context, args map[string]any) harness.ToolOutput {
	m := p.manager
	action, _ := args["action"].(string)
	target, present := args["target"].(string)
	on, hasFlag := args["enabled"].(bool)
	var result plugin.Change
	var err error
	switch action {
	case "list_plugins", "list_bundles":
		w, ok := plugin.ParseWindow(args)
		if !ok {
			return toolinput.Invalid(plugin.InvalidWindow)
		}
		return pluginResult(m.ToolList(action == "list_bundles", w))
	case "list_version_exemptions":
		state := m.ListVersionExemptions()
		return pluginResult(plugin.Fields{"runtimeVersion": plugin.RuntimeVersion, "exemptions": state.Exemptions, "warnings": state.Warnings}, nil)
	case "set_plugin", "set_bundle":
		if !present || !hasFlag {
			return toolinput.Invalid("target and enabled are required")
		}
		if action == "set_plugin" {
			result, err = m.SetPluginEnabled(ctx, target, on)
		} else {
			result, err = m.SetBundleEnabled(ctx, target, on)
		}
	case "set_version_exemption":
		version, hasVersion := args["runtimeVersion"].(string)
		if !present || !hasFlag || !hasVersion {
			return toolinput.Invalid("target package-name@version, runtimeVersion, and enabled are required")
		}
		risk, _ := args["acceptRisk"].(bool)
		result, err = m.SetVersionExemption(ctx, target, version, on, risk)
	case "remove_bundle":
		if !present {
			return toolinput.Invalid("target bundle name is required")
		}
		result, err = m.RemoveBundle(ctx, target)
	case "install_bundle":
		if !present {
			return toolinput.Invalid("target package spec is required")
		}
		spec, e := p.archivePath(target)
		if e != nil || args["approvedBuilds"] != nil || args["registry"] != nil {
			return toolinput.Invalid("only a configured local archive without registry or build overrides is supported")
		}
		var opts plugin.InstallOptions
		if hasFlag {
			opts.Enabled = &on
		}
		result, err = m.InstallBundle(ctx, spec, opts)
		result = publicInstall(result)
	default:
		return toolinput.Invalid("unknown plugin management action")
	}
	return pluginResult(plugin.WithNextStep(publicPluginChange(result)), err)
}
