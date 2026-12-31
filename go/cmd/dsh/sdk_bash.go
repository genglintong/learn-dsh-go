package main

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"dsh-lesson/harness"
	"dsh-lesson/internal/pwsh"
)

const sdkBashDescription = `Run commands in a bash shell
* When invoking this tool, the contents of the "command" parameter does NOT need to be XML-escaped.
* Network access depends on the task environment. Prefer configured mirrors/proxies when they are available.
* State is persistent across command calls and discussions with the user.
* To inspect a particular line range of a file, e.g. lines 10-25, try 'sed -n 10,25p /path/to/the/file'.
* Please avoid commands that may produce a very large amount of output.
* Please run long lived commands in the background, e.g. 'sleep 10 &' or start a server in the background.`

const sdkBashPluginDescription = "Run commands in a persistent bash shell. State, including the current directory and exported environment variables, persists across calls for this agent."

type sdkBashConfig struct {
	power       bool
	timeoutMs   int64
	outputChars int
	description string
	backendType string
	terminal    sdkBashTerminalConfig
}

func (config *sdkBashConfig) patch(values map[string]any) error {
	// The profile adds its own description. A plugin config patch replaces that bundle config.
	*config = sdkBashConfig{description: sdkBashPluginDescription, terminal: config.terminal, power: config.power}
	if config.power {
		config.description = pwsh.Configured
	}
	invalid := harness.Code("invalid_config")
	for key, value := range values {
		switch key {
		case "backendType":
			name, ok := value.(string)
			if !ok || strings.TrimSpace(name) == "" {
				return invalid
			}
			config.backendType = name
		case "timeoutMs":
			ms, ok := catalogInteger(value)
			if !ok || ms > 1<<31-1 {
				return invalid
			}
			config.timeoutMs = ms
		case "maxOutputChars":
			chars, ok := catalogInteger(value)
			if !ok || chars > int64((int(^uint(0)>>1)-1024)/4) {
				return invalid
			}
			config.outputChars = int(chars)
		case "description":
			description, ok := value.(string)
			if !ok || strings.TrimSpace(description) == "" {
				return invalid
			}
			config.description = description
		default:
			return invalid
		}
	}
	return nil
}

func (config sdkBashConfig) withDefaults() sdkBashConfig {
	if config.timeoutMs == 0 {
		config.timeoutMs = 300_000
	}
	if config.outputChars == 0 {
		config.outputChars = 16_000
	}
	if config.description == "" {
		if config.power {
			config.description = pwsh.Profile
		} else {
			config.description = sdkBashDescription
		}
	}
	if config.backendType == "" {
		config.backendType = "shell"
	}
	if config.terminal.shellPath == "" {
		config.terminal = defaultSDKTerminalConfig()
		if config.power {
			config.terminal.setPower()
		}
	}
	return config
}

type sdkBashTerminalConfig struct {
	owner             string
	power             bool
	backendType       string
	shellPath         string
	shellArgs         []string
	rows, cols        int
	lines, bytes      int
	readBytes         int
	idleSilenceMs     int64
	pollIntervalMs    int64
	handoffGraceMs    int64
	promptTailGraceMs int64
	timeoutMs         int64
	disposeGraceMs    int64
	unavailable       bool
}

func defaultSDKTerminalConfig() sdkBashTerminalConfig {
	return sdkBashTerminalConfig{backendType: "shell", shellPath: "/bin/bash", shellArgs: []string{"--noprofile", "--norc", "-i"},
		rows: 40, cols: 160, lines: 10_000, bytes: 4 * 1024 * 1024, readBytes: 256 * 1024,
		idleSilenceMs: 3_000, pollIntervalMs: 50, handoffGraceMs: 500, timeoutMs: 300_000, disposeGraceMs: 3_000}
}

func (c sdkBashTerminalConfig) nativePrompt() bool {
	return runtime.GOOS != "windows" && filepath.Base(c.shellPath) == "pwsh"
}

