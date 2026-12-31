package main

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/mcp"
	"dsh-lesson/internal/preset"
	"dsh-lesson/internal/profile"
	"dsh-lesson/internal/settings"
)

func (r *sdkRuntime) syncPresetDefault() {
	if r.presets == nil || r.host == nil {
		return
	}
	entry, ok := r.host.editor.Lookup(preset.RegistryID)
	if !ok {
		return
	}
	cfg, _ := entry["config"].(profile.Row)
	id, _ := cfg["selectedDefault"].(string)
	r.presets.SetDefault(id)
}
func presetEntry(opts *preset.Plan) profile.Row {
	fields := profile.Row{}
	if name := opts.Defaults.Default; name != "" {
		fields["default"] = name
	}
	if name := opts.Defaults.SelectedDefault; name != "" {
		fields["selectedDefault"] = name
	}
	return profile.Row{"id": preset.RegistryID, "name": preset.RegistryName, "config": fields}
}
func configurePresets(forms *settings.Forms) {
	_, _ = forms.Register(preset.RegistryID, &settings.Schema{Type: "object", Dict: map[string]*settings.Schema{
		"default": {Type: "string"}, "selectedDefault": {Type: "string", Meta: settings.Fields{"volatile": true}},
	}})
	_, _ = forms.Configure(preset.RegistryID, false)
}
func (r *sdkRuntime) presetAction(method string, raw json.RawMessage) (any, error) {
	if r.provider == "" {
		return nil, harness.Code(sdkNotInitialized)
	}
	if !r.controller || r.presets == nil {
		return nil, harness.Code("unknown DeepSeek Harness SDK runtime method: " + method)
	}
	var req struct {
		ID     string `json:"sessionId"`
		Preset string `json:"agentPreset"`
	}
	if json.Unmarshal(raw, &req) != nil {
		return nil, harness.Code("gateway/bad-request")
	}
	r.syncPresetDefault()
	switch method {
	case "agentPresets/list":
		return map[string]any{"presets": r.presets.List()}, nil
	case "agentPresets/read":
		return r.presets.PublicDocument(req.Preset)
	case "agentPresets/inventory":
		return r.presets.PublicInventory(), nil
	case "session/create":
		if req.ID == "" || !r.sessionStorage.validID(req.ID) {
			return nil, harness.Code("invalid_session")
		}
		if r.sessions[req.ID] != nil {
			return nil, harness.Code("session_already_exists")
		}
		s, err := r.openWithPreset(req.ID, false, "", req.Preset)
		if err != nil {
			return nil, err
		}
		if err = s.timeline.flushBlank(); err != nil {
			delete(r.sessions, req.ID)
			_ = s.timeline.close()
			return nil, err
		}
		return map[string]any{"sessionId": s.id}, nil
	case "agentPresets/select":
		s := r.sessions[req.ID]
		if s == nil || s.timeline.binding == nil {
			return nil, harness.Code("session/not-found")
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if e := s.timeline.binding.Select(req.Preset, func() bool { return s.turn > 0 || s.idle != nil || s.maintenance != nil }, func(id string) error {
			return s.recordLocked(preset.Selected, map[string]any{"agentPreset": id}, true)
		}); e != nil {
			return nil, e
		}
		return req.Preset, nil
	}
	return nil, harness.Code("gateway/bad-request")
}
func (t *sdkTimeline) flushBlank() error {
	if t.log != nil {
		return nil
	}
	if !t.native {
		return harness.Code("invalid_config")
	}
	data := t.nativePending.Bytes()
	t.nativePending.Reset()
	return t.materializeNative(data)
}
func (t *sdkTimeline) inheritPreset(raw []byte) {
	line, _, _ := bytes.Cut(raw, []byte("\n"))
	var header struct {
		Preset string `json:"agentPreset"`
	}
	if json.Unmarshal(line, &header) == nil {
		t.initialPreset = header.Preset
	}
}
func (s *sdkSession) restorePreset(rows []sdkEventRow, resume bool) error {
	r, t := s.runtime, s.timeline
	if r.presets == nil || t.binding != nil {
		return nil
	}
	initial, _ := t.deliveryHeader["agentPreset"].(string)
	if initial == "" {
		initial = t.initialPreset
	}
	chosen := initial
	for _, row := range rows {
		if row.Event.Type != preset.Selected {
			continue
		}
		var data preset.Fields
		if json.Unmarshal(row.Event.Data, &data) != nil {
			return harness.Code("session_corrupt")
		}
		value, _ := data["agentPreset"].(string)
		if value == "" {
			return harness.Code("session_corrupt")
		}
		chosen = preset.Project(chosen, preset.Event{Type: row.Event.Type, Data: data})
	}
	if !resume && s.child != nil && s.child.parent != nil && s.child.parent.timeline.binding != nil {
		return s.inheritPreset(s.child.parent)
	}
	r.syncPresetDefault()
	if chosen == "" {
		chosen = r.presets.DefaultID()
	}
	binding, e := r.presets.Mount(chosen, chosen)
	if e != nil {
		return e
	}
	t.binding = binding
	if initial == "" {
		initial = chosen
	}
	t.initialPreset = initial
	return nil
}
func (s *sdkSession) inheritPreset(parent *sdkSession) error {
	if parent.timeline.binding == nil {
		return nil
	}
	b, e := parent.timeline.binding.ComposeFrom()
	if e != nil {
		return e
	}
	s.timeline.binding = b
	s.timeline.initialPreset = b.ID()
	return nil
}
func (s *sdkSession) hasPresetTool(name string) bool {
	return s.timeline == nil || s.timeline.binding == nil || slices.Contains(s.timeline.binding.Tools(), name)
}
func (s *sdkSession) limitTools(registry harness.Registry) harness.Registry {
	if s.timeline == nil || s.timeline.binding == nil {
		return registry
	}
	return registry.Restrict(s.timeline.binding.Tools())
}
func (s *sdkSession) applyPreset(active map[string]string) {
	if s.timeline == nil || s.timeline.binding == nil {
		return
	}
	for name := range active {
		switch name {
		case sdkChildSection:
			children := s.runtime.childOptions
			children.spawn = children.spawn && s.hasPresetTool("subagent")
			children.fork = children.fork && s.hasPresetTool("subagent_fork")
			if children.spawn || children.fork {
				active[name] = children.guidance()
				continue
			}
		case "tool:jobs":
			if s.hasPresetTool("job_list") {
				continue
			}
		case sdkGoalSection:
			if s.hasPresetTool("get_goal") {
				continue
			}
		case "team:policy":
			if s.hasPresetTool("team_task_list") {
				continue
			}
		default:
			tool, isTool := strings.CutPrefix(name, "tool:")
			if !mcp.Section(name) && (!isTool || s.hasPresetTool(tool)) {
				continue
			}
		}
		delete(active, name)
	}
	if sections := s.timeline.binding.Sections(); len(sections) > 0 {
		active[sdkPersonaSection] = strings.Join(sections, "\n\n")
	}
}
