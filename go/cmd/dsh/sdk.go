package main

import (
	"bufio"
	"bytes"
	"context"
	"dsh-lesson/internal/preset"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"dsh-lesson/harness"
	"dsh-lesson/internal/account"
	"dsh-lesson/internal/appspec"
	"dsh-lesson/internal/commands"
	"dsh-lesson/internal/credentials"
	"dsh-lesson/internal/delivery"
	"dsh-lesson/internal/discovery"
	"dsh-lesson/internal/instructions"
	"dsh-lesson/internal/jobs"
	"dsh-lesson/internal/mcp"
	"dsh-lesson/internal/office"
	"dsh-lesson/internal/project"
	"dsh-lesson/internal/ptc"
	"dsh-lesson/internal/schedule"
	"dsh-lesson/internal/search"
	"dsh-lesson/internal/skills"
	"dsh-lesson/internal/spill"
	"dsh-lesson/internal/title"
	"dsh-lesson/internal/web"
	"dsh-lesson/internal/workflow"
)

var sdkSensitiveEnv = regexp.MustCompile(`(?i)KEY|PASSWORD|SECRET|TOKEN|^DSH_`)

func sdkPrivateEnv(name string) bool {
	return sdkSensitiveEnv.MatchString(name) || credentials.PrivateName(name, os.Getenv("DSH_MODEL_KEY_REFS"))
}

type sdkConnection struct {
	output  *json.Encoder
	mu      sync.Mutex
	err     error
	closing bool
	cancel  context.CancelFunc
}

func (connection *sdkConnection) frame(value any, notification bool) bool {
	connection.mu.Lock()
	defer connection.mu.Unlock()
	if connection.err != nil || (notification && connection.closing) {
		return false
	}
	connection.err = connection.output.Encode(value)
	if connection.err != nil {
		connection.cancel()
		return false
	}
	return true
}

func (connection *sdkConnection) stop() {
	connection.mu.Lock()
	connection.closing = true
	connection.mu.Unlock()
	connection.cancel()
}

func (connection *sdkConnection) isClosing() bool {
	connection.mu.Lock()
	defer connection.mu.Unlock()
	return connection.closing
}

func (connection *sdkConnection) result(id json.RawMessage, value any) {
	connection.frame(map[string]any{"jsonrpc": "2.0", "id": id, "result": value}, false)
}

func (connection *sdkConnection) failure(id json.RawMessage, message string) {
	connection.frame(map[string]any{"jsonrpc": "2.0", "id": id,
		"error": rpcError{-32603, message}}, false)
}

type sdkRuntime struct {
	desktop sdkDesktopSettings
	// Local drivers observe published events and may validate an adoption
	// under the writer lease, before recovery can append anything.
	oneShot          bool
	application      string
	scheduler        *schedule.Driver
	office           *office.Service
	profileDir       string
	entries          []map[string]any
	acpPermission    func(context.Context, string) string
	beforeRestore    func(*sdkTimeline, []sdkEventRow) error
	plugins          *sdkPlugins
	presets          *preset.Registry
	presetPlan       preset.Plan
	host             *sdkModelHost
	accountConfig    *account.ProviderConfig
	account          *account.Provider
	accountModels    discovery.Catalog
	official         *discovery.Official
	officialModels   discovery.Catalog
	checkpoints      *sdkProjectionCache
	program          ptc.Config
	workflow         workflow.Config
	delivery         delivery.Config
	titles           title.Config
	mcp              *mcp.Host
	web              *web.Service
	timed            bool
	progress         sdkProgress
	spills           *spill.Store
	search           *search.Config
	skills           *skills.Registry
	files            project.Store
	instructions     *instructions.Config
	fileConfig       *project.Config
	observeFiles     bool
	subagents        bool
	childOptions     sdkChildOptions
	controller       bool
	ctx              context.Context
	app              harness.App
	conn             *sdkConnection
	provider         string
	model            string
	systemSections   map[string]string
	controls         harness.GenerationControls
	pressure         sdkPressurePolicy
	pruner           *sdkToolPrunePolicy
	requestContext   sdkRequestContext
	deepSeek         sdkDeepSeekConfig
	imageLimits      sdkImageLimits
	images           harness.ImageStore
	cwd              string
	sessions         map[string]*sdkSession // Owned by the stdio reader.
	sessionStorage   sdkSessionStorage
	work             sync.WaitGroup
	slash            *commands.Registry
	commandInstance  string
	commandSeq       uint64
	nativeTools      bool
	bashConfig       sdkBashConfig
	commands         jobs.Config
	jobs             *jobs.Registry
	hostRequests     sdkHostRequests
	askUser          bool
	questionTimeout  int
	answerQuestions  bool
	approvalRequests bool
	approval         sdkApprovalConfig
	permissions      sdkPermissionConfig
	feedback         bool
	goals            sdkGoalConfig
	plan             sdkPlanConfig
	hookID           atomic.Uint64
}

