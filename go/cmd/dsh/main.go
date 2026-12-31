package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/launcher"
	"dsh-lesson/profiles"
)

func main() { os.Exit(cli(os.Args[1:])) }

func cli(args []string) int {
	if launcher.Handles(args) {
		return launcher.Execute(args, sdkDSHHome(), os.Stdout, os.Stderr, func(start launcher.Start) int {
			if start.Runtime == "headless" {
				return runHeadless(start)
			}
			if len(start.Args) > 0 {
				return fail(harness.Code("invalid_config"))
			}
			return startSDK(start)
		})
	}
	if len(args) == 2 && args[0] == "delegate" {
		if profile := os.Getenv("DSH_PROFILE"); (profile != "" && profile != "default") || os.Getenv("DSH_EXTENSIONS") != "" || os.Getenv("DSH_STORE") != "" {
			return fail(harness.Code("invalid_config"))
		}
		app, err := boot(false)
		if err != nil {
			return fail(err)
		}
		lead := app.Model
		if _, ok := lead.(harness.Scripted); ok {
			lead = harness.ScriptedLead{}
		}
		return writeCLI(harness.Delegate(context.Background(), lead, app.Model, args[1], app.Rounds))
	}
	if len(args) > 0 && args[0] == "fork" {
		return writeCLI(forkNative(args[1:]))
	}
	if len(args) == 1 && args[0] == "fork-seed" {
		data, err := io.ReadAll(io.LimitReader(os.Stdin, (1<<20)+1))
		if err != nil || len(data) > 1<<20 {
			return fail(harness.Code("session_corrupt"))
		}
		return writeCLI(harness.BuildForkSeed(data))
	}
	rpc := len(args) == 1 && args[0] == "rpc"
	usage := len(args) == 2 && args[0] == "usage"
	usageProjection := len(args) == 3 && args[0] == "usage" && (args[1] == "--session" || args[1] == "--pressure" || args[1] == "--breakdown")
	command := len(args) == 2 && (args[0] == "run" || args[0] == "replay" || args[0] == "attempts" || usage)
	if !rpc && !command && !usageProjection {
		fmt.Fprintln(os.Stderr, "usage: dsh run <prompt> | replay <session> | attempts <session> | usage [--session|--pressure|--breakdown] <session> | rpc | delegate <prompt> | fork-seed | fork [--zstd] <parent> <child> [boundary] | --profile <sdk-minimal|sdk|acp|lesson-controller> [--patch <file>]")
		return 2
	}
	if usageProjection {
		switch args[1] {
		case "--pressure":
			return writeCLI(sdkSessionPressure(args[2]))
		case "--breakdown":
			return writeCLI(sdkSessionBreakdown(args[2]))
		default:
			return writeCLI(sdkSessionUsage(args[2]))
		}
	}
	if usage {
		return writeCLI(sdkTurnUsage(args[1]))
	}
	if args[0] != "run" && slices.Contains(strings.Split(os.Getenv("DSH_EXTENSIONS"), ","), "workbench") {
		return fail(harness.Code("invalid_config"))
	}
	app, err := boot(false)
	if err != nil {
		return fail(err)
	}
	if rpc {
		if err := serve(context.Background(), os.Stdin, os.Stdout, app); err != nil {
			return fail(err)
		}
		return 0
	}
	var output any
	switch args[0] {
	case "run":
		output, err = runCourse(context.Background(), app, args[1], "", nil)
	case "replay":
		output, err = app.Replay(args[1])
	case "attempts":
		output, err = app.Attempts(args[1])
	}
	return writeCLI(output, err)
}

