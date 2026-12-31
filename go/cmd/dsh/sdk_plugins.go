package main

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"sync"

	"dsh-lesson/harness"
	"dsh-lesson/internal/plugin"
)

type sdkPlugins struct {
	manager    *plugin.Manager
	archiveDir string
	progress   []plugin.PackageProgress
	mu         sync.Mutex
	events     []plugin.Operation
}

func (p *sdkPlugins) record(event plugin.Operation) {
	if event.Target != nil && event.Reason == "plugin" && !plugin.SafeEntryID(*event.Target) {
		event.Target = nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.events) >= 128 {
		p.events = slices.Delete(p.events, 0, 1)
	}
	p.events = append(p.events, event)
}
func (r *sdkRuntime) setupPlugins() error {
	if r.plugins != nil || (r.application != "sdk" && (!r.controller || os.Getenv("DSH_LESSON_PLUGINS") != "1")) {
		return nil
	}
	dir := os.Getenv("DSH_LESSON_PROFILE_DIR")
	if r.application == "sdk" {
		dir = r.profileDir
	}
	if dir == "" {
		return harness.Code("invalid_config")
	}
	host := &sdkPlugins{events: []plugin.Operation{}}
	packages, e := host.offlineOptions(dir)
	if e != nil {
		return e
	}
	m, e := plugin.OpenManager(plugin.ProfileOptions{Dir: dir, Packages: packages, OwnerEntryID: "include:manager", Report: host.record})
	if e != nil {
		return harness.Code("invalid_config")
	}
	if os.Getenv("DSH_LESSON_HMR") == "1" {
		if e = m.EnableHotReload(r.ctx, plugin.HotOptions{Watch: true}); e != nil {
			m.Close()
			return harness.Code("invalid_config")
		}
	}
	host.manager = m
	r.plugins = host
	return nil
}
func (r *sdkRuntime) pluginAction(method string, raw json.RawMessage) (any, error) {
	if r.provider == "" {
		return nil, harness.Code(sdkNotInitialized)
	}
	absent := harness.Code("unknown DeepSeek Harness SDK runtime method: " + method)
	if !r.controller || r.plugins == nil {
		return nil, absent
	}
	var args struct {
		EntryID        string `json:"entryId"`
		Name           string `json:"name"`
		PackageVersion string `json:"packageVersion"`
		RuntimeVersion string `json:"runtimeVersion"`
		Enabled        *bool  `json:"enabled"`
		AcceptRisk     bool   `json:"acceptRisk"`
	}
	bad := harness.Code("gateway/bad-request")
	if len(raw) > 0 && json.Unmarshal(raw, &args) != nil {
		return nil, bad
	}
	p := r.plugins
	m := p.manager
	var value any
	var e error
	var change plugin.Change
	switch method {
	case "pluginManager/listPlugins":
		value, e = m.ListPublicPlugins()
	case "pluginManager/listBundles":
		value, e = m.ListPublicBundles()
	case "pluginManager/listVersionExemptions":
		s := m.ListVersionExemptions()
		value = plugin.Fields{"exemptions": s.Exemptions, "warnings": s.Warnings}
	case "pluginManager/operations":
		p.mu.Lock()
		defer p.mu.Unlock()
		value = append([]plugin.Operation{}, p.events...)
	case "pluginManager/removeBundle":
		if args.Name == "" {
			return nil, bad
		}
		change, e = m.RemoveBundle(r.ctx, args.Name)
	case "pluginManager/setPluginEnabled":
		if args.Enabled == nil || args.EntryID == "" {
			return nil, bad
		}
		change, e = m.SetPluginEnabled(r.ctx, args.EntryID, *args.Enabled)
	case "pluginManager/setBundleEnabled":
		if args.Enabled == nil || args.Name == "" {
			return nil, bad
		}
		change, e = m.SetBundleEnabled(r.ctx, args.Name, *args.Enabled)
	case "pluginManager/setVersionExemption":
		if args.Enabled == nil || args.PackageVersion == "" || args.RuntimeVersion == "" {
			return nil, bad
		}
		change, e = m.SetVersionExemption(r.ctx, args.PackageVersion, args.RuntimeVersion, *args.Enabled, args.AcceptRisk)
	default:
		return nil, absent
	}
	if e != nil {
		return nil, harness.Code("plugin-manager/unavailable")
	}
	if change.Stage != "" {
		return publicPluginChange(change), nil
	}
	return value, nil
}
func publicPluginChange(change plugin.Change) plugin.Change {
	if change.Error != nil && change.Error.Code == "unknown-plugin" || (!plugin.SafeEntryID(change.Target) && !plugin.ValidExemption(change.Target, plugin.RuntimeVersion) && !publicPackage(change.Target)) {
		change.Target = ""
	}
	return change
}
func publicPackage(name string) bool {
	if strings.ContainsAny(name, "\\\n\r") || strings.TrimSpace(name) != name {
		return false
	}
	s, e := plugin.ParseInstallSpec(name)
	return e == nil && s.Kind == "registry" && s.Name == name
}

// Consult only this step's inputs. Saved recalls are ordinary context on
// replay and can never recursively request a fresh package lookup.
func (p *sdkPlugins) recall(ctx context.Context, cwd string, inputs []sdkUserMessage) (sdkUserMessage, error) {
	var messages []plugin.Fields
	for _, v := range inputs {
		if v.Source["kind"] != "user" {
			continue
		}
		var blocks []any
		for _, b := range v.Content {
			if b.Type == "text" && b.Text != nil && strings.Contains(*b.Text, "dsh-plugin:") {
				blocks = append(blocks, plugin.Fields{"type": "text", "text": *b.Text})
			}
		}
		if len(blocks) > 0 {
			messages = append(messages, plugin.Fields{"source": v.Source, "content": blocks})
		}
	}
	if len(messages) == 0 {
		return sdkUserMessage{}, nil
	}
	out, e := plugin.ExpandPluginReferences(ctx, cwd, messages, p.manager.ReferenceReader())
	if e != nil || len(out) == len(messages) {
		return sdkUserMessage{}, e
	}
	last := out[len(out)-1]
	content := last["content"].([]any)[0].(plugin.Fields)["text"].(string)
	msg, e := directoryMessage("plugin-reference", content)
	if e != nil {
		return sdkUserMessage{}, e
	}
	msg.Source = last["source"].(plugin.Fields)
	return msg, nil
}
