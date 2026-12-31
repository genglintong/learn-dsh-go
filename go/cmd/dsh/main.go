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
	if len(args) != 2 || (args[0] != "run" && args[0] != "replay") {
		fmt.Fprintln(os.Stderr, "usage: dsh run <prompt> | replay <session>")
		return 2
	}
	app, err := boot()
	if err != nil {
		return fail(err)
	}
	var output any
	switch args[0] {
	case "run":
		output, err = app.Run(context.Background(), args[1], "")
	case "replay":
		output, err = app.Replay(args[1])
	}
	if err != nil {
		return fail(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(output); err != nil {
		return 1
	}
	return 0
}

func boot() (harness.App, error) {
	rounds, err := harness.MaxRounds(os.Getenv("DSH_MAX_ROUNDS"))
	if err != nil {
		return harness.App{}, err
	}
	registry, err := harness.NewRegistry(os.Getenv("DSH_PROFILE"))
	if err != nil {
		return harness.App{}, err
	}
	session := os.Getenv("DSH_SESSION")
	if session == "" {
		session = "demo"
	}
	return harness.App{
		Model: harness.Scripted{}, Registry: registry, Rounds: rounds,
		Journal: harness.Journal{Root: os.Getenv("DSH_STORE")}, Session: session,
	}, nil
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, err)
	return 1
}
