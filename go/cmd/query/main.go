// Command query is a local adapter for the session query service. It never
// infers a home directory and has no network or model integration.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"dsh-lesson/internal/sessionquery"
)

func main() {
	var cfg sessionquery.Config
	demo := flag.Bool("demo", false, "open a synthetic in-memory fixture only")
	flag.StringVar(&cfg.Root, "root", "", "explicit V4 sessions directory")
	flag.StringVar(&cfg.Index, "index", ":memory:", "private derived FTS database")
	flag.StringVar(&cfg.OpenAt, "open-at", "first-search", "startup, first-search or never")
	flag.StringVar(&cfg.Compression, "compression", "none", "none or zstd")
	flag.IntVar(&cfg.Snippet, "snippet", 240, "maximum code points")
	flag.IntVar(&cfg.DefaultLimit, "default-limit", 20, "default page size")
	flag.IntVar(&cfg.MaxLimit, "max-limit", 100, "maximum page size")
	flag.IntVar(&cfg.Window, "window", 50, "maximum neighboring events on each side")
	flag.Parse()
	if flag.NArg() != 0 || *demo && flag.NFlag() != 1 || !*demo && cfg.Root == "" || cfg.Snippet < 1 || cfg.Window < 1 || cfg.DefaultLimit <= 0 || cfg.MaxLimit <= 0 {
		fmt.Fprintln(os.Stderr, "SESSION_QUERY_INVALID_CONFIG")
		os.Exit(2)
	}
	ctx := context.Background()
	svc, err := sessionquery.New(ctx, cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, code(err))
		os.Exit(2)
	}
	defer svc.Close()
	if *demo {
		if _, err := svc.Query(ctx, "publishLive", demoSource()); err != nil {
			fmt.Fprintln(os.Stderr, code(err))
			return
		}
	}
	lines := bufio.NewScanner(os.Stdin)
	lines.Buffer(nil, 16<<20)
	out := json.NewEncoder(os.Stdout)
	for lines.Scan() {
		var req struct {
			Method string
			Params sessionquery.Object
		}
		decoder := json.NewDecoder(bytes.NewReader(lines.Bytes()))
		decoder.UseNumber()
		if !json.Valid(lines.Bytes()) || decoder.Decode(&req) != nil {
			out.Encode(map[string]string{"error": "SESSION_QUERY_INVALID_FILTER"})
			continue
		}
		result, err := svc.Query(ctx, req.Method, req.Params)
		if err != nil {
			out.Encode(map[string]string{"error": code(err)})
		} else if out.Encode(map[string]json.RawMessage{"result": result}) != nil {
			return
		}
	}
}
func code(err error) string {
	var known sessionquery.Failure
	if errors.As(err, &known) {
		return known.Error()
	}
	return "SESSION_QUERY_PERSISTENCE_FAILED"
}