const sdkNotInitialized = "SDK server is not initialized"

func serveSDK(ctx context.Context, in io.Reader, out io.Writer, app harness.App, config sdkRuntimeConfig) error {
	return runSDKRuntime(ctx, in, out, app, config, nil)
}

func runSDKRuntime(ctx context.Context, in io.Reader, out io.Writer, app harness.App, config sdkRuntimeConfig, local func(*sdkRuntime) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	conn := &sdkConnection{output: json.NewEncoder(out), cancel: cancel}
	configured := os.Getenv("DSH_SDK_COMMANDS")
	if configured != "" && configured != "compact" {
		return harness.Code("invalid_config")
	}
	if config.imageLimits == (sdkImageLimits{}) {
		config.imageLimits = sdkDefaultImageLimits
	}
	images, err := sdkAttachmentStore(app.Journal.Root, config.imageLimits.home)
	if err != nil {
		return err
	}
	storage, err := config.sessions.resolve()
	if err != nil {
		return err
	}
	checkpoints, err := config.projection.open()
	if err != nil {
		return err
	}
	if checkpoints != nil {
		defer checkpoints.Close()
	}
	var registry *skills.Registry
	if config.skills.Tool && os.Getenv("DSH_PROFILE") != "status-only" {
		registry = &skills.Registry{Config: config.skills}
		if config.application == "sdk" {
			for _, spec := range appspec.Stock().Skills {
				if !config.desktop.disabled.AllowsSkill(spec.Name, config.desktop.cards) {
					continue
				}
				d := skills.Bundled{Definition: skills.Definition{Name: spec.Name, Description: spec.Description, Body: spec.Body, User: spec.User, Model: true}, Provider: spec.Provider}
				if spec.Provider == "" {
					d.Resources = func() (string, error) { return appspec.ResourceDirectory(sdkDSHHome(), spec.Name) }
				}
				registry.Bundled = append(registry.Bundled, d)
			}
		}
	}
	var archive *spill.Store
	if config.spills.Enabled {
		archive = &spill.Store{Config: config.spills}
	}
	if os.Getenv("DSH_PROFILE") == "status-only" {
		config.mcp = nil
	}
	if config.presetPlan.Enabled && !config.controller {
		return harness.Code("invalid_config")
	}
	presets, pe := config.presetPlan.Build()
	if pe != nil {
		return harness.Code("invalid_config")
	}
	if presets != nil {
		defer presets.Close()
	}
	runtime := sdkRuntime{presets: presets, presetPlan: config.presetPlan, accountConfig: config.account, checkpoints: checkpoints, workflow: config.workflow, program: config.program, delivery: config.delivery, titles: config.titles, web: &web.Service{Config: config.web}, mcp: mcp.Open(ctx, config.mcp, !config.noMCPResources), timed: config.timed, commands: config.commands, jobs: jobs.New(config.commands), progress: config.progress, spills: archive, skills: registry, search: config.search, ctx: ctx, controller: config.controller, subagents: config.subagents, childOptions: config.childOptions, app: app, conn: conn, sessions: make(map[string]*sdkSession), imageLimits: config.imageLimits,
		images: images, sessionStorage: storage, application: config.application, desktop: config.desktop, profileDir: config.profileDir, entries: config.entries,
		instructions: config.instructions, fileConfig: config.fileConfig, observeFiles: config.observeFiles,
		slash: commands.New(map[string]bool{"compact": config.compactCommand || configured == "compact", "permission": config.permissionQuery,
			"plan": config.plan.command, "goal": config.goals.query, "feedback": config.feedback, "export": config.exportCommand}), deepSeek: config.deepSeek, nativeTools: os.Getenv("DSH_PROFILE") == "",
		bashConfig: config.bash.withDefaults(), askUser: config.askUser, questionTimeout: config.questionTimeout,
		approval: config.approval, permissions: config.permissions, feedback: config.feedback, goals: config.goals, plan: config.plan,
		hostRequests: sdkHostRequests{conn: conn, pending: make(map[string]chan sdkHostReply)}}
	if local != nil {
		runErr := local(&runtime)
		conn.stop()
		stopErr := runtime.stop()
		if runErr != nil {
			return runErr
		}
		return stopErr
	}
	if closer, ok := in.(io.Closer); ok {
		stopClosing := context.AfterFunc(ctx, func() { _ = closer.Close() })
		defer stopClosing()
	}
	scanner := bufio.NewScanner(in)
	const maxSDKFrame = 270 << 20
	scanner.Buffer(make([]byte, 64<<10), maxSDKFrame+3)
	var batchDone bool
	scanner.Split(func(data []byte, eof bool) (int, []byte, error) {
		advance, line, err := sdkLine(data, eof)
		if line != nil {
			batchDone = bytes.IndexByte(data[advance:], '\n') < 0
		}
		return advance, line, err
	})
	var pending sdkAdmissionBatch
	var shutdown json.RawMessage
	var inputErr error
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) > maxSDKFrame {
			inputErr = harness.Code("rpc_input")
			break
		}
		shutdown = runtime.receive(line, &pending)
		if shutdown != nil {
			break
		}
		if batchDone {
			pending.flush()
		}
	}
	conn.stop()
	pending.flush()
	cleanupErr := runtime.stop()
	if shutdown != nil {
		if cleanupErr != nil {
			conn.failure(shutdown, cleanupErr.Error())
		} else {
			conn.result(shutdown, map[string]any{})
		}
	}
	if conn.err != nil {
		return harness.Code("rpc_output")
	}
	if inputErr != nil || scanner.Err() != nil {
		return harness.Code("rpc_input")
	}
	if shutdown != nil {
		return nil
	}
	return cleanupErr
}

