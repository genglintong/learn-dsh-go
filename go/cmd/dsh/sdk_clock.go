package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"dsh-lesson/internal/wiretext"
)

const clockKind = "time-context"

// lastMessage also includes assistant and tool results. turnSample is
// deliberately narrower and resets whenever a new turn starts.
type sdkClock struct {
	lastMessage, lastSample, turnSample int64
	zones                               []string
}

func (c *sdkClock) observe(event sdkEvent) {
	switch event.Type {
	case "turn/start":
		c.turnSample = 0
		c.zones = nil
	case "turn/end":
		c.turnSample = 0
	case "assistant/message", "tool/result":
		c.lastMessage = event.Time
	case "user/message":
		c.lastMessage = event.Time
		var msg struct {
			Source map[string]any `json:"source"`
		}
		if json.Unmarshal(event.Data, &msg) != nil {
			return
		}
		if msg.Source["kind"] == clockKind {
			c.lastSample, c.turnSample = event.Time, event.Time
		}
		c.zones = reportZone(c.zones, msg.Source)
	}
}
func reportZone(zones []string, source map[string]any) []string {
	if zone, ok := source["clientTimeZone"].(string); ok && source["kind"] == "user" && zone != "" && !slices.Contains(zones, zone) {
		return append(zones, zone)
	}
	return zones
}

func elapsedTime(now, prev int64) string {
	if prev == 0 {
		return "unavailable"
	}
	sec := max(int64(0), now-prev) / 1000
	parts := []string{}
	for i, unit := range []int64{86400, 3600, 60} {
		if n := sec / unit; n != 0 {
			parts = append(parts, fmt.Sprintf("%d%c", n, "dhm"[i]))
		}
		sec %= unit
	}
	return strings.Join(append(parts, fmt.Sprintf("%ds", sec)), " ")
}

func (c sdkClock) sample(opts sdkDesktopSettings, now time.Time, at sdkStepBoundary, messages []sdkUserMessage) (sdkUserMessage, error) {
	ms := now.UnixMilli()
	if !opts.clock || c.lastSample != 0 && ms >= c.lastSample && ms-c.lastSample < opts.refresh {
		return sdkUserMessage{}, nil
	}
	zones := slices.Clone(c.zones)
	for _, m := range messages {
		zones = reportZone(zones, m.Source)
	}
	slices.Sort(zones)
	selected := opts.zone
	if selected == "" {
		selected = "UTC"
	}
	label := "unavailable"
	advice := "Ask the user to clarify otherwise-unqualified dates and times."
	if len(zones) == 1 {
		selected, label = zones[0], zones[0]
		advice = "Interpret otherwise-unqualified dates and times in this zone."
	} else if len(zones) > 1 {
		label = "mixed " + wiretext.JSON(zones)
	}
	loc, err := time.LoadLocation(selected)
	if err != nil {
		return sdkUserMessage{}, err
	}
	baseline, previous := "step context", c.turnSample
	if at.Step == 1 {
		baseline, previous = "model-visible message", c.lastMessage
	}
	body := fmt.Sprintf("Time sampled while preparing turn %d, step %d: %s[%s]\nBrowser time zone for this request: %s. %s\nElapsed since the preceding %s: %s.", at.Turn, at.Step, now.In(loc).Format("2006-01-02T15:04:05-07:00"), selected, label, advice, baseline, elapsedTime(ms, previous))
	msg, err := directoryMessage(clockKind, "<system-reminder>\n"+body+"\n</system-reminder>")
	msg.Source["form"] = "snapshot"
	msg.Source["sections"] = []map[string]string{{"name": clockKind, "text": body}}
	return msg, err
}
func validClockMessage(m sdkUserMessage, text string) bool {
	sections, ok := m.Source["sections"].([]any)
	if !ok || len(sections) != 1 || m.Source["form"] != "snapshot" || len(m.Content) != 1 {
		return false
	}
	row, ok := sections[0].(map[string]any)
	value, valid := row["text"].(string)
	return ok && valid && len(row) == 2 && row["name"] == clockKind && value != "" && text == "<system-reminder>\n"+value+"\n</system-reminder>"
}
