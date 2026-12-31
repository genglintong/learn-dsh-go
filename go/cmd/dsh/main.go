package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"dsh-lesson/harness"
)

func main() {
	os.Exit(cli(os.Args[1:]))
}

func cli(args []string) int {
	if len(args) != 2 || args[0] != "run" {
		fmt.Fprintln(os.Stderr, "usage: dsh run <prompt>")
		return 2
	}
	rounds, err := harness.MaxRounds(os.Getenv("DSH_MAX_ROUNDS"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	registry, err := harness.NewRegistry(os.Getenv("DSH_PROFILE"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	result, err := harness.Run(context.Background(), harness.Scripted{}, registry, args[1], rounds)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
		return 1
	}
	return 0
}