func (r *sdkRuntime) receive(line []byte, pending *sdkAdmissionBatch) json.RawMessage {
	if !utf8.Valid(line) {
		return nil
	}
	var request struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if json.Unmarshal(line, &request) != nil || !validID(request.ID) || string(request.ID) == "null" {
		return nil // The pinned upstream transport ignores malformed lines and notices.
	}
	switch request.Method {
	case "":
		var id string
		if json.Unmarshal(request.ID, &id) == nil {
			_, failed := object(request.Error)
			r.hostRequests.accept(id, sdkHostReply{value: request.Result, failed: failed})
		}
	case "shutdown":
		return request.ID
	case "initialize":
		// The original resolves its adapter before publishing the route.
		// Requests already in this batch still see the previous state.
		pending.requests = append(pending.requests, func() {
			r.dispatch(request.ID, request.Method, request.Params, pending)
		})
	case "commands/list", "commands/execute", "session-feedback/record", "session/prompt", "session/query", "session/resume", "session/working-directory/get", "session/working-directory/set":
		if r.provider == "" {
			r.dispatch(request.ID, request.Method, request.Params, pending)
			return nil
		}
		// Session resolution reaches an asynchronous boundary in the SDK.
		// A shutdown read in this same batch can close it before any input
		// or command is admitted.
		pending.requests = append(pending.requests, func() {
			if r.ctx.Err() != nil {
				r.conn.failure(request.ID, "SDK server is shutting down")
				return
			}
			r.dispatch(request.ID, request.Method, request.Params, pending)
		})
	default:
		r.dispatch(request.ID, request.Method, request.Params, pending)
	}
	return nil
}