func (c *sdkBashTerminalConfig) setPower() {
	c.power = true
	c.shellPath = pwsh.Resolve("")
	c.shellArgs = []string{"-NoLogo", "-NoProfile"}
}
func sdkTerminalPatch(values map[string]any) sdkBashTerminalConfig {
	config := defaultSDKTerminalConfig()
	if values["shellDialect"] == "pwsh" {
		config.setPower()
	}
	config.timeoutMs = 30_000 // A plugin patch replaces the profile's terminal timeout.
	for key, value := range values {
		switch key {
		case "backendType":
			name, ok := value.(string)
			config.unavailable = config.unavailable || !ok || name == ""
			config.backendType = name
		case "shellDialect":
			config.unavailable = config.unavailable || value != "bash" && value != "pwsh"
		case "shellPath":
			path, ok := value.(string)
			config.unavailable = config.unavailable || !ok
			if path != "" {
				config.shellPath = path
			}
		case "shellArgs":
			args, ok := value.([]any)
			config.unavailable = config.unavailable || !ok
			if len(args) > 0 {
				config.shellArgs = make([]string, len(args))
				for index, arg := range args {
					config.shellArgs[index], ok = arg.(string)
					config.unavailable = config.unavailable || !ok
				}
			}
		case "idleSilenceMs", "pollIntervalMs", "handoffGraceMs", "promptTailGraceMs", "exactProbeAfterMs", "timeoutMs", "disposeGraceMs":
			number, ok := catalogIntegerWithZero(value, key == "promptTailGraceMs")
			config.unavailable = config.unavailable || !ok || number > 1<<31-1
			switch key {
			case "idleSilenceMs":
				config.idleSilenceMs = number
			case "pollIntervalMs":
				config.pollIntervalMs = number
			case "handoffGraceMs":
				config.handoffGraceMs = number
			case "promptTailGraceMs":
				config.promptTailGraceMs = number
			case "timeoutMs":
				config.timeoutMs = number
			case "disposeGraceMs":
				config.disposeGraceMs = number
			}
		case "rows", "cols", "scrollbackLines", "scrollbackMaxBytes", "maxReadBytes":
			number, ok := catalogInteger(value)
			config.unavailable = config.unavailable || !ok || number > int64(^uint(0)>>1)
			switch key {
			case "rows":
				config.rows = int(number)
			case "cols":
				config.cols = int(number)
			case "scrollbackLines":
				config.lines = int(number)
			case "scrollbackMaxBytes":
				config.bytes = int(number)
			case "maxReadBytes":
				config.readBytes = int(number)
			}
		}
	}
	config.unavailable = config.unavailable || config.readBytes > config.bytes
	config.unavailable = config.unavailable || config.handoffGraceMs < config.pollIntervalMs ||
		(config.promptTailGraceMs != 0 && config.promptTailGraceMs < config.pollIntervalMs)
	return config
}

func (s *sdkSession) bashTool() harness.Tool {
	config := s.runtime.bashConfig
	config.terminal.owner = s.id
	name, parameter := "bash", "The bash command to run. Relative path is preferred in the command."
	if config.power {
		name, parameter = "pwsh", "The PowerShell command to run. Relative path is preferred in the command."
	}
	return harness.Tool{
		Definition: harness.ToolDefinition{Type: "function", Function: harness.ToolSchema{
			Name: name, Description: config.description, Parameters: map[string]any{
				"type": "object", "required": []string{"command"}, "properties": map[string]any{
					"command": map[string]string{"type": "string", "description": parameter},
				},
			},
		}},
		RunContent: func(ctx context.Context, args map[string]any) harness.ToolOutput {
			invalid := func(detail string) harness.ToolOutput {
				return harness.ToolOutput{Text: "Error: invalid arguments: " + detail, Code: "INVALID_ARGS",
					ErrorName: "ToolArgsError", OmitErrorReason: true}
			}
			if _, present := args["command"]; !present {
				return invalid(`missing required property "command"`)
			}
			command, ok := args["command"].(string)
			if !ok {
				return invalid(`"command" must be a string`)
			}
			if strings.TrimFunc(command, func(r rune) bool { return r != 0x85 && unicode.IsSpace(r) || r == 0xfeff }) == "" ||
				strings.ContainsRune(command, 0) {
				return invalid("command must be a non-empty string")
			}
			return s.bash.run(ctx, config, command, s.runtime.permissions.additionalRoots, func() (cwd, mode string) {
				s.mu.Lock()
				defer s.mu.Unlock()
				s.bash.beginOpening()
				mode = s.permissions.effective(s.runtime.permissions.defaults(s.runtime.approval.policy)).sandbox
				return s.directory.current, mode
			})
		},
	}
}