func startSDK(start launcher.Start) int {
	if slices.Contains(strings.Split(os.Getenv("DSH_EXTENSIONS"), ","), "workbench") {
		return fail(harness.Code("invalid_config"))
	}
	base := ""
	if start.Runtime == "acp" || start.Runtime == "sdk" {
		if sdkDSHHome() == "" {
			home, err := os.UserHomeDir()
			if err != nil || os.Setenv("DSH_HOME", filepath.Join(home, ".dsh-lesson")) != nil {
				return fail(harness.Code("session_io"))
			}
		}
		base = profiles.Headless(runtime.GOOS)
	}
	app, err := boot(true)
	if err != nil {
		return fail(err)
	}
	config, err := loadSDKLayers(start, base)
	if err != nil {
		return fail(err)
	}
	config.controller = start.Runtime == "lesson-controller"
	if (config.controller || config.subagents) && (sdkDSHHome() == "" || os.Getenv("DSH_STORE") != "") {
		return fail(harness.Code("invalid_config"))
	}
	if app.Journal.Root == "" {
		store, err := os.MkdirTemp("", "dsh-sdk-store-")
		if err != nil {
			return fail(harness.Code("session_io"))
		}
		defer os.RemoveAll(store)
		app.Journal.Root = store
	}
	run := serveSDK
	if start.Runtime == "acp" {
		run = serveACP
	}
	if err := run(context.Background(), os.Stdin, os.Stdout, app, config); err != nil {
		return fail(err)
	}
	return 0
}

func writeCLI(output any, err error) int {
	if err != nil {
		return fail(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(output); err != nil {
		return 1
	}
	return 0
}

func runCourse(ctx context.Context, app harness.App, prompt, session string, observe harness.Observer) (harness.Result, error) {
	if session == "" {
		session = app.Session
	}
	if app.Journal.Root != "" && validSDKSession(session) && strings.TrimSpace(prompt) != "" {
		// Legacy writers may still race to commit a revision, while an SDK
		// session owns the entire write lifecycle until it closes.
		lock, err := acquireSDKLock(app.Journal.Root, session, false)
		if err != nil {
			return harness.Result{}, err
		}
		defer lock.Close()
	}
	return app.RunObserved(ctx, prompt, session, observe)
}

func boot(sdk bool) (harness.App, error) {
	rounds, err := harness.MaxRounds(os.Getenv("DSH_MAX_ROUNDS"))
	if err != nil {
		return harness.App{}, err
	}
	var toolParallelism int
	if sdk {
		toolParallelism, err = harness.SDKToolParallelism(os.Getenv("DSH_MAX_PARALLEL_TOOL_CALLS"))
		if err != nil {
			return harness.App{}, err
		}
	}
	extensions, err := harness.ConfiguredTools(os.Getenv("DSH_EXTENSIONS"))
	if err != nil {
		return harness.App{}, err
	}
	registryFactory := harness.NewRegistry
	if sdk {
		registryFactory = harness.NewSDKRegistry
	}
	registry, err := registryFactory(os.Getenv("DSH_PROFILE"), extensions...)
	if err != nil {
		return harness.App{}, err
	}
	session := os.Getenv("DSH_SESSION")
	if session == "" {
		session = "demo"
	}
	var model harness.Model = harness.Scripted{}
	provider := os.Getenv("DSH_PROVIDER")
	if sdk {
		provider = "" // The SDK initialize request selects its own route.
	}
	switch provider {
	case "", "scripted":
	case "deepseek", "chat-completions":
		factory := harness.NewDeepSeek
		if provider == "chat-completions" {
			factory = harness.NewChatCompletions
		}
		model, err = factory(os.Getenv("DSH_BASE_URL"), os.Getenv("DSH_MODEL"), os.Getenv("DEEPSEEK_API_KEY"))
		if err != nil {
			return harness.App{}, err
		}
	default:
		return harness.App{}, harness.Code("invalid_config")
	}
	sessionStore := harness.Journal{Root: os.Getenv("DSH_STORE")}
	if sdk {
		sdkStoreFallback(&sessionStore)
	}
	audit := os.Getenv("DSH_AUDIT")
	if (audit != "" && audit != "0" && audit != "1") || (audit == "1" && sessionStore.Root == "" && !sdk) {
		return harness.App{}, harness.Code("invalid_config")
	}
	return harness.App{
		Model: model, Registry: registry, Rounds: rounds, MaxParallelToolCalls: toolParallelism, Audit: audit == "1",
		Journal: sessionStore, Session: session,
	}, nil
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, err)
	return 1
}