func (r *sdkRuntime) stop() error {
	if r.office != nil {
		defer r.office.Close()
	}
	if r.scheduler != nil {
		r.scheduler.Close()
	}
	if r.plugins != nil {
		defer r.plugins.manager.Close()
	}
	if r.host != nil {
		defer r.host.close()
	}
	if r.official != nil {
		defer r.official.Close()
	}
	if r.account != nil {
		defer r.account.Close()
	}
	r.work.Wait()
	r.mcp.Close()
	if r.jobs != nil {
		r.jobs.Close()
	}
	var cleanupErr error
	var firstFailure sync.Once
	var cleanup sync.WaitGroup
	for _, session := range r.sessions {
		cleanup.Go(func() {
			session.program.Close()
			if err := session.bash.close(); err != nil {
				firstFailure.Do(func() { cleanupErr = err })
			}
			session.clearDirectoryNotices()
			if err := session.timeline.close(); err != nil {
				firstFailure.Do(func() { cleanupErr = err })
			}
		})
	}
	cleanup.Wait()
	return cleanupErr
}

func sdkLine(data []byte, eof bool) (int, []byte, error) {
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		return i + 1, bytes.TrimSuffix(data[:i], []byte("\r")), nil
	}
	if eof {
		return len(data), nil, nil
	}
	return 0, nil, nil
}

func (r *sdkRuntime) dispatch(id json.RawMessage, method string, params json.RawMessage, pending *sdkAdmissionBatch) {
	switch method {
	case "initialize":
		if err := r.initialize(params); err != nil {
			r.conn.failure(id, err.Error())
		} else {
			r.conn.result(id, map[string]any{"serverInfo": map[string]string{
				"name": "deepseek-harness-sdk-runtime", "version": "0.0.1",
			}})
		}
	case "session/prompt", "session/query":
		if err := r.admit(id, method, params, pending); err != nil {
			r.conn.failure(id, err.Error())
		}
	case "commands/list", "commands/execute", "session-feedback/record":
		if err := r.hostCommand(id, method, params, pending); err != nil {
			r.conn.failure(id, err.Error())
		}
	case "pluginManager/installBundle", "pluginManager/inspect", "pluginManager/waitForInstall", "pluginManager/cancelInstall", "pluginManager/progress":
		r.dispatchPackage(id, method, params)
	case "pluginManager/listPlugins", "pluginManager/listBundles", "pluginManager/setPluginEnabled", "pluginManager/setBundleEnabled", "pluginManager/setVersionExemption", "pluginManager/listVersionExemptions", "pluginManager/removeBundle", "pluginManager/operations":
		data, err := r.pluginAction(method, params)
		if err != nil {
			r.conn.failure(id, err.Error())
		} else {
			r.conn.result(id, data)
		}
	case "agentPresets/list", "agentPresets/read", "agentPresets/select", "agentPresets/inventory", "session/create":
		data, err := r.presetAction(method, params)
		if err != nil {
			r.conn.failure(id, err.Error())
		} else {
			r.conn.result(id, data)
		}
	case "settings/describe", "settings/update", "settings/replace", "settings/mutate":
		r.settingsAction(id, method, params)
	case "session/selectModel", "session/modelCatalog", "session/initializeDefaultModel":
		data, err := r.modelAction(method, params)
		if err != nil {
			r.conn.failure(id, err.Error())
		} else {
			r.conn.result(id, data)
		}
	case "models/list":
		if !r.controller {
			r.conn.failure(id, "unknown DeepSeek Harness SDK runtime method: "+method)
			return
		}
		items, e := r.modelDirectory(params)
		if e != nil {
			r.conn.failure(id, e.Error())
		} else {
			r.conn.result(id, items)
		}
	case "session/fork":
		if !r.controller {
			r.conn.failure(id, "unknown DeepSeek Harness SDK runtime method: "+method)
			return
		}
		child, err := r.forkSession(params)
		if err != nil {
			r.conn.failure(id, err.Error())
		} else {
			r.conn.result(id, map[string]string{"sessionId": child})
		}
	case "session/wait", "session/resume":
		if err := r.sessionRequest(id, method, params); err != nil {
			r.conn.failure(id, err.Error())
		}
	case "session/working-directory/get", "session/working-directory/set":
		cwd, err := r.workingDirectory(method, params)
		if err != nil {
			r.conn.failure(id, err.Error())
		} else {
			r.conn.result(id, map[string]string{"cwd": cwd})
		}
	default:
		r.conn.failure(id, "unknown DeepSeek Harness SDK runtime method: "+method)
	}
}

