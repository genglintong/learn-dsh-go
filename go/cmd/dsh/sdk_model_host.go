package main

import (
	"context"
	"dsh-lesson/internal/preset"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"dsh-lesson/harness"
	"dsh-lesson/internal/account"
	"dsh-lesson/internal/credentials"
	"dsh-lesson/internal/discovery"
	"dsh-lesson/internal/profile"
	"dsh-lesson/internal/settings"
)

const modelUnavailable = harness.Code("session/model-unavailable")

type sdkModelHost struct {
	editor         *profile.Editor
	settings       settings.Controller
	defaults       *profile.AgentDefaultModel
	implicit       bool
	effortOverride string
	mu             sync.Mutex
	others         map[string]*sdkRuntime
	writes         sync.WaitGroup
}
type sdkChoice struct {
	owner  *sdkRuntime
	route  sdkRequestContext
	model  harness.Model
	effort string
}

func openModelHost(ctx context.Context, dir string, plans ...*preset.Plan) (*sdkModelHost, error) {
	if !filepath.IsAbs(dir) {
		return nil, harness.Code("invalid_config")
	}
	initial := profile.Selection{Provider: discovery.OfficialProvider, Model: "deepseek-flash"}
	bundle := []profile.Row{
		{"id": profile.DefaultID, "name": "@deepseek-ai/dsh-agent-default-model", "config": initial.Fields()},
	}
	enabled := len(plans) > 0 && plans[0].Enabled
	if enabled {
		bundle = append(bundle, presetEntry(plans[0]))
	}
	e, err := profile.Open(ctx, profile.Options{Dir: dir, Bundle: bundle, Validate: func(row profile.Row) error {
		if row["id"] == profile.DefaultID {
			cfg, _ := row["config"].(map[string]any)
			_, err := profile.SelectionFrom(cfg)
			return err
		}
		return nil
	}})
	if err != nil {
		return nil, harness.Code("invalid_config")
	}
	ctrl := modelSettings(e)
	if enabled {
		configurePresets(ctrl.Forms)
	}
	return &sdkModelHost{editor: e, settings: ctrl, defaults: profile.NewDefault(e, profile.DefaultID, initial), others: map[string]*sdkRuntime{}}, nil
}
func (h *sdkModelHost) close() {
	h.writes.Wait()
	for _, r := range h.others {
		if r.account != nil {
			r.account.Close()
		}
		if r.official != nil {
			r.official.Close()
		}
	}
	h.settings.Forms.Close()
	h.editor.Close()
}
func (r *sdkRuntime) setupHost() error {
	if !r.controller || r.host != nil {
		return nil
	}
	if dir := os.Getenv("DSH_LESSON_PROFILE_DIR"); dir != "" {
		h, err := openModelHost(r.ctx, dir, &r.presetPlan)
		if err != nil {
			return err
		}
		r.host = h
	}
	return nil
}
func (h *sdkModelHost) save(selection profile.Selection) {
	// The durable Session event has already committed. A profile write is
	// independent, but shutdown must let all queued writes finish.
	wait := h.defaults.Enqueue(context.Background(), selection)
	h.writes.Go(func() {
		if <-wait != nil {
			// Never include editor errors, document values or paths.
			_, _ = os.Stderr.WriteString("session/default-save-failed\n")
		}
	})
}
func (r *sdkRuntime) providerRoute(name string) (*sdkRuntime, error) {
	if r.provider == name {
		return r, nil
	}
	if r.host == nil || !sdkMessagesProvider(name) {
		return nil, modelUnavailable
	}
	h := r.host
	h.mu.Lock()
	defer h.mu.Unlock()
	if found := h.others[name]; found != nil {
		return found, nil
	}
	// Never exchange credentials, directory state, or mutable caches between
	// providers. Only construct the secondary connection when requested.
	target := &sdkRuntime{ctx: r.ctx, images: r.images, app: r.app, deepSeek: r.deepSeek, accountConfig: r.accountConfig, provider: name}
	var err error
	empty := sdkRequestContext{}
	if name == account.ProviderName {
		err = target.openAccount(&empty)
	} else {
		err = target.openOfficial(&empty)
	}
	if err != nil {
		if target.account != nil {
			target.account.Close()
		}
		if target.official != nil {
			target.official.Close()
		}
		return nil, modelUnavailable
	}
	h.others[name] = target
	return target, nil
}
func (r *sdkRuntime) publicModels() ([]map[string]any, error) {
	if r.provider == account.ProviderName && r.account != nil {
		return r.account.Directory(r.ctx)
	}
	if r.provider == discovery.OfficialProvider && r.official != nil {
		return r.official.Directory(r.ctx)
	}
	return nil, modelUnavailable
}
func (r *sdkRuntime) choices() map[string]any {
	groups, failures := []any{}, []any{}
	providers := []string{}
	for _, name := range []string{discovery.OfficialProvider, account.ProviderName} {
		if name == account.ProviderName && r.accountConfig == nil {
			continue
		}
		owner, e := r.providerRoute(name)
		var items []map[string]any
		if e == nil {
			items, e = owner.publicModels()
		}
		title := "DeepSeek API"
		if name == account.ProviderName {
			title = "DeepSeek Account"
		}
		if e != nil {
			failures = append(failures, map[string]string{"id": name, "name": title, "message": "directory_unavailable"})
			continue
		}
		if len(items) == 0 {
			continue
		}
		models := []any{}
		for _, row := range items {
			info := map[string]any{"id": row["id"], "name": row["name"]}
			for _, key := range []string{"description", "badge"} {
				if value, ok := row[key]; ok {
					info[key] = value
				}
			}
			efforts := []map[string]string{}
			for _, id := range []string{"off", "low", "high", "max"} {
				if id == "off" || !owner.offOnly() {
					efforts = append(efforts, map[string]string{"id": id, "name": map[string]string{"off": "Off", "low": "Low", "high": "High", "max": "Max"}[id]})
				}
			}
			info["reasoning"] = map[string]any{"efforts": efforts, "defaultEffort": row["defaultReasoningEffort"]}
			models = append(models, info)
		}
		providers = append(providers, name)
		groups = append(groups, map[string]any{"id": name, "name": title, "models": models})
	}
	return map[string]any{"default": r.host.defaults.CurrentSelection(), "routableProviders": providers, "groups": groups, "failures": failures}
}
func (r *sdkRuntime) offOnly() bool {
	if r.provider == account.ProviderName {
		return r.accountConfig != nil && r.accountConfig.Thinking == "disabled"
	}
	return r.deepSeek.options.Thinking == "disabled"
}
func (r *sdkRuntime) makeChoice(value profile.Selection, requireListed bool) (*sdkChoice, error) {
	if !sdkMessagesProvider(value.Provider) || value.Model == "" {
		return nil, modelUnavailable
	}
	target, e := r.providerRoute(value.Provider)
	if e != nil {
		return nil, modelUnavailable
	}
	effort := value.ReasoningEffort
	if effort != "" && (!supportedEffort(effort) || target.offOnly() && effort != "off") {
		return nil, modelUnavailable
	}
	if requireListed {
		models, e := target.publicModels()
		if e != nil {
			return nil, modelUnavailable
		}
		found := false
		for _, row := range models {
			if row["id"] == value.Model {
				found = true
				break
			}
		}
		if !found {
			return nil, modelUnavailable
		}
	}
	route, e := requestContext(value.Provider, value.Model)
	if e != nil {
		return nil, modelUnavailable
	}
	if value.Provider == account.ProviderName {
		target.accountContext(&route)
	} else {
		target.officialContext(&route)
	}
	model, e := target.messagesModel(value.Provider, value.Model)
	if e != nil {
		return nil, modelUnavailable
	}
	return &sdkChoice{owner: target, route: route, model: model, effort: effort}, nil
}

