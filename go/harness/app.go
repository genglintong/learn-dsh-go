package harness

import "context"

type App struct {
	Model    Model
	Registry Registry
	Journal  Journal
	Session  string
	Rounds   int
}

func (app App) Run(ctx context.Context, prompt, session string) (Result, error) {
	if session == "" {
		session = app.Session
	}
	if !sessionID.MatchString(session) {
		return Result{}, Code("invalid_session")
	}
	var history []Message
	var records []Record
	if app.Journal.Root != "" {
		var err error
		records, err = app.Journal.Load(session)
		if err != nil {
			return Result{}, err
		}
		for _, record := range records {
			history = append(history, record.Messages...)
		}
	}
	draft, err := Run(ctx, app.Model, app.Registry, history, prompt, app.Rounds)
	if err != nil {
		return Result{}, err
	}
	if app.Journal.Root != "" {
		record := Record{Version: 1, Revision: len(records) + 1, Text: draft.Text, Events: draft.Events, Messages: draft.Messages}
		if err := app.Journal.Commit(session, record); err != nil {
			return Result{}, err
		}
	}
	return draft.Result, nil
}

func (app App) Replay(session string) ([]Record, error) {
	if app.Journal.Root == "" {
		return nil, Code("store_disabled")
	}
	return app.Journal.Load(session)
}