func (r *sdkRuntime) initialize(raw json.RawMessage) error {
	var params struct {
		CWD      string `json:"cwd"`
		Provider string `json:"provider"`
		Model    string `json:"model"`
	}
	if json.Unmarshal(raw, &params) != nil || params.CWD == "" || strings.ContainsRune(params.CWD, 0) {
		return harness.Code("invalid_initialize")
	}
	values, _ := object(raw)
	if err := r.setupPlugins(); err != nil {
		return err
	}
	if err := r.setupHost(); err != nil {
		return err
	}
	explicitEffort := values["reasoningEffort"] != nil
	implicit := r.host != nil && values["provider"] == nil && values["model"] == nil
	if implicit {
		defaults := r.host.defaults.CurrentSelection()
		params.Provider, params.Model = defaults.Provider, defaults.Model
		if defaults.ReasoningEffort != "" && values["reasoningEffort"] == nil {
			values["reasoningEffort"], _ = json.Marshal(defaults.ReasoningEffort)
		}
	}
	if strings.TrimSpace(params.Model) == "" {
		return harness.Code("invalid_initialize")
	}
	if r.provider != "" {
		return harness.Code("already_initialized")
	}
	if flag := string(values["approvalRequests"]); flag != "" && flag != "true" && flag != "false" {
		return harness.Code("initialize approvalRequests must be a boolean")
	}
	disabled := params.Provider == discovery.OfficialProvider && r.deepSeek.options.Thinking == "disabled" ||
		params.Provider == account.ProviderName && r.accountConfig != nil && r.accountConfig.Thinking == "disabled"
	controls, err := parseSDKControls(values, params.Provider, params.Model, disabled)
	if err != nil {
		return err
	}
	routeContext, err := requestContext(params.Provider, params.Model)
	if err != nil {
		return err
	}
	pressure, err := readPressurePolicy()
	if err != nil {
		return err
	}
	pruner, err := readToolPrunePolicy()
	if err != nil {
		return err
	}
	switch params.Provider {
	case "scripted":
		r.app.Model = harness.Scripted{}
	case "deepseek-official", account.ProviderName:
		if params.Provider == account.ProviderName {
			if err := r.openAccount(&routeContext); err != nil {
				return err
			}
		}
		if params.Provider == discovery.OfficialProvider {
			if e := r.openOfficial(&routeContext); e != nil {
				return e
			}
		}
		model, err := r.messagesModel(params.Provider, params.Model)
		if err != nil {
			return err
		}
		r.app.Model = model
	default:
		return harness.Code("unsupported_provider")
	}
	if r.host != nil {
		r.host.implicit = implicit
		if explicitEffort {
			r.host.effortOverride = controls.ReasoningEffort
		}
	}
	r.provider, r.model = params.Provider, params.Model
	r.systemSections = sdkSystemSections(r.goals)
	r.controls, r.requestContext = controls, routeContext
	r.pressure = pressure
	r.pruner = pruner
	r.cwd = params.CWD
	capabilities, _ := object(values["capabilities"])
	r.answerQuestions = string(capabilities["userQuestions"]) == "true"
	r.approvalRequests = string(values["approvalRequests"]) == "true"
	if r.application == "sdk" {
		if !r.desktop.disabled["tool-document"] {
			r.office = office.Open(sdkDSHHome())
		}
		if !r.desktop.disabled["schedule"] {
			r.scheduler = schedule.Start(r.ctx, schedule.Store{Root: filepath.Join(sdkDSHHome(), "storages")})
		}
	}
	return nil
}

