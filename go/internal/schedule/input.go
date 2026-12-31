package schedule

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
)

const (
	safeInteger = 1<<53 - 1
	clockLayout = "15:04:05.000"
	localLayout = "2006-01-02T15:04:05"
	clockText   = `[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,3})?`
	localText   = `[0-9]{4}-[0-9]{2}-[0-9]{2}T` + clockText
	badDate     = "The at value must be a real ISO calendar date and time."
)

var (
	clockPattern  = regexp.MustCompile("^" + clockText + "$")
	localPattern  = regexp.MustCompile("^" + localText + "$")
	offsetPattern = regexp.MustCompile("^(" + localText + `)(Z|[+-][0-9]{2}:[0-9]{2})$`)
)

func exact(f Fields, names ...string) bool {
	if len(names) != len(f) {
		return false
	}
	for _, name := range names {
		if _, ok := f[name]; !ok {
			return false
		}
	}
	return true
}
func integer(v any) (int64, bool) {
	var n int64
	switch x := v.(type) {
	case float64:
		n = int64(x)
		if float64(n) != x {
			return 0, false
		}
	case int:
		n = int64(x)
	case int64:
		n = x
	case json.Number:
		i, e := x.Int64()
		if e != nil {
			return 0, false
		}
		n = i
	default:
		return 0, false
	}
	return n, n >= -safeInteger && n <= safeInteger
}
func describe(title, prompt string) (string, string, error) {
	title, prompt = strings.TrimSpace(title), strings.TrimSpace(prompt)
	switch {
	case title == "":
		return "", "", problem("invalid_prompt", "title is required and must be non-empty after trimming.")
	case len(utf16.Encode([]rune(title))) > 120:
		return "", "", problem("invalid_prompt", "title must be at most 120 characters.")
	case prompt == "":
		return "", "", problem("invalid_prompt", "prompt must be non-empty after trimming.")
	default:
		return title, prompt, nil
	}
}
func readZone(value any) (*time.Location, error) {
	name, ok := value.(string)
	if !ok {
		return nil, problem("invalid_time_zone", "time_zone must be a string.")
	}
	loc, ok := location(name)
	if !ok {
		return nil, problem("invalid_time_zone", "time_zone must be UTC or a valid IANA Area/Location name.")
	}
	return loc, nil
}
func parseAt(value any) (time.Time, error) {
	if text, ok := value.(string); ok {
		m := offsetPattern.FindStringSubmatch(text)
		if m == nil {
			return time.Time{}, invalid("at must use YYYY-MM-DDTHH:mm:ss with optional 1-3 digit fractional seconds and an explicit Z or numeric offset.")
		}
		t, err := time.Parse(localLayout, m[1])
		if err != nil || t.Year() == 0 {
			return time.Time{}, invalid(badDate)
		}
		off := m[2]
		if off != "Z" && (off == "-00:00" || off[1:3] > "23" || off[4:] > "59") {
			return time.Time{}, invalid("The at numeric offset is invalid.")
		}
		t, err = time.Parse(time.RFC3339Nano, text)
		if err != nil {
			return time.Time{}, invalid(badDate)
		}
		return t.UTC(), nil
	}
	f, ok := value.(Fields)
	if !ok {
		return time.Time{}, invalid("at must be an explicit-offset string or local calendar object.")
	}
	if !exact(f, "date", "time", "time_zone") {
		return time.Time{}, invalid("Local at must contain exactly date, time, and time_zone.")
	}
	date, d := f["date"].(string)
	clock, c := f["time"].(string)
	if !d || !c {
		return time.Time{}, invalid("Local at date and time must be strings.")
	}
	if _, ok := f["time_zone"].(string); !ok {
		return time.Time{}, problem("invalid_time_zone", "time_zone must be a string.")
	}
	stamp := date + "T" + clock
	if len(date) != 10 || !localPattern.MatchString(stamp) {
		return time.Time{}, invalid("Local at requires date YYYY-MM-DD and time HH:mm:ss with optional one-to-three digit milliseconds.")
	}
	if date[:4] == "0000" || clock[:2] > "23" || clock[3:5] > "59" || clock[6:8] > "59" {
		return time.Time{}, invalid("The local at value must be a real ISO calendar date and time.")
	}
	t, err := time.Parse(localLayout, stamp)
	if err != nil {
		return time.Time{}, invalid(badDate)
	}
	loc, err := readZone(f["time_zone"])
	if err != nil {
		return time.Time{}, err
	}
	result, valid := instant(t, loc)
	if !valid {
		return time.Time{}, invalid("The local at time does not exist in the selected time zone.")
	}
	return result, nil
}

