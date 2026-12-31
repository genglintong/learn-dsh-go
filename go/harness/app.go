package harness

import (
	"context"
	"strings"
)

type App struct {
	Model    Model
	Registry Registry
	Journal  Journal
	Session  string
	Rounds   int
	Audit    bool
}

func (app App) Run(ctx context.Context, prompt, session string) (Result, error) {
	return app.RunObserved(ctx, prompt, session, nil)
}

func (app App) RunObserved(ctx context.Context, prompt, session string, observe Observer) (Result, error) {
	if app.Audit && app.Journal.Root == "" {
		return Result{}, Code("invalid_config")
	}
	if session == "" {
		session = app.Session
	}
	if !sessionID.MatchString(session) {
		return Result{}, Code("invalid_session")
	}
	if strings.TrimSpace(prompt) == "" {
		return Result{}, Code("invalid_prompt")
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
	var writer *attemptWriter
	if app.Audit {
		var err error
		writer, err = app.Journal.startAttempt(session)
		if err != nil {
			return Result{}, err
		}
		defer writer.file.Close()
		client := observe
		observe = func(event Event) error {
			if err := writer.append(AttemptEvent{Type: event.Type, Round: event.Round, Code: event.Code}); err != nil {
				return err
			}
			if client != nil {
				return client(event)
			}
			return nil
		}
	}

	draft, err := runObserved(ctx, app.Model, app.Registry, history, prompt, app.Rounds, observe)
	if err == nil && app.Journal.Root != "" {
		record := Record{Version: 1, Revision: len(records) + 1, Text: draft.Text, Events: draft.Events, Messages: draft.Messages}
		if writer != nil {
			record.AttemptID = writer.id
		}
		err = app.Journal.Commit(session, record)
	}
	if err != nil {
		if writer != nil && err != Code("audit_io") {
			code := Code("internal_error")
			if stable, ok := err.(Code); ok {
				code = stable
			}
			if auditErr := writer.append(AttemptEvent{Type: "attempt.failed", Code: code}); auditErr != nil {
				return Result{}, auditErr
			}
		}
		return Result{}, err
	}
	return draft.Result, nil
}

func (app App) Replay(session string) ([]Record, error) {
	if app.Journal.Root == "" {
		return nil, Code("store_disabled")
	}
	return app.Journal.Load(session)
}

func (app App) Attempts(session string) ([]Attempt, error) {
	records, err := app.Replay(session)
	if err != nil {
		return nil, err
	}
	return app.Journal.inspectAttempts(session, records)
}
