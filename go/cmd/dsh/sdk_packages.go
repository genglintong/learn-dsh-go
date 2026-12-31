package main

import (
	"context"
	"dsh-lesson/harness"
	"dsh-lesson/internal/plugin"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

var localArchive = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,159}\.(tgz|tar\.gz)$`)

func (p *sdkPlugins) offlineOptions(dir string) (*plugin.PackageOptions, error) {
	node, script := os.Getenv("DSH_LESSON_PNPM_NODE"), os.Getenv("DSH_LESSON_PNPM_SCRIPT")
	if node == "" && script == "" {
		return nil, nil
	}
	for _, path := range []string{node, script} {
		info, e := os.Stat(path)
		if !filepath.IsAbs(path) || e != nil || !info.Mode().IsRegular() {
			return nil, harness.Code("invalid_config")
		}
	}
	home, e := filepath.EvalSymlinks(dir)
	if e != nil {
		return nil, harness.Code("invalid_config")
	}
	p.archiveDir = home
	return &plugin.PackageOptions{Command: node, Args: []string{script, "--config.offline=true", "--config.ignore-scripts=true", "--config.ignore-pnpmfile=true"}, Fallbacks: []string{}, Progress: p.reportInstall}, nil
}
func (p *sdkPlugins) reportInstall(event plugin.PackageProgress) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.progress) >= 128 {
		p.progress = slices.Delete(p.progress, 0, 1)
	}
	p.progress = append(p.progress, event)
}
func (p *sdkPlugins) archivePath(name string) (string, error) {
	bad := harness.Code("gateway/bad-request")
	if p.archiveDir == "" || !localArchive.MatchString(name) {
		return "", bad
	}
	path := filepath.Join(p.archiveDir, name)
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() {
		return "", bad
	}
	return path, nil
}
func publicInstall(change plugin.Change) plugin.Change {
	if change.Bundle == "" || !publicPackage(change.Bundle) {
		change.Target = ""
		change.Bundle = ""
	} else {
		change.Target = change.Bundle
	}
	if !plugin.ValidExemption("pkg@"+change.Version, plugin.RuntimeVersion) {
		change.Version = ""
	}
	return change
}
func (p *sdkPlugins) packageAction(ctx context.Context, method string, raw json.RawMessage) (any, error) {
	bad := harness.Code("gateway/bad-request")
	unavailable := harness.Code("plugin-manager/unavailable")
	var v struct {
		Spec      string `json:"spec"`
		RequestID string `json:"requestId"`
		Enabled   *bool  `json:"enabled"`
	}
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	fields, ok := object(raw)
	if !ok || json.Unmarshal(raw, &v) != nil {
		return nil, bad
	}
	for key, value := range fields {
		if value == nil || key != "spec" && key != "requestId" && key != "enabled" {
			return nil, bad
		}
	}
	if v.RequestID != "" && !plugin.SafeEntryID(v.RequestID) {
		return nil, bad
	}
	switch method {
	case "pluginManager/progress":
		p.mu.Lock()
		defer p.mu.Unlock()
		return append([]plugin.PackageProgress{}, p.progress...), nil
	case "pluginManager/waitForInstall", "pluginManager/cancelInstall":
		if v.RequestID == "" {
			return nil, bad
		}
		if method == "pluginManager/cancelInstall" {
			return plugin.Fields{"status": p.manager.CancelInstall(ctx, v.RequestID)}, nil
		}
		r, e := p.manager.WaitForInstall(ctx, v.RequestID)
		if e != nil {
			return nil, unavailable
		}
		if r == nil {
			return nil, nil
		}
		return publicInstall(*r), nil
	case "pluginManager/installBundle", "pluginManager/inspect":
		spec, e := p.archivePath(v.Spec)
		if e != nil {
			return nil, bad
		}
		if method == "pluginManager/inspect" {
			r, e := p.manager.Inspect(ctx, spec)
			if e != nil {
				return nil, unavailable
			}
			return r, nil
		}
		r, e := p.manager.InstallBundle(ctx, spec, plugin.InstallOptions{RequestID: v.RequestID, Enabled: v.Enabled})
		if e != nil {
			return nil, unavailable
		}
		return publicInstall(r), nil
	}
	return nil, bad
}

// Keep the line reader available for cancellation and shutdown while a
// package process owns the profile write lock.
func (r *sdkRuntime) dispatchPackage(id json.RawMessage, method string, params json.RawMessage) {
	p := r.plugins
	if r.provider == "" {
		r.conn.failure(id, sdkNotInitialized)
		return
	}
	if !r.controller || p == nil || p.archiveDir == "" {
		r.conn.failure(id, "unknown DeepSeek Harness SDK runtime method: "+method)
		return
	}
	r.work.Go(func() {
		data, e := p.packageAction(r.ctx, method, params)
		if e != nil {
			r.conn.failure(id, e.Error())
			return
		}
		r.conn.result(id, data)
	})
}