func weekdays(value any) ([]int, error) {
	xs, _ := value.([]any)
	if ns, ok := value.([]int); ok {
		for _, n := range ns {
			xs = append(xs, n)
		}
	}
	if len(xs) == 0 {
		return nil, invalid("weekly.weekdays must be a non-empty array of ISO weekday numbers.")
	}
	var days []int
	for _, v := range xs {
		n, ok := integer(v)
		if !ok || n < 1 || n > 7 {
			return nil, invalid("Each weekly.weekdays entry must be an integer from 1 (Monday) through 7 (Sunday).")
		}
		if slices.Contains(days, int(n)) {
			return nil, invalid(fmt.Sprintf("weekly.weekdays must not repeat weekday %d.", n))
		}
		days = append(days, int(n))
	}
	slices.Sort(days)
	return days, nil
}

func readSelector(kind string, value any) (Fields, error) {
	out := Fields{"kind": kind}
	fields, _ := value.(Fields)
	switch kind {
	case "after", "every":
		n, ok := integer(value)
		if kind == "after" {
			if !ok || n < 1 {
				return nil, invalid("after_seconds must be a positive safe integer.")
			}
		} else if !ok {
			return nil, invalid("every_seconds must be a safe integer.")
		} else if n < 60 {
			return nil, dense("every_seconds must be at least 60.")
		}
		out[kind+"Seconds"] = n
	case "at":
		v, e := parseAt(value)
		if e != nil {
			return nil, e
		}
		out["scheduledAt"] = timestamp(v)
	case "daily", "weekly", "cron":
		_, timeOK := fields["time"].(string)
		_, exprOK := fields["expression"].(string)
		switch {
		case kind == "daily" && (!exact(fields, "time", "time_zone") || !timeOK):
			return nil, invalid("daily must contain exactly time and time_zone, with time HH:mm:ss and optional 1-3 fractional digits.")
		case kind == "weekly" && (!exact(fields, "time", "time_zone", "weekdays") || !timeOK):
			return nil, invalid("weekly must contain exactly time, time_zone, and weekdays, with time HH:mm:ss and optional 1-3 fractional digits.")
		case kind == "cron" && (!exact(fields, "expression", "time_zone") || !exprOK):
			return nil, invalid("cron must contain exactly expression and time_zone, with a five-field cron expression.")
		}
		if _, ok := fields["time_zone"].(string); !ok {
			return nil, problem("invalid_time_zone", "time_zone must be a string.")
		}
		if kind == "cron" {
			cron, e := ParseCron(str(fields, "expression"), "UTC")
			if e != nil {
				return nil, e
			}
			out["expression"] = cron.Expression
		} else {
			text := str(fields, "time")
			t, e := time.Parse("15:04:05", text)
			if e != nil || !clockPattern.MatchString(text) {
				return nil, invalid(kind + ".time must use HH:mm:ss with optional 1-3 fractional digits, without leap seconds or 24:00.")
			}
			out["time"] = t.Format(clockLayout)
		}
		loc, e := readZone(fields["time_zone"])
		if e != nil {
			return nil, e
		}
		out["timeZone"] = loc.String()
		if kind == "weekly" {
			days, e := weekdays(fields["weekdays"])
			if e != nil {
				return nil, e
			}
			out["weekdays"] = days
		}
	case "rrule":
		expr, _ := value.(string)
		r, e := parseRule(expr, false)
		if e != nil {
			return nil, e
		}
		out["rrule"] = r.Expression
	default:
		return nil, invalid("timing must contain exactly kind and its matching selector.")
	}
	return out, nil
}

func selector(kind string) string {
	if kind == "after" || kind == "every" {
		return kind + "_seconds"
	}
	return kind
}
func parseTiming(timing Fields) (Fields, error) {
	kind := str(timing, "kind")
	key := selector(kind)
	if !exact(timing, "kind", key) {
		return nil, invalid("timing must contain exactly kind and its matching selector.")
	}
	return readSelector(kind, timing[key])
}

// Reopening a delayed one-shot retains its original instant. Supplying
// after_seconds again is an explicit request to start a fresh delay.
func timingOf(r Fields) Fields {
	kind := str(r, "kind")
	var value any
	switch kind {
	case "at", "after":
		kind = "at"
		value = r["scheduledAt"]
	case "every":
		value = r["everySeconds"]
	case "weekly":
		value = Fields{"time": r["time"], "time_zone": r["timeZone"], "weekdays": r["weekdays"]}
	case "daily":
		value = Fields{"time": r["time"], "time_zone": r["timeZone"]}
	case "cron":
		value = Fields{"expression": r["expression"], "time_zone": r["timeZone"]}
	case "rrule":
		value = r["rrule"]
	}
	return Fields{"kind": kind, selector(kind): value}
}