// The event is durable immediately, but the adapter is owned by one
// step at a time. Only the worker can change it while a turn is running.
func (s *sdkSession) adoptChoiceLocked() {
	if c := s.nextChoice; c != nil {
		s.controls.ReasoningEffort = c.effort
		s.choice.Store(c)
		s.nextChoice = nil
	}
}

func (s *sdkSession) stepModel() harness.Model {
	s.mu.Lock()
	s.adoptChoiceLocked()
	c := s.choice.Load()
	s.mu.Unlock()
	if c == nil || s.child != nil {
		return nil
	}
	model := harness.BindMessagesControls(c.model, s.requestHeader(nil).Config.GenerationControls)
	return s.withDelivery(harness.BindMessagesSessionID(model, s.id))
}

func (s *sdkSession) routeOwner() *sdkRuntime {
	if choice := s.choice.Load(); choice != nil {
		return choice.owner
	}
	return s.runtime
}
func (s *sdkSession) followDefault(resume bool, previous sdkModelSelection) error {
	r := s.runtime
	if s.child != nil {
		return nil
	}
	var selected profile.Selection
	if r.application == "acp" {
		if !resume || previous.Provider == "" {
			return nil
		}
	} else {
		if r.host == nil || !r.host.implicit {
			return nil
		}
		selected = r.host.defaults.CurrentSelection()
		if r.host.effortOverride != "" {
			selected.ReasoningEffort = r.host.effortOverride
		}
	}
	if resume && previous.Provider != "" {
		selected = profile.Selection{Provider: previous.Provider, Model: previous.Model, ReasoningEffort: previous.ReasoningEffort}
	}
	bound, e := r.makeChoice(selected, false)
	if e != nil {
		return e
	}
	s.choice.Store(bound)
	s.controls.ReasoningEffort = selected.ReasoningEffort
	return nil
}
func (r *sdkRuntime) selectModel(raw json.RawMessage) (any, error) {
	var request struct {
		SessionID string `json:"sessionId"`
	}
	var values map[string]any
	if json.Unmarshal(raw, &request) != nil || json.Unmarshal(raw, &values) != nil {
		return nil, modelUnavailable
	}
	s := r.sessions[request.SessionID]
	if s == nil {
		return nil, harness.Code("session/not-found")
	}
	selection, e := profile.SelectionFrom(values)
	if e != nil {
		return nil, modelUnavailable
	}
	choice, e := r.makeChoice(selection, true)
	if e != nil {
		return nil, e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.maintenance != nil || s.child != nil {
		return nil, harness.Code("session/busy")
	}
	if err := s.installChoiceLocked(selection, choice); err != nil {
		return nil, err
	}
	r.host.save(selection)
	return map[string]any{"selected": selection}, nil
}

// A session records a route before adopting it. Only the desktop controller
// may also persist that choice as the default for future agents.
func (s *sdkSession) installChoiceLocked(selection profile.Selection, choice *sdkChoice) error {
	fact := sdkModelSelection{Provider: selection.Provider, Model: selection.Model, ReasoningEffort: selection.ReasoningEffort}
	if s.requests.currentSelection() != fact {
		if err := s.recordLocked("model/selection", fact, true); err != nil {
			return err
		}
		s.requests.pendingModel = &fact
	}
	s.nextChoice = choice
	if s.idle == nil {
		s.adoptChoiceLocked()
	}
	return nil
}
func (r *sdkRuntime) modelAction(method string, raw json.RawMessage) (any, error) {
	if r.provider == "" {
		return nil, harness.Code(sdkNotInitialized)
	}
	if !r.controller || r.host == nil {
		return nil, harness.Code("unknown DeepSeek Harness SDK runtime method: " + method)
	}
	if method == "session/modelCatalog" {
		return r.choices(), nil
	}
	if method == "session/initializeDefaultModel" {
		return nil, r.initializeDefaultModel()
	}
	return r.selectModel(raw)
}

// Login uses credential presence, even when that provider currently offers
// no models. The ordinary picker instead asks whether a model is offered.
func (r *sdkRuntime) initializeDefaultModel() error {
	_, failure, err := credentials.ModelAccess(r.deepSeek.apiKeyEnv, os.Getenv)
	if err != nil {
		return harness.Code("session/provider-credentials-unavailable")
	}
	if failure != credentials.MissingCredential {
		return nil
	}
	const missing = harness.Code("session/provider-models-unavailable")
	owner, err := r.providerRoute(account.ProviderName)
	if err != nil {
		return missing
	}
	rows, err := owner.publicModels()
	if err != nil || len(rows) == 0 {
		return missing
	}
	saved := r.host.defaults.CurrentSelection()
	if saved.Provider == account.ProviderName {
		for _, row := range rows {
			if row["id"] == saved.Model {
				return nil
			}
		}
	}
	model, _ := rows[0]["id"].(string)
	effort, _ := rows[0]["defaultReasoningEffort"].(string)
	next := profile.Selection{Provider: account.ProviderName, Model: model, ReasoningEffort: effort}
	if r.host.defaults.SaveSelection(r.ctx, next) != nil {
		return harness.Code("session/default-save-failed")
	}
	return nil
}
