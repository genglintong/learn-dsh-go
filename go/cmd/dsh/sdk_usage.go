package main

import (
	"encoding/json"
	"os"

	"dsh-lesson/harness"
)

type sdkClosedTurnUsage struct {
	Turn       int                     `json:"turn"`
	TokenUsage *harness.TurnTokenUsage `json:"tokenUsage,omitempty"`
}

func readSDKUsageRows(session string) ([]sdkEventRow, error) {
	store := harness.Journal{Root: os.Getenv("DSH_STORE")}
	sdkStoreFallback(&store)
	if store.Root == "" {
		return nil, harness.Code("store_disabled")
	}
	if !validSDKSession(session) {
		return nil, harness.Code("invalid_session")
	}
	return readSDKTimelineSnapshot(store.Root, session)
}

func sdkSessionUsage(session string) (harness.SessionTokenUsage, error) {
	rows, err := readSDKUsageRows(session)
	if err != nil {
		return harness.SessionTokenUsage{}, err
	}
	var projection harness.SessionUsageProjection
	for _, row := range rows {
		for _, event := range row.events() {
			if err := projection.Apply(harness.TurnUsageEvent{Type: event.Type, Data: event.Data}); err != nil {
				return harness.SessionTokenUsage{}, err
			}
		}
	}
	return projection.Totals(), nil
}

func sdkSessionPressure(session string) (sdkContextPressureView, error) {
	rows, err := readSDKUsageRows(session)
	if err != nil {
		return sdkContextPressureView{}, err
	}
	var projection sdkContextPressureProjection
	for _, row := range rows {
		for _, event := range row.events() {
			if err := projection.apply(event); err != nil {
				return sdkContextPressureView{}, err
			}
		}
	}
	return projection.view()
}

func sdkSessionBreakdown(session string) (sdkContextBreakdownView, error) {
	rows, err := readSDKUsageRows(session)
	if err != nil {
		return sdkContextBreakdownView{}, err
	}
	var projection sdkContextBreakdownProjection
	for _, row := range rows {
		for _, event := range row.events() {
			if err := projection.apply(event); err != nil {
				return sdkContextBreakdownView{}, err
			}
		}
	}
	return projection.view(), nil
}

func sdkTurnUsage(session string) ([]sdkClosedTurnUsage, error) {
	rows, err := readSDKUsageRows(session)
	if err != nil {
		return nil, err
	}
	result := make([]sdkClosedTurnUsage, 0)
	var turn int
	var events []harness.TurnUsageEvent
	for _, row := range rows {
		for _, event := range row.events() {
			if turn == 0 && event.Type == "turn/start" {
				turn = eventTurnNumber(event)
			}
			if turn == 0 {
				continue
			}
			events = append(events, harness.TurnUsageEvent{Type: event.Type, Data: event.Data})
			if event.Type == "turn/end" {
				if eventTurnNumber(event) == turn {
					result = append(result, sdkClosedTurnUsage{Turn: turn, TokenUsage: harness.DeriveTurnTokenUsage(events)})
				}
				turn, events = 0, events[:0]
			}
		}
	}
	return result, nil
}

func eventTurnNumber(event sdkEvent) int {
	var data struct {
		Turn int `json:"turn"`
	}
	if json.Unmarshal(event.Data, &data) != nil || data.Turn < 1 {
		return 0
	}
	return data.Turn
}
