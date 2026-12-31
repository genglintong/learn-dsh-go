package schedule

import (
	"encoding/json"
	"slices"
	"time"
)

// Validate the wire shape before decoding to a struct. Go's JSON decoder
// ignores unknown keys and turns null into zero values, both invalid here.
func only(f Fields, allowed ...string) bool {
	if f == nil {
		return false
	}
	for k, v := range f {
		if v == nil || !slices.Contains(allowed, k) {
			return false
		}
	}
	return true
}
func validRecord(r Fields) bool {
	base := []string{"kind", "id", "title", "prompt", "scheduledAt"}
	keys := func(extras ...string) bool { return exact(r, append(base, extras...)...) }
	if !cleanText(str(r, "id")) || !normalizedInstant(str(r, "scheduledAt")) {
		return false
	}
	title, prompt, e := describe(str(r, "title"), str(r, "prompt"))
	if e != nil || r["title"] != title || r["prompt"] != prompt {
		return false
	}
	kind := str(r, "kind")
	switch kind {
	case "at":
		return keys()
	case "after":
		n, ok := integer(r["afterSeconds"])
		return keys("afterSeconds") && ok && n > 0
	case "every":
		n, ok := integer(r["everySeconds"])
		return keys("everySeconds") && ok && n >= 60 && n <= safeInteger/1000
	case "rrule":
		rule, e := parseRule(str(r, "rrule"), false)
		return keys("rrule") && e == nil && r["rrule"] == rule.Expression
	case "cron":
		c, e := ParseCron(str(r, "expression"), str(r, "timeZone"))
		return keys("expression", "timeZone") && e == nil && r["expression"] == c.Expression
	case "daily", "weekly":
		clock := str(r, "time")
		at, e := time.Parse(clockLayout, clock)
		if e != nil || clock != at.Format(clockLayout) {
			return false
		}
		if _, e = readZone(r["timeZone"]); e != nil {
			return false
		}
		if kind == "daily" {
			return keys("time", "timeZone")
		}
		days, e := weekdays(r["weekdays"])
		return keys("time", "timeZone", "weekdays") && e == nil && inOrder(r["weekdays"], days)
	}
	return false
}
func inOrder(value any, days []int) bool {
	list, ok := value.([]any)
	if !ok || len(list) != len(days) {
		return false
	}
	for i, n := range days {
		v, ok := integer(list[i])
		if !ok || int(v) != n {
			return false
		}
	}
	return true
}

func validTarget(target Fields) bool {
	kind := str(target, "kind")
	id := str(target, "sessionId")
	if kind == "session" {
		return exact(target, "kind", "sessionId") && id != ""
	}
	if kind == "new_once" {
		if !only(target, "kind", "sessionId", "create") || target["sessionId"] != nil && id == "" {
			return false
		}
	} else if kind != "new" || !only(target, "kind", "create") {
		return false
	}
	if target["create"] == nil {
		return true
	}
	spec, _ := target["create"].(Fields)
	if !only(spec, "cwd", "agentPreset") {
		return false
	}
	for key := range spec {
		if str(spec, key) == "" {
			return false
		}
	}
	return true
}

func validReceipt(row Fields, history, hasTarget bool) bool {
	keys := []string{"scheduledAt", "deliveredAt", "messageId", "targetSessionId"}
	if history {
		keys = append(keys, "prompt")
	}
	if !only(row, keys...) || !cleanText(str(row, "messageId")) || !normalizedInstant(str(row, "scheduledAt")) || !normalizedInstant(str(row, "deliveredAt")) {
		return false
	}
	if _, ok := row["prompt"].(string); !ok && row["prompt"] != nil {
		return false
	}
	return hasTarget && row["targetSessionId"] == nil || str(row, "targetSessionId") != ""
}

func validHistory(h Fields, hasTarget bool) bool {
	if !only(h, "records", "earlierRecordsUnavailable", "earlierRecordsPruned") {
		return false
	}
	if _, ok := h["earlierRecordsUnavailable"].(bool); !ok {
		return false
	}
	if _, ok := h["earlierRecordsPruned"].(bool); !ok && h["earlierRecordsPruned"] != nil {
		return false
	}
	records, ok := h["records"].([]any)
	if !ok {
		return false
	}
	seen := map[string]bool{}
	for _, v := range records {
		row, _ := v.(Fields)
		id := str(row, "messageId")
		if !validReceipt(row, true, hasTarget) || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

func decodeTask(raw []byte) (Task, bool) {
	var t Task
	var f Fields
	if json.Unmarshal(raw, &f) != nil {
		return t, false
	}
	if _, exists := f["target"]; exists {
		// An explicit target supersedes a deprecated, possibly untyped binding.
		delete(f, "sessionId")
		raw, _ = json.Marshal(f)
	}
	if !only(f, "record", "target", "sessionId", "status", "createdAt", "updatedAt", "lastDelivery", "deliveryHistory", "pendingDelivery", "involvedSessionIds") || json.Unmarshal(raw, &t) != nil || !validRecord(t.Record) {
		return t, false
	}
	if f["sessionId"] != nil && t.SessionID == "" {
		return t, false
	}
	if f["target"] != nil {
		target, _ := f["target"].(Fields)
		if !validTarget(target) {
			return t, false
		}
	}
	if f["status"] != nil && !slices.Contains([]string{"active", "paused", "ended", "inactive"}, t.Status) {
		return t, false
	}
	for _, key := range []string{"createdAt", "updatedAt"} {
		if f[key] != nil && !normalizedInstant(str(f, key)) {
			return t, false
		}
	}
	if slices.Contains(t.Involved, "") {
		return t, false
	}
	if f["pendingDelivery"] != nil {
		pending, _ := f["pendingDelivery"].(Fields)
		if !exact(pending, "targetSessionId") || str(pending, "targetSessionId") == "" {
			return t, false
		}
	}
	// A generated reservation cannot identify a delivery in the past.
	hasTarget := t.SessionID != "" || t.Target.SessionID != ""
	if f["lastDelivery"] != nil {
		last, _ := f["lastDelivery"].(Fields)
		if !validReceipt(last, false, hasTarget) {
			return t, false
		}
	}
	if f["deliveryHistory"] != nil {
		history, _ := f["deliveryHistory"].(Fields)
		if !validHistory(history, hasTarget) {
			return t, false
		}
	}
	t.normalize()
	if n := len(t.History.Records); n > 0 {
		last := t.History.Records[n-1]
		last.Prompt = ""
		if t.Last == nil || *t.Last != last {
			return t, false
		}
	} else if t.Last != nil {
		return t, false
	}
	return t, true
}
