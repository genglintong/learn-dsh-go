package preset

import (
	"bytes"
	"encoding/json"
	"strings"
)

const RegistryID = "agent-preset-registry"
const RegistryName = "@deepseek-ai/dsh-agent-preset-registry"
const Declaration = "@deepseek-ai/dsh-agent-preset"

type Plan struct {
	Enabled     bool
	Defaults    Defaults
	Definitions []Definition
}

func decode(v Fields, out any) bool {
	raw, e := json.Marshal(v)
	if e != nil {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(out) == nil
}
func (p *Plan) Insert(name, id string, config Fields) bool {
	if name == RegistryName {
		if p.Enabled || id != RegistryID || !decode(config, &p.Defaults) {
			return false
		}
		p.Enabled = true
		return true
	}
	var d Definition
	if name != Declaration || id == "" || !decode(config, &d) || strings.TrimSpace(d.ID) == "" || d.Plugins == nil {
		return false
	}
	for _, prev := range p.Definitions {
		if prev.ID == d.ID {
			return false
		}
	}
	p.Definitions = append(p.Definitions, d)
	return true
}
func (p Plan) Build() (*Registry, error) {
	if !p.Enabled {
		if len(p.Definitions) > 0 {
			return nil, ErrInvalid
		}
		return nil, nil
	}
	r := New(p.Defaults, hostModules())
	for _, d := range p.Definitions {
		if _, err := r.Register(d); err != nil {
			r.Close()
			return nil, err
		}
	}
	return r, nil
}

// A declaration can narrow capabilities already mounted on the host.
// It never installs tools, starts a shell or imports a package by name.
func hostModules() map[string]Module {
	const prefix = "@deepseek-ai/dsh-"
	modules := map[string]Module{}
	tools := map[string][]string{
		"tool-todo":             {"todo_write"},
		"tool-fs-search":        {"glob", "grep"},
		"tool-web":              {"web_fetch", "web_search"},
		"tool-skill":            {"skill"},
		"tool-ask-user":         {"ask_user_question"},
		"tool-subagent-control": {"list_agents", "send_message", "wait_agent", "interrupt_agent"},
		"tool-agent-team":       {"team_task_create", "team_task_get", "team_task_list", "team_task_update"},
		"tool-goal":             {"get_goal", "create_goal", "update_goal"},
		"tool-jobs":             {"job_list", "job_output", "job_kill"},
		"tool-bash":             {"bash"}, "tool-pwsh": {"pwsh"},
		"tool-bash-persistent": {"bash"},
		"tool-pwsh-persistent": {"pwsh"},
		"tool-workflow":        {"workflow", "structured_output"},
		"tool-registry-ptc":    {"run_code"},
	}
	for name, items := range tools {
		modules[prefix+name] = Module{Start: func(_, _ Fields) (Contribution, error) { return Contribution{Tools: items}, nil }}
	}
	modules[prefix+"tool-subagent"] = Module{Start: func(cfg, _ Fields) (Contribution, error) {
		// Only the two configured in-process providers exist in this host.
		// Never accept an arbitrary toolName as an additional permission.
		if cfg["provider"] == "spawn" && (cfg["toolName"] == nil || cfg["toolName"] == "subagent") {
			return Contribution{Tools: []string{"subagent"}}, nil
		}
		if cfg["provider"] == "fork" && cfg["toolName"] == "subagent_fork" {
			return Contribution{Tools: []string{"subagent_fork"}}, nil
		}
		return Contribution{}, ErrInvalid
	}}
	modules[prefix+"persona"] = Module{Start: func(cfg, _ Fields) (Contribution, error) {
		s := text(cfg["prefix"])
		if strings.TrimSpace(s) == "" {
			return Contribution{}, ErrInvalid
		}
		return Contribution{Sections: []string{s}}, nil
	}}
	modules[prefix+"tool-fs"] = Module{Start: func(cfg, _ Fields) (Contribution, error) {
		var items []string
		for _, f := range []struct{ key, tool string }{{"read", "read"}, {"readImage", "read_image"}, {"write", "write"}, {"edit", "edit"}, {"applyPatch", "apply_patch"}} {
			if on, ok := cfg[f.key]; !ok || on == true {
				items = append(items, f.tool)
			} else if on != false {
				return Contribution{}, ErrInvalid
			}
		}
		return Contribution{Tools: items}, nil
	}}
	return modules
}
