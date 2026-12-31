package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"

	"dsh-lesson/harness"
	"dsh-lesson/learn"
)

// A replay is a view of this server's own synthetic run. It cannot receive
// user messages, model endpoints, paths, environment settings or commands.
type replay struct {
	Source string  `json:"source,omitempty"`
	Detail string  `json:"detail,omitempty"`
	Sample string  `json:"sample"`
	Input  string  `json:"input"`
	Events []point `json:"events"`
}
type point struct {
	Label    string `json:"label,omitempty"`
	Note     string `json:"note,omitempty"`
	Chapter  string `json:"chapter"`
	Original string `json:"original"`
	Symbol   string `json:"symbol"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	anchor   string
	harness.Event
	Roles     []string `json:"roles,omitempty"`
	Visible   []string `json:"visible,omitempty"`
	Synthetic bool     `json:"synthetic,omitempty"`
	Time      int      `json:"time,omitempty"`
}

func bounded(query url.Values, key string, initial, high int) (int, error) {
	if !query.Has(key) {
		return initial, nil
	}
	n, err := strconv.Atoi(query.Get(key))
	if err != nil || n < 0 || n > high {
		return 0, fmt.Errorf("bad %s", key)
	}
	return n, nil
}

func (c *catalog) play(ctx context.Context, q url.Values) (replay, error) {
	qty, err := bounded(q, "qty", 3, 101)
	if err != nil {
		return replay{}, err
	}
	demo := replay{Sample: q.Get("case"), Input: fmt.Sprintf("report %d", qty)}
	profile := ""
	rounds := 4
	var extra []harness.Tool
	switch demo.Sample {
	case "report":
	case "invalid":
		demo.Input = "report 0"
	case "denied":
		profile = "status-only"
	case "hello":
		demo.Input = "hello"
	case "loop":
		demo.Input = "loop"
		rounds = 2
	case "repair", "gate":
		demo.Input = "fix total"
		extra = harness.NewWorkbench().Tools()
	case "batch":
		return batchDemo(ctx)
	case "fork":
		cut, err := bounded(q, "cut", 4, 7)
		if err != nil {
			return replay{}, err
		}
		return c.forkDemo(cut)
	default:
		return c.example(ctx, q)
	}
	registry, err := harness.NewRegistry(profile, extra...)
	if err != nil {
		return replay{}, err
	}
	recorder := &learn.Recorder{Inner: harness.Scripted{}}
	app := harness.App{Model: recorder, Registry: registry, Rounds: rounds, Session: "demo"}
	observe := func(e harness.Event) error {
		demo.Events = append(demo.Events, point{Event: e})
		return nil
	}
	var result harness.Result
	if demo.Sample == "gate" {
		app.Registry, err = harness.NewSDKRegistry("", extra...)
		if err != nil {
			return replay{}, err
		}
		result, err = app.RunSDKObserved(ctx, demo.Input, "demo", harness.SDKTurn{
			BeforeTool: learn.EditGate(func(context.Context, string) bool { return false }),
			Observe:    func(e harness.Event, _ int) error { return observe(e) },
		})
	} else {
		result, err = app.RunObserved(ctx, demo.Input, "", observe)
	}
	if err == harness.Code("round_limit") {
		// An error return is displayed separately from numbered harness events.
		demo.Events = append(demo.Events, point{Event: harness.Event{Type: "return.error", Code: "round_limit"}})
	} else if err != nil {
		return replay{}, err
	}
	for i := range demo.Events {
		p := &demo.Events[i]
		switch p.Type {
		case "model.request":
			if p.Round <= len(recorder.Steps) {
				step := recorder.Steps[p.Round-1]
				p.Roles, p.Visible = step.Roles, step.Tools
			}
		case "turn.completed":
			p.Text = result.Text
		}
	}
	return demo, nil
}

func batchDemo(ctx context.Context) (replay, error) {
	demo := replay{Sample: "batch", Input: "lookup A B C"}
	startedC := make(chan struct{})
	result, err := learn.ReadBatch(ctx, func(ctx context.Context, id string) string {
		switch id {
		case "A":
			select {
			case <-startedC:
			case <-ctx.Done():
				return "blocked"
			}
		case "C":
			close(startedC)
		}
		return id
	})
	if err != nil {
		return replay{}, err
	}
	for _, e := range result.Events {
		if e.Type == "turn.completed" {
			e.Text = result.Text
		}
		demo.Events = append(demo.Events, point{Event: e})
	}
	return demo, nil
}

func (c *catalog) forkDemo(cut int) (replay, error) {
	demo := replay{Sample: "fork", Input: fmt.Sprintf("boundary = %d", cut)}
	var fixture struct {
		Events   json.RawMessage `json:"events"`
		Boundary int             `json:"boundary"`
	}
	if err := json.Unmarshal(c.Fixture, &fixture); err != nil {
		return replay{}, err
	}
	fixture.Boundary = cut
	input, err := json.Marshal(fixture)
	if err != nil {
		return replay{}, err
	}
	seed, err := harness.BuildForkSeed(input)
	if err != nil {
		return replay{}, err
	}
	// Decode both inherited wire values and typed Go closers through one view.
	type row struct {
		Type      string
		Seq, Time int
		Data      struct {
			CallID, Name string
			Message      struct{ ToolCallID string }
			Error        struct{ Code harness.Code }
			Reason       struct{ Kind string }
		}
	}
	data, err := json.Marshal(seed.Events)
	if err != nil {
		return replay{}, err
	}
	var rows []row
	if err = json.Unmarshal(data, &rows); err != nil {
		return replay{}, err
	}
	for _, r := range rows {
		e := harness.Event{Type: r.Type, Seq: r.Seq, CallID: r.Data.CallID, Tool: r.Data.Name, Code: r.Data.Error.Code, Text: r.Data.Reason.Kind}
		if e.CallID == "" {
			e.CallID = r.Data.Message.ToolCallID
		}
		demo.Events = append(demo.Events, point{Event: e, Synthetic: r.Seq >= seed.Inherited, Time: r.Time})
	}
	return demo, nil
}
