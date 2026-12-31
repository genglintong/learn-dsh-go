package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"dsh-lesson/harness"
)

func main() { os.Exit(cli(os.Args[1:])) }

func cli(args []string) int {
	rpc := len(args) == 1 && args[0] == "rpc"
	sdk := len(args) == 2 && args[0] == "--profile" && args[1] == "sdk-minimal"
	command := len(args) == 2 && (args[0] == "run" || args[0] == "replay" || args[0] == "attempts")
	if !rpc && !sdk && !command {
		fmt.Fprintln(os.Stderr, "usage: dsh run <prompt> | replay <session> | attempts <session> | rpc | --profile sdk-minimal")
		return 2
	}
	app, err := boot(sdk)
	if err != nil {
		return fail(err)
	}
	if sdk {
		if app.Journal.Root == "" {
			store, err := os.MkdirTemp("", "dsh-sdk-store-")
			if err != nil {
				return fail(harness.Code("session_io"))
			}
			defer os.RemoveAll(store)
			app.Journal.Root = store
		}
		if err := serveSDK(context.Background(), os.Stdin, os.Stdout, app); err != nil {
			return fail(err)
		}
		return 0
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
		output, err = app.Run(context.Background(), args[1], "")
	case "replay":
		output, err = app.Replay(args[1])
	case "attempts":
		output, err = app.Attempts(args[1])
	}
	if err != nil {
		return fail(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(output); err != nil {
		return 1
	}
	return 0
}

func boot(sdk bool) (harness.App, error) {
	rounds, err := harness.MaxRounds(os.Getenv("DSH_MAX_ROUNDS"))
	if err != nil {
		return harness.App{}, err
	}
	extensions, err := harness.ConfiguredTools(os.Getenv("DSH_EXTENSIONS"))
	if err != nil {
		return harness.App{}, err
	}
	registry, err := harness.NewRegistry(os.Getenv("DSH_PROFILE"), extensions...)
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
	case "deepseek":
		model, err = harness.NewDeepSeek(os.Getenv("DSH_BASE_URL"), os.Getenv("DSH_MODEL"), os.Getenv("DEEPSEEK_API_KEY"))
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
		Model: model, Registry: registry, Rounds: rounds, Audit: audit == "1",
		Journal: sessionStore, Session: session,
	}, nil
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, err)
	return 1
}