func (r *sdkRuntime) sessionRequest(id json.RawMessage, method string, raw json.RawMessage) error {
	if method == "session/resume" {
		return r.resumeRequest(id, raw)
	}
	params, _ := object(raw)
	sessionID, valid := stringValue(params["sessionId"])
	if !valid {
		return harness.Code("session/wait requires a sessionId string")
	}
	if r.provider == "" {
		return harness.Code(sdkNotInitialized)
	}
	session := r.sessions[sessionID]
	if session == nil {
		return harness.Code("unknown SDK session: " + sessionID)
	}
	r.work.Add(1)
	go func() {
		defer r.work.Done()
		if err := session.wait(r.ctx); err != nil {
			r.conn.failure(id, err.Error())
		} else {
			r.conn.result(id, map[string]any{})
		}
	}()
	return nil
}

func (r *sdkRuntime) resumeRequest(id json.RawMessage, raw json.RawMessage) error {
	values, _ := object(raw)
	sessionID, ok := nonemptyString(values["sessionId"])
	if !ok {
		return harness.Code("session/resume requires a non-empty sessionId string")
	}
	if key, found := sdkUnknownResumeKey(raw); found {
		return harness.Code("unknown session/resume parameter " + sdkJSONString(key) + "; expected sessionId and optional permissionMode")
	}
	rawMode, hasMode := values["permissionMode"]
	mode, validMode := nonemptyString(rawMode)
	if hasMode && !validMode {
		return harness.Code("session/resume permissionMode must be a non-empty string")
	}
	if r.provider == "" {
		return harness.Code(sdkNotInitialized)
	}
	if !r.sessionStorage.validID(sessionID) {
		return harness.Code("invalid_session")
	}
	if r.sessions[sessionID] != nil {
		return harness.Code("SDK session is already open or opening: " + sessionID)
	}
	if hasMode {
		if err := r.permissions.resolve(mode); err != nil {
			return err
		}
	}
	if _, err := r.openSession(sessionID, true, mode); err != nil {
		return err
	}
	r.conn.result(id, map[string]any{})
	return nil
}

// JSON has already been parsed. Match Object.keys order for the rejection:
// array-index keys precede other keys, which stay in wire order.
func sdkUnknownResumeKey(raw json.RawMessage) (string, bool) {
	fields := json.NewDecoder(bytes.NewReader(raw))
	_, _ = fields.Token()
	var unknown string
	found := false
	minIndex := uint64(1<<32 - 1)
	for fields.More() {
		field, _ := fields.Token()
		key := field.(string)
		var value json.RawMessage
		_ = fields.Decode(&value)
		if key == "sessionId" || key == "permissionMode" {
			continue
		}
		index, err := strconv.ParseUint(key, 10, 32)
		if err == nil && index < minIndex && strconv.FormatUint(index, 10) == key {
			minIndex, unknown, found = index, key, true
		} else if !found {
			unknown, found = key, true
		}
	}
	return unknown, found
}

func sdkStoreFallback(store *harness.Journal) {
	if store.Root != "" {
		return
	}
	if home := sdkDSHHome(); home != "" {
		store.Root = filepath.Join(home, "lesson-sdk")
	}
}
