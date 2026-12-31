package schedule

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"
)

// Local-clock recurrences keep the calendar day rather than adding 24 hours.
// The wall value is laid out in UTC slots until instant resolves it once.
type localRule struct {
	location *time.Location
	offset   time.Duration
	days     []int
}

func newLocalRule(row Fields) (localRule, error) {
	loc, err := readZone(row["timeZone"])
	if err != nil {
		return localRule{}, err
	}
	t, err := time.Parse(clockLayout, str(row, "time"))
	if err != nil {
		return localRule{}, invalid("invalid local time")
	}
	rule := localRule{location: loc, offset: t.Sub(midnight(t))}
	if str(row, "kind") == "weekly" {
		rule.days, err = weekdays(row["weekdays"])
	}
	return rule, err
}
func (rule localRule) on(date time.Time) (time.Time, bool) {
	weekday := (int(date.Weekday())+6)%7 + 1
	if len(rule.days) > 0 && !slices.Contains(rule.days, weekday) {
		return time.Time{}, false
	}
	return instant(date.Add(rule.offset), rule.location)
}
func (rule localRule) next(now time.Time, last *time.Time) time.Time {
	from := midnight(now.In(rule.location))
	if last != nil {
		// Do not deliver the same local day again after a clock correction.
		from = later(from, midnight(last.In(rule.location)).AddDate(0, 0, 1))
	}
	for d := from; d.Year() <= 10000; d = d.AddDate(0, 0, 1) {
		v, ok := rule.on(d)
		if !ok || !v.After(now) {
			continue
		}
		if v.Year() > 9999 {
			break
		}
		if v.Year() > 0 {
			return v
		}
	}
	return time.Time{}
}
func (rule localRule) latest(floor, now time.Time) time.Time {
	for d := midnight(now.UTC()).AddDate(0, 0, 1); ; d = d.AddDate(0, 0, -1) {
		if v, ok := rule.on(d); ok && !v.After(now) {
			return later(v, floor)
		}
	}
}

func resolveRecord(row Fields, now time.Time) (at, next time.Time, err error) {
	floor, e := time.Parse(iso, str(row, "scheduledAt"))
	if e != nil || now.Before(floor) || now.Year() < 1 || now.Year() > 9999 {
		return at, next, invalid("invalid schedule decision")
	}
	switch str(row, "kind") {
	case "at", "after":
		return floor, next, nil
	case "every":
		n, ok := integer(row["everySeconds"])
		if !ok || n < 60 || n > safeInteger/1000 {
			return at, next, invalid("invalid interval")
		}
		step := n * 1000
		at = time.UnixMilli(now.UnixMilli() - (now.UnixMilli()-floor.UnixMilli())%step).UTC()
		next = time.UnixMilli(at.UnixMilli() + step).UTC()
		if next.Year() > 9999 {
			next = time.Time{}
		}
		return at, next, nil
	case "daily", "weekly":
		local, e := newLocalRule(row)
		if e != nil {
			return at, next, e
		}
		at = local.latest(floor, now)
		return at, local.next(now, &at), nil
	case "cron":
		cron, e := ParseCron(str(row, "expression"), str(row, "timeZone"))
		if e != nil {
			return at, next, e
		}
		at, next = cron.Window(floor, now)
		return at, next, nil
	case "rrule":
		r, e := parseRule(str(row, "rrule"), false)
		if e != nil {
			return at, next, e
		}
		return r.Window(floor, now)
	}
	return at, next, invalid("unknown timing kind")
}

func armRecord(row Fields, now time.Time, strict bool) error {
	kind := str(row, "kind")
	var next time.Time
	switch kind {
	case "after", "every":
		n, _ := integer(row[kind+"Seconds"])
		next = time.UnixMilli(now.UnixMilli() + n*1000).UTC()
	case "at":
		next, _ = time.Parse(iso, str(row, "scheduledAt"))
	case "daily", "weekly":
		local, e := newLocalRule(row)
		if e != nil {
			return e
		}
		next = local.next(now, nil)
	case "cron":
		cron, e := ParseCron(str(row, "expression"), str(row, "timeZone"))
		if e != nil {
			return e
		}
		next = cron.Next(now)
	case "rrule":
		rule, e := parseRule(str(row, "rrule"), strict)
		if e != nil {
			return e
		}
		next, e = rule.Next(now)
		if e != nil {
			return e
		}
	}
	if next.IsZero() && (kind == "daily" || kind == "weekly" || kind == "cron") {
		return problem("time_out_of_range", "No future "+kind+" occurrence is representable as a four-digit-year UTC instant.")
	}
	if next.Year() < 1 || next.Year() > 9999 || kind == "at" && str(row, "scheduledAt") != timestamp(next) {
		return problem("time_out_of_range", "The scheduled time must be representable as a four-digit-year RFC 3339 UTC instant.")
	}
	if !next.After(now) {
		return problem("not_future", "The scheduled time must be strictly in the future.")
	}
	row["scheduledAt"] = timestamp(next)
	return nil
}

func CreateRecord(id, title, prompt string, timing Fields, now time.Time) (Fields, error) {
	row, e := parseTiming(timing)
	if e != nil {
		return nil, e
	}
	title, prompt, e = describe(title, prompt)
	if e != nil {
		return nil, e
	}
	row["id"], row["title"], row["prompt"] = id, title, prompt
	if e := armRecord(row, now, true); e != nil {
		return nil, e
	}
	return row, nil
}

// Compare normalized timing before searching for a new target. An edit of
// the description, or a different spelling of the same rule, keeps the due
// occurrence even when it is in the past.
func EditRecord(current, patch Fields, now time.Time, resume bool) (Fields, error) {
	title, prompt := str(current, "title"), str(current, "prompt")
	if _, ok := patch["title"]; ok {
		title = str(patch, "title")
	}
	if _, ok := patch["prompt"]; ok {
		prompt = str(patch, "prompt")
	}
	title, prompt, e := describe(title, prompt)
	if e != nil {
		return nil, e
	}
	saved, e := parseTiming(timingOf(current))
	if e != nil {
		return nil, e
	}
	proposed := saved
	if value, ok := patch["timing"]; ok {
		raw, _ := value.(Fields)
		proposed, e = parseTiming(raw)
		if e != nil {
			return nil, e
		}
	}
	changed := !reflect.DeepEqual(saved, proposed)
	result := maps.Clone(current)
	if changed || resume {
		result = proposed
		result["id"] = current["id"]
		if e := armRecord(result, now, changed); e != nil {
			if resume && !changed && asProblem(e).Code == "not_future" {
				return nil, problem("not_future", "This task has no future occurrence. Set a future schedule before resuming it.")
			}
			return nil, e
		}
	}
	result["title"], result["prompt"] = title, prompt
	return result, nil
}

func normalizedInstant(s string) bool {
	t, e := time.Parse(iso, s)
	return e == nil && t.Year() > 0 && timestamp(t) == s
}
func cleanText(s string) bool { return s != "" && strings.TrimSpace(s) == s }
