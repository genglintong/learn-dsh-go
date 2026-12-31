package main

import (
	"encoding/json"
	"errors"
	"strings"

	"dsh-lesson/internal/profile"
	"dsh-lesson/internal/settings"
)

func modelSettings(editor *profile.Editor) settings.Controller {
	forms := settings.New(editor)
	field := func(required bool) *settings.Schema {
		meta := settings.Fields{"volatile": true}
		if required {
			meta["required"] = true
		}
		return &settings.Schema{Type: "string", Meta: meta}
	}
	// The profile has one registered plugin. Its custom picker owns the UI
	// even though the settings service still exposes its live fields.
	_, _ = forms.Register(profile.DefaultID, &settings.Schema{Type: "object", Dict: map[string]*settings.Schema{
		"provider": field(true), "model": field(true), "reasoningEffort": field(false),
	}})
	_, _ = forms.Configure(profile.DefaultID, false)
	return settings.Controller{Forms: forms}
}

func (r *sdkRuntime) settingsAction(id json.RawMessage, method string, params json.RawMessage) {
	if r.provider == "" {
		r.conn.failure(id, sdkNotInitialized)
		return
	}
	if !r.controller || r.host == nil {
		r.conn.failure(id, "unknown DeepSeek Harness SDK runtime method: "+method)
		return
	}
	ctrl := r.host.settings
	if method == "settings/describe" {
		r.conn.result(id, ctrl.Describe())
		return
	}
	var request settings.Request
	if json.Unmarshal(params, &request) != nil || request.ExpectedRevision != nil && (*request.ExpectedRevision < 0 || int64(*request.ExpectedRevision) > 1<<53-1) {
		r.conn.failure(id, "gateway/bad-request")
		return
	}
	data, e := ctrl.Write(r.ctx, strings.TrimPrefix(method, "settings/"), request)
	if e != nil {
		var cause *settings.RemoteError
		if errors.As(e, &cause) && cause.Code == "settings/conflict" {
			r.conn.frame(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": -32603, "message": cause.Code, "data": cause.Details}}, false)
		} else {
			r.conn.failure(id, e.Error())
		}
		return
	}
	r.conn.result(id, data)
}
