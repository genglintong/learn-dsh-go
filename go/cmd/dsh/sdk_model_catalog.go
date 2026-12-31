package main

import (
	"bytes"
	"dsh-lesson/internal/discovery"
	"dsh-lesson/internal/preset"
	"encoding/json"
	"io"
	"maps"
	"os"
	"runtime"

	"dsh-lesson/harness"
	"dsh-lesson/internal/account"
	"dsh-lesson/internal/acp"
	"dsh-lesson/internal/appspec"
	"dsh-lesson/internal/credentials"
	"dsh-lesson/internal/delivery"
	"dsh-lesson/internal/instructions"
	"dsh-lesson/internal/jobs"
	"dsh-lesson/internal/launcher"
	"dsh-lesson/internal/mcp"
	"dsh-lesson/internal/project"
	"dsh-lesson/internal/ptc"
	"dsh-lesson/internal/search"
	"dsh-lesson/internal/skills"
	"dsh-lesson/internal/spill"
	"dsh-lesson/internal/title"
	"dsh-lesson/internal/web"
	"dsh-lesson/internal/workflow"
	"go.yaml.in/yaml/v3"
)

type sdkDeepSeekConfig struct {
	apiKeyEnv    string
	options      discovery.OfficialConfig
	customWindow bool
}

type sdkRuntimeConfig struct {
	desktop         sdkDesktopSettings
	application     string
	profileDir      string
	entries         []launcher.Row
	acp             acp.Config
	presetPlan      preset.Plan
	account         *account.ProviderConfig
	projection      sdkProjectionPolicy
	program         ptc.Config
	workflow        workflow.Config
	delivery        delivery.Config
	titles          title.Config
	web             web.Config
	noMCPResources  bool
	mcp             []mcp.Config
	timed           bool
	progress        sdkProgress
	spills          spill.Config
	search          *search.Config
	skills          skills.Config
	compactCommand  bool
	feedback        bool
	exportCommand   bool
	instructions    *instructions.Config
	fileConfig      *project.Config
	observeFiles    bool
	subagents       bool
	childOptions    sdkChildOptions
	controller      bool
	deepSeek        sdkDeepSeekConfig
	imageLimits     sdkImageLimits
	bash            sdkBashConfig
	commands        jobs.Config
	askUser         bool
	questionTimeout int
	approval        sdkApprovalConfig
	permissions     sdkPermissionConfig
	permissionQuery bool
	goals           sdkGoalConfig
	plan            sdkPlanConfig
	sessions        sdkSessionStorage
}

