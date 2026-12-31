package main

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
)

// Resolve every code link from the files already loaded for this edition.
// A changed anchor fails the lab's tests instead of drifting to a nearby line.
func (c *catalog) run(ctx context.Context, q url.Values) (replay, error) {
	demo, err := c.play(ctx, q)
	if err != nil {
		return replay{}, err
	}
	for i := range demo.Events {
		p := &demo.Events[i]
		if p.Symbol == "" {
			c.linkEvent(demo.Sample, p)
		}
		src, ok := c.Sources[p.File]
		idx := bytes.Index(src, []byte(p.anchor))
		if !ok || p.anchor == "" || idx < 0 || p.Original == "" {
			return replay{}, fmt.Errorf("missing source for %s step %d (%s, %s %q)", demo.Sample, i+1, p.Symbol, p.File, p.anchor)
		}
		p.Line = 1 + bytes.Count(src[:idx], []byte{'\n'})
	}
	return demo, nil
}

// Original symbols come from the matching chapter's pinned links. An
// analogy is a place to compare semantics, not a claim of wire equivalence.
func (c *catalog) linkEvent(sample string, p *point) {
	const (
		runtime = "/go/harness/runtime.go"
		tools   = "/go/harness/tools.go"
		batch   = "/go/harness/tool_batch.go"
		gate    = "/go/learn/13_gate.go"
		work    = "/go/harness/workbench.go"
		fork    = "/go/harness/fork.go"
	)
	link := func(chapter int, symbol, file, anchor string) {
		doc := c.Chapters[chapter]
		p.Chapter, p.Symbol, p.Original = doc.URL, symbol, doc.Original[symbol]
		p.File, p.anchor = file, anchor
	}
	switch p.Type {
	case "turn.started":
		link(4, "turn", runtime, `Type: "turn.started"`)
	case "model.request":
		link(1, "llm.stream", runtime, "complete(ctx, messages, definitions)")
		if p.Round > 1 {
			link(8, "boundaryMessages", runtime, `Type: "model.request"`)
		}
		if sample == "repair" || sample == "gate" {
			link(4, "assistant/message", work, "func repairStep(")
			if p.Round == 2 {
				link(17, "applyEditTool", work, `case "inspect":`)
			}
			if p.Round == 3 {
				link(14, "parseReadArgs", work, `case "patch":`)
			}
			if p.Round == 4 {
				link(17, "result.concluded", work, `case "verify":`)
			}
		}
	case "tool.request":
		link(12, "sourceEventSeqs", runtime, `Type: "tool.request"`)
		switch sample {
		case "batch":
			link(12, "fillPool", batch, "active < limit")
		case "gate":
			link(13, "checkGuards", gate, `call.Function.Name == "read"`)
			if p.Tool == "edit" {
				link(13, "serviceAsk", gate, "allow(ctx, name)")
			}
		case "repair":
			link(14, "parseReadArgs", work, "func (w *Workbench) read(")
			if p.Tool == "edit" {
				link(14, "applyLiteralEdit", work, "count := strings.Count")
			}
		}
	case "tool.result":
		link(8, "tool/result", runtime, `Type: "tool.result"`)
		switch {
		case p.Code == "approval_denied":
			link(13, "tools/pre-execute", gate, `Text: "approval_denied"`)
		case p.Code == "tool_denied":
			link(5, "dispatchedDefinition", tools, `failedTool("tool_denied")`)
		case p.Code == "invalid_arguments":
			link(3, "createExecution", tools, "math.Trunc(n) != n")
		case sample == "batch":
			link(12, "commitReady", batch, "settle(calls[committed]")
		case p.Tool == "catalog_status":
			link(3, "dispatchToolBody", tools, `return "catalog:ok"`)
		case p.Tool == "catalog_total":
			link(3, "dispatchToolBody", tools, `fmt.Sprintf("total:%d"`)
		case p.Tool == "read":
			link(14, "formatReadOutput", work, "func (w *Workbench) read(")
		case p.Tool == "edit":
			link(14, "formatEditOutput", work, "func (w *Workbench) edit(")
		}
	case "turn.completed":
		link(10, "turn/end", runtime, `Type: "turn.completed"`)
	case "return.error":
		link(10, "turn/end", runtime, "if round == maxRounds")
	case "turn/start", "step/start":
		link(4, "turn", fork, `case "`+p.Type+`":`)
	case "assistant/message":
		link(18, "pendingCalls", fork, "t.order = append")
	case "tool/call":
		link(18, "callSeq", fork, "c.started = &seq")
	case "tool/result":
		link(18, "surfaceOp", fork, "delete(t.pending")
		if p.Synthetic {
			link(18, "results", fork, `push("tool/result"`)
		}
	case "session/end-seed":
		link(18, "buildForkSeed", fork, `push("session/end-seed"`)
	case "step/end", "turn/end":
		link(18, "closers", fork, `case "`+p.Type+`":`)
		if p.Synthetic {
			link(18, "closers", fork, `push("`+p.Type+`"`)
		}
	}
}