func loadSDKLayers(start launcher.Start, base string) (sdkRuntimeConfig, error) {
	settings := sdkRuntimeConfig{workflow: workflow.Default(), program: ptc.Default(), delivery: delivery.Default(os.Getenv("DSH_LOG_ALLOWED_ORIGINS"), os.Getenv("DSH_PACKAGES_ALLOWED_ORIGINS")), titles: title.Default(), web: web.Default(), commands: jobs.Default(), childOptions: sdkChildOptions{limit: 8}, goals: sdkGoalConfig{maxRounds: 256, blockedAfter: 3}}
	settings.application = start.Runtime
	settings.desktop = desktopDefaults(start.Runtime)
	settings.profileDir = start.Dir
	settings.entries = start.Entries
	settings.acp = acp.Default()
	settings.deepSeek.options, _ = discovery.ParseOfficial(nil)
	invalid := harness.Code("invalid_config")
	insertedPlugins := make(map[string]bool)
	// sdk-minimal has two rows per dialect. Replacing a row's config does
	// not enable it, so resolve the active tool and backend after all patches.
	windows := runtime.GOOS == "windows"
	tools := map[string]*sdkBashConfig{"persistent-bash": {}, "persistent-pwsh": {power: true}}
	active := map[string]bool{"persistent-bash": !windows, "persistent-pwsh": windows, "terminal-bash": !windows, "terminal-pwsh": windows}
	terminals := map[string]sdkBashTerminalConfig{"terminal-bash": defaultSDKTerminalConfig(), "terminal-pwsh": sdkTerminalPatch(map[string]any{"shellDialect": "pwsh", "timeoutMs": 300000})}
	// Only the trusted built-in template and the accepted data changes
	// come from memory. Explicit overlays still use the checked file reader.
	var initial [][]byte
	// The deployment variable feeds two defaults in the shipped base.
	// Apply it before any user overlay, never after Session recovery.
	deploymentMode := ""
	if start.Runtime == "sdk" || start.Runtime == "acp" {
		if mode, ok := os.LookupEnv("DSH_PERMISSION_MODE"); ok {
			if !sdkSandboxMode(mode) {
				return sdkRuntimeConfig{}, invalid
			}
			deploymentMode = mode
		}
	}
	if base != "" {
		initial = append(initial, []byte(base))
	}
	if len(start.Changes) != 0 {
		body, err := json.Marshal(start.Changes)
		if err != nil {
			return sdkRuntimeConfig{}, invalid
		}
		initial = append(initial, body)
	}
	var fileTools fileToolSettings
	for i := 0; i < len(initial)+len(start.Paths); i++ {
		var data []byte
		var err error
		if i < len(initial) {
			data = initial[i]
		} else {
			data, err = launcher.ReadOverlay(start.Paths[i-len(initial)])
			if err != nil {
				return sdkRuntimeConfig{}, invalid
			}
		}
		decoder := yaml.NewDecoder(bytes.NewReader(data))
		var syntax yaml.Node
		var document []map[string]any
		var trailing any
		if decoder.Decode(&syntax) != nil || syntax.Decode(&document) != nil || document == nil || decoder.Decode(&trailing) != io.EOF {
			return sdkRuntimeConfig{}, invalid
		}
		for index, entry := range document {
			if inserted, ok := entry["insert"].([]any); ok && len(entry) == 1 && len(inserted) > 0 {
				insertNode := sdkYAMLField(syntax.Content[0].Content[index], "insert")
				if insertNode != nil && insertNode.Kind == yaml.AliasNode {
					insertNode = insertNode.Alias
				}
				for pluginIndex, value := range inserted {
					plugin, _ := value.(map[string]any)
					id, _ := plugin["id"].(string)
					if plugin["name"] == preset.Declaration || plugin["name"] == preset.RegistryName {
						fields, ok := plugin["config"].(map[string]any)
						name, _ := plugin["name"].(string)
						if fields == nil && len(plugin) == 2 {
							fields = map[string]any{}
							ok = true
						}
						if !ok || id == "" || insertedPlugins[id] || len(plugin) > 3 || !settings.presetPlan.Insert(name, id, fields) {
							return sdkRuntimeConfig{}, invalid
						}
						insertedPlugins[id] = true
						settings.delivery.Add(id, name)
						continue
					}
					if plugin["name"] == "@deepseek-ai/dsh-mcp-client" {
						fields, ok := plugin["config"].(map[string]any)
						if id == "" || insertedPlugins[id] || len(plugin) != 3 || !ok {
							return sdkRuntimeConfig{}, invalid
						}
						server, err := mcp.Parse(fields, settings.mcp)
						if err != nil {
							return sdkRuntimeConfig{}, invalid
						}
						settings.delivery.Add(id, "@deepseek-ai/dsh-mcp-client")
						settings.mcp = append(settings.mcp, server)
						insertedPlugins[id] = true
						continue
					}
					name := "@deepseek-ai/dsh-" + id
					if id == ptc.RuntimePlugin {
						name = "@deepseek-ai/dsh-ptc-runtime-node"
					} else if id == "session-title-llm" {
						name = "@deepseek-ai/dsh-session-title-first-prompt-llm"
					} else if id == "timeout-policy" {
						name = "@deepseek-ai/dsh-tool-call-timeout-policy"
					} else if id == "tool-subagent-fork" {
						name = "@deepseek-ai/dsh-tool-subagent"
					} else if id == "approval" {
						name = "@deepseek-ai/dsh-user-approval"
					} else if id == "permission" {
						name = "@deepseek-ai/dsh-permission-presets"
					}
					settings.delivery.Add(id, name)
					fields, configured := plugin["config"].(map[string]any)
					if plugin["name"] != name || insertedPlugins[id] || len(plugin) != 2 && (len(plugin) != 3 || !configured) {
						return sdkRuntimeConfig{}, invalid
					}
					switch id {
					case account.ProviderPlugin:
						parsed, e := account.ParseProvider(fields)
						if e != nil {
							return sdkRuntimeConfig{}, invalid
						}
						settings.account = &parsed
					case "storage", "storage-json", "storage-domain", "session-projection-cache":
						if !settings.projection.insert(id, fields) {
							return sdkRuntimeConfig{}, invalid
						}
					case "session-title-llm":
						if settings.titles.LLM = title.Configure(fields); settings.titles.LLM == nil {
							return sdkRuntimeConfig{}, invalid
						}
					case "plan-mode":
						section, ok := fields["section"].(string)
						if len(fields) != 1 || !ok || trimSystemText(section) == "" {
							return sdkRuntimeConfig{}, invalid
						}
						settings.plan.section = section
					case "goal", "tool-goal":
						key, target := "defaultMaxGoalRounds", &settings.goals.maxRounds
						if id == "tool-goal" {
							key, target = "blockedAfterConsecutiveRounds", &settings.goals.blockedAfter
						}
						if len(fields) != 0 {
							count, ok := catalogInteger(fields[key])
							if len(fields) != 1 || !ok || count > 9007199254740991 || int64(int(count)) != count {
								return sdkRuntimeConfig{}, invalid
							}
							*target = int(count)
						}
					case "timeout-policy":
						if len(fields) != 0 {
							return sdkRuntimeConfig{}, invalid
						}
						settings.timed = true
					case "tool-todo", "repeat-tool-reminder":
						if !settings.progress.configure(id, fields) {
							return sdkRuntimeConfig{}, invalid
						}
					case "spill-local", "spill-policy":
						if !configureSpill(&settings.spills, id, fields) {
							return sdkRuntimeConfig{}, invalid
						}
					case "tool-fs-search":
						cfg := search.Defaults()
						sample, ok := fields["sampleOverCapGlobResults"].(bool)
						if !ok {
							return sdkRuntimeConfig{}, invalid
						}
						cfg.Sample = sample
						limits := map[string]*int{
							"globMaxResults": &cfg.Paths, "grepMaxMatches": &cfg.Matches, "grepMaxLineBytes": &cfg.LineBytes,
							"searchMetaMaxBytes": &cfg.MetaBytes, "rawOutputMaxBytes": &cfg.RawBytes, "graceMs": &cfg.GraceMS,
							"stderrMaxBytes": &cfg.StderrBytes, "timeoutMs": &cfg.TimeoutMS,
						}
						for key, v := range fields {
							if key == "sampleOverCapGlobResults" {
								continue
							}
							dest := limits[key]
							n, ok := catalogInteger(v)
							if dest == nil || !ok || n > 2147483647 {
								return sdkRuntimeConfig{}, invalid
							}
							*dest = int(n)
						}
						settings.search = &cfg
					case "skill", "skill-filesystem", "tool-skill":
						if !settings.skills.Insert(id, fields) {
							return sdkRuntimeConfig{}, invalid
						}
					case "agent-instructions":
						cfg, ok := instructions.Parse(fields)
						if !ok {
							return sdkRuntimeConfig{}, invalid
						}
						settings.instructions = cfg
					case "fs-observation-policy":
						if len(fields) != 0 {
							return sdkRuntimeConfig{}, invalid
						}
						settings.observeFiles = true
					case "agent-team":
						settings.childOptions.team = teamOptions(fields)
						if settings.childOptions.team == nil {
							return sdkRuntimeConfig{}, invalid
						}
					case "tool-agent-team":
						if len(fields) != 0 {
							return sdkRuntimeConfig{}, invalid
						}
					case "subagent-fork-in-process":
						if len(fields) != 0 && (len(fields) != 1 || fields["providerName"] != "fork") {
							return sdkRuntimeConfig{}, invalid
						}
					case "tool-subagent-fork":
						if raw, found := fields["maxDepth"]; found {
							if !settings.childOptions.depthOption("fork", raw) {
								return sdkRuntimeConfig{}, invalid
							}
							delete(fields, "maxDepth")
						}
						if len(fields) != 2 || fields["provider"] != "fork" || fields["toolName"] != "subagent_fork" {
							return sdkRuntimeConfig{}, invalid
						}
					case "tool-subagent":
						if raw, found := fields["maxDepth"]; found {
							if !settings.childOptions.depthOption("spawn", raw) {
								return sdkRuntimeConfig{}, invalid
							}
							delete(fields, "maxDepth")
						}
						if fields["provider"] != "spawn" || (len(fields) != 1 && (len(fields) != 2 || fields["toolName"] != "subagent")) {
							return sdkRuntimeConfig{}, invalid
						}
					case "subagent":
						if raw, found := fields["maxDepth"]; found {
							if !settings.childOptions.depthOption("", raw) {
								return sdkRuntimeConfig{}, invalid
							}
							delete(fields, "maxDepth")
						}
						if len(fields) != 0 {
							count, ok := catalogInteger(fields["maxActiveSubagents"])
							if len(fields) != 1 || !ok || count > 9007199254740991 || int64(int(count)) != count {
								return sdkRuntimeConfig{}, invalid
							}
							settings.childOptions.limit = int(count)
						}
					case "session-query-sqlite":
						if len(fields) != 2 || fields["path"] != ":memory:" || fields["openAt"] != "never" {
							return sdkRuntimeConfig{}, invalid
						}
						settings.childOptions.query = true
					case "tool-subagent-control":
						settings.childOptions.control = true
						settings.childOptions.interrupt = true
						if len(fields) != 0 {
							enabled, ok := fields["interrupt"].(bool)
							if len(fields) != 1 || !ok {
								return sdkRuntimeConfig{}, invalid
							}
							settings.childOptions.interrupt = enabled
						}
					case "command-goal", "goal-round-driver", "subagent-spawn-in-process":
						if len(fields) != 0 {
							return sdkRuntimeConfig{}, invalid
						}
					case "commands", "command-compact", "command-feedback", "session-log-export":
						if len(fields) != 0 {
							return sdkRuntimeConfig{}, invalid
						}
					case "workflow-ptc", "tool-workflow":
						if !settings.workflow.Configure(id, fields) {
							return sdkRuntimeConfig{}, invalid
						}
					case ptc.RuntimePlugin, ptc.RegistryPlugin:
						if !settings.program.Configure(id, fields) {
							return sdkRuntimeConfig{}, invalid
						}
					case "web", "web-fetch-http", "web-search-deepseek", "web-deepseek-api", "tool-web":
						if !settings.web.Configure(id, fields) {
							return sdkRuntimeConfig{}, invalid
						}
					case "bash-sandbox", "bash-local", "pwsh-local", "pwsh-sandbox", "tool-pwsh", "tool-bash", "tool-jobs", "shell-env":
						if id == "bash-local" || id == "pwsh-local" {
							settings.approval.bashLocal = true
						}
						if !settings.commands.Configure(id, fields) {
							return sdkRuntimeConfig{}, invalid
						}
					case "permission":
						var node *yaml.Node
						if insertNode != nil && pluginIndex < len(insertNode.Content) {
							node = sdkYAMLField(insertNode.Content[pluginIndex], "config")
						}
						if !settings.permissions.insertPresets(fields, node) {
							return sdkRuntimeConfig{}, invalid
						}
					case "user-questions":
						if configured {
							return sdkRuntimeConfig{}, invalid
						}
					case "tool-ask-user":
						timeout, ok := sdkQuestionConfig(fields)
						if !ok {
							return sdkRuntimeConfig{}, invalid
						}
						settings.questionTimeout = timeout
					default:
						if id == "approval" && i == 0 && deploymentMode == sdkFullAccess {
							fields = map[string]any{"policy": "never"}
						}
						if !settings.approval.insert(id, fields) {
							return sdkRuntimeConfig{}, invalid
						}
					}
					insertedPlugins[id] = true
				}
				continue
			}
			if id, ok := entry["id"].(string); ok {
				if settings.application == "sdk" && appspec.ApplicationRow(id) {
					if cfg, has := entry["config"].(map[string]any); has && id == "tool-ask-user" {
						seconds, ok := sdkQuestionConfig(cfg)
						if !ok {
							return sdkRuntimeConfig{}, invalid
						}
						settings.questionTimeout = seconds
					}
					if !settings.desktop.patch(id, entry) {
						return sdkRuntimeConfig{}, invalid
					}
					continue
				}
				if id == "tool-fs" {
					if !fileTools.apply(entry) {
						return sdkRuntimeConfig{}, invalid
					}
					continue
				}
				if base != "" && len(entry) == 2 && entry["disabled"] == true && (id == "otel" || id == "session-telemetry-otel" || id == "session-title-llm") {
					continue
				}
				if id == delivery.LogPlugin || id == delivery.PackagePlugin {
					if !settings.delivery.Configure(id, entry) {
						return sdkRuntimeConfig{}, invalid
					}
					continue
				}
				if flag, ok := entry["disabled"].(bool); ok {
					if _, known := active[id]; known && len(entry) == 2 {
						active[id] = !flag
						continue
					}
					settings.delivery.Disable(id, flag)
					if id == "tool-registry-native" && len(entry) == 2 {
						settings.program.NativeDisabled = flag
						continue
					}
				}
			}

			if entry["id"] == "session-title" && len(entry) == 2 {
				if flag, ok := entry["disabled"].(bool); ok {
					settings.titles.Disabled = flag
					continue
				}
				if cfg, ok := entry["config"].(map[string]any); ok && settings.titles.Patch(cfg) {
					continue
				}
				return sdkRuntimeConfig{}, invalid
			}
			if entry["id"] == "mcp-resources" && len(entry) == 2 {
				if disabled, ok := entry["disabled"].(bool); ok {
					settings.noMCPResources = disabled
					continue
				}
			}
			config, _ := entry["config"].(map[string]any)
			if len(entry) != 2 || config == nil {
				return sdkRuntimeConfig{}, invalid
			}
			if entry["id"] == "acp" && start.Runtime == "acp" {
				if settings.acp.Apply(config) != nil {
					return sdkRuntimeConfig{}, invalid
				}
				continue
			}
			if entry["id"] == "jobs" {
				if !settings.commands.Configure("jobs", config) {
					return sdkRuntimeConfig{}, invalid
				}
				continue
			}
			if entry["id"] == "sessions" {
				if err := settings.sessions.patch(config); err != nil {
					return sdkRuntimeConfig{}, err
				}
				continue
			}
			if id, _ := entry["id"].(string); id == "terminal-bash" || id == "terminal-pwsh" {
				terminals[id] = sdkTerminalPatch(config)
				continue
			}
			if entry["id"] == "sandbox-policy" {
				if i == 0 && deploymentMode != "" {
					config["mode"] = deploymentMode
				}
				if !settings.permissions.patchSandbox(config) {
					return sdkRuntimeConfig{}, invalid
				}
				continue
			}
			if entry["id"] == "attachment-local" {
				settings.imageLimits, err = sdkImageLimitPatch(config)
				if err != nil {
					return sdkRuntimeConfig{}, err
				}
				continue
			}
			if len(config) == 0 {
				return sdkRuntimeConfig{}, invalid
			}
			if id, _ := entry["id"].(string); tools[id] != nil {
				if err := tools[id].patch(config); err != nil {
					return sdkRuntimeConfig{}, err
				}
				continue
			}
			if entry["id"] != "llm-deepseek" {
				return sdkRuntimeConfig{}, invalid
			}
			fields := maps.Clone(config)
			if value, exists := fields["apiKeyEnv"]; exists {
				ref, ok := value.(string)
				if !ok || !credentials.ModelRefAllowed(ref, os.Getenv("DSH_MODEL_KEY_REFS")) {
					return sdkRuntimeConfig{}, invalid
				}
				settings.deepSeek.apiKeyEnv = ref
				delete(fields, "apiKeyEnv")
			}
			_, settings.deepSeek.customWindow = fields["defaultContextWindow"]
			settings.deepSeek.options, err = discovery.ParseOfficial(fields)
			if err != nil {
				return sdkRuntimeConfig{}, invalid
			}
		}
	}
	if !settings.skills.Valid() {
		return sdkRuntimeConfig{}, invalid
	}
	opts := &settings.childOptions
	if !settings.projection.complete(insertedPlugins) {
		return sdkRuntimeConfig{}, invalid
	}
	opts.spawn, opts.fork = insertedPlugins["tool-subagent"], insertedPlugins["tool-subagent-fork"]
	settings.subagents = opts.spawn || opts.fork || settings.workflow.Installed
	if settings.workflow.Enabled && !settings.workflow.Installed || settings.workflow.Installed && !settings.program.Runtime {
		return sdkRuntimeConfig{}, invalid
	}
	if (opts.spawn || settings.workflow.Installed) != insertedPlugins["subagent-spawn-in-process"] || opts.fork != insertedPlugins["subagent-fork-in-process"] ||
		settings.subagents != insertedPlugins["subagent"] || !settings.subagents && opts.control {
		return sdkRuntimeConfig{}, invalid
	}
	if opts.team != nil {
		if !settings.subagents {
			return sdkRuntimeConfig{}, invalid
		}
		opts.team.tools = insertedPlugins["tool-agent-team"]
	} else if insertedPlugins["tool-agent-team"] {
		return sdkRuntimeConfig{}, invalid
	}
	settings.delivery.Disable("terminal-bash", !active["terminal-bash"] && !active["terminal-pwsh"])
	settings.delivery.Disable("tool-bash-persistent", !active["persistent-bash"])
	settings.delivery.Disable("tool-pwsh-persistent", !active["persistent-pwsh"])
	settings.commands.DisabledPersistent = !active["persistent-bash"] && !active["persistent-pwsh"]
	if active["persistent-bash"] && active["persistent-pwsh"] {
		return sdkRuntimeConfig{}, invalid
	}
	if !settings.commands.DisabledPersistent {
		id := "persistent-bash"
		if active["persistent-pwsh"] {
			id = "persistent-pwsh"
		}
		settings.bash = tools[id].withDefaults()
		settings.bash.terminal.unavailable = true
		for _, row := range []string{"terminal-bash", "terminal-pwsh"} {
			backend := terminals[row]
			if active[row] && backend.backendType == settings.bash.backendType && backend.power == settings.bash.power {
				settings.bash.terminal = backend
			}
		}
	}

	if settings.commands.Wait > settings.commands.MaxWait {
		return sdkRuntimeConfig{}, invalid
	}
	if settings.commands.Independent && (!settings.commands.DisabledPersistent || !settings.commands.Env || !settings.commands.Local || settings.commands.Power != (insertedPlugins["pwsh-local"] || insertedPlugins["pwsh-sandbox"])) {
		return sdkRuntimeConfig{}, invalid
	}
	settings.askUser = !settings.desktop.disabled["tool-ask-user"] && (start.Runtime == "sdk" || insertedPlugins["user-questions"] && insertedPlugins["tool-ask-user"])
	settings.feedback = insertedPlugins["commands"] && insertedPlugins["command-feedback"]
	settings.exportCommand = insertedPlugins["commands"] && insertedPlugins["session-log-export"]
	settings.compactCommand = insertedPlugins["commands"] && insertedPlugins["command-compact"]
	settings.permissionQuery = insertedPlugins["commands"] && settings.permissions.presets != nil
	settings.goals.query = insertedPlugins["commands"] && insertedPlugins["goal"] && insertedPlugins["command-goal"]
	settings.goals.driver = insertedPlugins["goal"] && insertedPlugins["goal-round-driver"]
	settings.goals.tools = insertedPlugins["goal"] && insertedPlugins["tool-goal"]
	if settings.permissions.presets != nil {
		if !insertedPlugins["bash-sandbox"] && !insertedPlugins["pwsh-sandbox"] || insertedPlugins["bash-local"] || insertedPlugins["pwsh-local"] || !insertedPlugins["approval"] {
			return sdkRuntimeConfig{}, invalid
		}
		if settings.permissions.defaultPreset == "" {
			settings.permissions.defaultPreset = settings.permissions.current("", settings.permissions.defaults(settings.approval.policy))
		}
		if _, ok := settings.permissions.presets[settings.permissions.defaultPreset]; !ok {
			return sdkRuntimeConfig{}, invalid
		}
	}
	settings.approval.bashLocal = settings.approval.bashLocal || insertedPlugins["bash-sandbox"] || insertedPlugins["pwsh-sandbox"]
	settings.plan.command = settings.plan.section != "" && insertedPlugins["commands"]
	settings.plan.questions = insertedPlugins["user-questions"]
	if !settings.program.Valid() {
		return sdkRuntimeConfig{}, invalid
	}
	cfg, err := fileTools.resolve()
	if err != nil {
		return sdkRuntimeConfig{}, err
	}
	settings.fileConfig = cfg
	if fileTools.disabled {
		settings.delivery.Disable("tool-fs", true)
	}
	return settings, nil
}

func catalogInteger(raw any) (int64, bool) {
	return catalogIntegerWithZero(raw, false)
}

func catalogIntegerWithZero(raw any, allowZero bool) (int64, bool) {
	var value float64
	switch number := raw.(type) {
	case int:
		value = float64(number)
	case int64:
		value = float64(number)
	case uint64:
		value = float64(number)
	case float64:
		value = number
	default:
		return 0, false
	}
	if allowZero && value == 0 {
		return 0, true
	}
	if !sdkPositiveInteger(value) {
		return 0, false
	}
	return int64(value), true
}

func (r *sdkRuntime) imagePolicy(model string) *harness.RequestImagePolicy {
	if r.provider == account.ProviderName {
		return accountImages(r.accountModels.Find(model))
	}
	return r.apiImages(model)
}
func (r *sdkRuntime) apiImages(model string) *harness.RequestImagePolicy {
	if r.deepSeek.options.Explicit || r.official != nil && r.official.Listed() {
		return accountImages(r.officialModels.Find(model))
	}
	if harness.SDKAcceptsImages(model, os.Getenv("DSH_VISION_MODELS")) {
		return &harness.RequestImagePolicy{}
	}
	return nil
}
