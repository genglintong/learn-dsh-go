// Package schedule implements the Host calendar and its durable task table.
// A recurrence is enumerated in local calendar time before being mapped back
// to instants. A clock gap is skipped and a repeated wall time counts once.
package schedule

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	rrule "github.com/teambition/rrule-go"
)

type Problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (p *Problem) Error() string         { return p.Message }
func problem(code, text string) *Problem { return &Problem{code, text} }
func invalid(text string) *Problem       { return problem("invalid_rule", text) }
func dense(text string) *Problem         { return problem("frequency_too_high", text) }
func asProblem(err error) *Problem {
	var p *Problem
	if errors.As(err, &p) {
		return p
	}
	return problem("internal_error", "The schedule operation failed.")
}

const partsList = "FREQ, INTERVAL, COUNT, UNTIL, WKST, BYSECOND, BYMINUTE, BYHOUR, BYDAY, BYMONTHDAY, BYYEARDAY, BYWEEKNO, BYMONTH, BYSETPOS"
const basic = "20060102T150405"
const iso = "2006-01-02T15:04:05.000Z"

var unsupportedZone = problem("invalid_time_zone", "TZID must be UTC or a valid IANA Area/Location name.")
var firstLine = regexp.MustCompile(`^DTSTART(?:;TZID=([^:;]+))?:([0-9]{8}T[0-9]{6})(Z?)$`)
var weekday = regexp.MustCompile(`^([+-]?(?:[1-9]|[1-4][0-9]|5[0-3]))?(MO|TU|WE|TH|FR|SA|SU)$`)
var unsigned = regexp.MustCompile(`^[0-9]+$`)
var spans = map[string][2]int{
	"BYSECOND": {0, 59}, "BYMINUTE": {0, 59}, "BYHOUR": {0, 23}, "BYMONTHDAY": {-31, 31},
	"BYYEARDAY": {-366, 366}, "BYWEEKNO": {-53, 53}, "BYMONTH": {1, 12}, "BYSETPOS": {-366, 366},
}

type Rule struct {
	Expression   string
	Location     *time.Location
	start, until time.Time
	options      rrule.ROption
	count        int
}

func wall(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
}
func readClock(label, v string) (time.Time, error) {
	t, e := time.Parse(basic, v)
	if e != nil || t.Year() < 100 {
		return time.Time{}, invalid(label + " must be a real calendar date and time in years 0100 through 9999.")
	}
	return t, nil
}
func instant(t time.Time, loc *time.Location) (time.Time, bool) {
	if loc == time.UTC {
		return t, true
	}
	// Offsets on both sides of a transition are candidates. A round trip
	// rejects nonexistent local times, unlike time.Date's normalization.
	var first time.Time
	found := false
	for _, delta := range []time.Duration{-48 * time.Hour, 0, 48 * time.Hour} {
		_, offset := t.Add(delta).In(loc).Zone()
		candidate := t.Add(-time.Duration(offset) * time.Second)
		if (!found || candidate.Before(first)) && wall(candidate.In(loc)).Equal(t) {
			first, found = candidate, true
		}
	}
	return first, found
}

// Parse validates a newly authored rule. Older stored rules may have an
// ineffective BYSETPOS that is harmless during recovery.
func Parse(expression string) (Rule, error) { return parseRule(expression, true) }

func parseRule(expression string, strict bool) (Rule, error) {
	var r Rule
	var lines []string
	for _, line := range strings.Split(expression, "\n") {
		if v := strings.TrimSpace(line); v != "" {
			lines = append(lines, v)
		}
	}
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "DTSTART") || !strings.HasPrefix(lines[1], "RRULE:") {
		return r, invalid("rrule must contain one DTSTART line followed by one RRULE line.")
	}
	r.Expression = strings.Join(lines, "\n")
	matches := firstLine.FindStringSubmatch(lines[0])
	if matches == nil || (matches[1] == "") != (matches[3] == "Z") {
		return r, invalid("DTSTART must use UTC with Z or a local date-time with an explicit TZID.")
	}
	r.Location = time.UTC
	var e error
	if zone := matches[1]; zone != "" && zone != "UTC" {
		var ok bool
		r.Location, ok = location(zone)
		if !ok {
			return r, unsupportedZone
		}
	}
	r.start, e = readClock("DTSTART", matches[2])
	if e != nil {
		return r, e
	}
	if _, ok := instant(r.start, r.Location); !ok {
		return r, invalid("DTSTART must be a real local date and time in its time zone.")
	}
	parts := map[string]string{}
	for _, item := range strings.Split(lines[1][6:], ";") {
		key, value, ok := strings.Cut(item, "=")
		if !ok || key == "" || value == "" || parts[key] != "" {
			return r, invalid("RRULE fields must be non-empty and unique.")
		}
		if !slices.Contains(strings.Split(partsList, ", "), key) {
			return r, invalid("RRULE supports only " + partsList + ".")
		}
		parts[key] = value
	}
	freq := parts["FREQ"]
	switch freq {
	case "":
		return r, invalid("RRULE must contain FREQ.")
	case "SECONDLY":
		return r, dense("FREQ=SECONDLY is not supported; occurrences must be at least 60 seconds apart.")
	case "MINUTELY", "HOURLY", "DAILY", "WEEKLY", "MONTHLY", "YEARLY":
	default:
		return r, invalid("FREQ must be MINUTELY, HOURLY, DAILY, WEEKLY, MONTHLY, or YEARLY.")
	}
	if v := parts["INTERVAL"]; v != "" {
		n, e := strconv.ParseUint(v, 10, 53)
		if e != nil || n < 1 {
			return r, invalid("INTERVAL must be a positive safe integer.")
		}
		// Intervals longer than the entire representable calendar have no
		// second occurrence. Keep the library's calendar arithmetic bounded.
		cap := map[string]uint64{"YEARLY": 10000, "MONTHLY": 120000, "WEEKLY": 525000, "DAILY": 3660000, "HOURLY": 87840000, "MINUTELY": 5270400000}
		parts["INTERVAL"] = strconv.FormatUint(min(n, cap[freq]), 10)
	}
	if v := parts["COUNT"]; v != "" {
		n, e := strconv.ParseUint(v, 10, 16)
		if e != nil || n < 1 || n > 1000 {
			return r, invalid("COUNT must be an integer from 1 to 1000; use UNTIL for a longer finite recurrence.")
		}
		r.count = int(n)
	}
	if v := parts["UNTIL"]; v != "" {
		if len(v) != 16 || v[15] != 'Z' {
			return r, invalid("UNTIL must be an absolute UTC date-time ending in Z.")
		}
		r.until, e = readClock("UNTIL", v[:15])
		if e != nil {
			return r, e
		}
	}
	if v := parts["WKST"]; v != "" && (len(v) != 2 || !weekday.MatchString(v)) {
		return r, invalid("WKST must be MO, TU, WE, TH, FR, SA, or SU.")
	}
	if err := filters(parts, r.start, strict); err != nil {
		return r, err
	}
	var values []string
	for _, k := range strings.Split(partsList, ", ") {
		if v := parts[k]; v != "" && k != "COUNT" && k != "UNTIL" {
			values = append(values, k+"="+v)
		}
	}
	opt, err := rrule.StrToROption(strings.Join(values, ";"))
	if err != nil {
		return r, invalid("invalid RRULE")
	}
	opt.Dtstart = r.start
	opt.Until = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
	if opt.Interval == 0 {
		opt.Interval = 1
	}
	r.options = *opt
	return r, nil
}

func filters(p map[string]string, start time.Time, strict bool) error {
	f := p["FREQ"]
	counts := map[string]int{}
	ordinary, ordinals := 0, 0
	var positions []int
	for _, k := range []string{"BYSECOND", "BYMINUTE", "BYHOUR", "BYMONTHDAY", "BYYEARDAY", "BYWEEKNO", "BYMONTH", "BYSETPOS", "BYDAY"} {
		if p[k] == "" {
			continue
		}
		seen := map[string]bool{}
		keys := strings.Split(p[k], ",")
		counts[k] = len(keys)
		for _, v := range keys {
			id := v
			if k == "BYDAY" {
				m := weekday.FindStringSubmatch(v)
				if m == nil {
					return invalid("BYDAY contains an invalid weekday selector.")
				}
				if m[1] != "" {
					ordinals++
				} else {
					ordinary++
				}
				id = strings.TrimPrefix(v, "+")
			} else {
				span := spans[k]
				n, e := strconv.Atoi(v)
				if e != nil || n < span[0] || n > span[1] || span[0] >= 0 && !unsigned.MatchString(v) || span[0] < 0 && n == 0 {
					extra := ""
					if span[0] < 0 {
						extra = ", excluding 0"
					}
					return invalid(fmt.Sprintf("%s values must be integers from %d to %d%s.", k, span[0], span[1], extra))
				}
				id = strconv.Itoa(n)
				if k == "BYSETPOS" {
					positions = append(positions, n)
				}
			}
			if seen[id] {
				return invalid(k + " values must be unique.")
			}
			seen[id] = true
		}
	}
	if p["COUNT"] != "" && p["UNTIL"] != "" {
		return invalid("RRULE must not contain both COUNT and UNTIL.")
	}
	if counts["BYSECOND"] > 1 {
		return dense("BYSECOND must contain one value; occurrences must be at least 60 seconds apart.")
	}
	if f == "MINUTELY" || f == "HOURLY" {
		if len(counts) > 0 {
			return invalid("FREQ=" + f + " does not support BY rule parts; use FREQ=DAILY or FREQ=WEEKLY with BYHOUR and BYMINUTE.")
		}
		return nil
	}
	for _, k := range []string{"BYWEEKNO", "BYYEARDAY"} {
		if counts[k] > 0 && f != "YEARLY" {
			return invalid(k + " requires FREQ=YEARLY.")
		}
	}
	if f != "MONTHLY" && f != "YEARLY" {
		if counts["BYMONTHDAY"] > 0 {
			return invalid("BYMONTHDAY requires FREQ=MONTHLY or FREQ=YEARLY.")
		}
		if ordinals > 0 {
			return invalid("BYDAY ordinals require FREQ=MONTHLY or FREQ=YEARLY.")
		}
	}
	if ordinals > 0 && counts["BYWEEKNO"] > 0 {
		return invalid("BYDAY ordinals cannot be combined with BYWEEKNO.")
	}
	if len(positions) > 0 && len(counts) == 1 {
		return invalid("BYSETPOS requires another BY rule part.")
	}
	// A fast-forwarded search must keep the fields derived from DTSTART.
	for k, v := range map[string]int{"BYHOUR": start.Hour(), "BYMINUTE": start.Minute(), "BYSECOND": start.Second()} {
		if p[k] == "" {
			p[k] = strconv.Itoa(v)
		}
	}
	if counts["BYDAY"]+counts["BYMONTHDAY"]+counts["BYYEARDAY"]+counts["BYWEEKNO"] == 0 {
		if f == "WEEKLY" {
			p["BYDAY"] = []string{"SU", "MO", "TU", "WE", "TH", "FR", "SA"}[start.Weekday()]
			ordinary = 1
		}
		if f == "MONTHLY" || f == "YEARLY" {
			p["BYMONTHDAY"] = strconv.Itoa(start.Day())
			counts["BYMONTHDAY"] = 1
		}
		if f == "YEARLY" && counts["BYMONTH"] == 0 {
			p["BYMONTH"] = strconv.Itoa(int(start.Month()))
			counts["BYMONTH"] = 1
		}
	}
	size := func(k string) int {
		if counts[k] == 0 {
			return 10000
		}
		return counts[k]
	}
	days := func(n int) int {
		if ordinary+ordinals == 0 {
			return 10000
		}
		return ordinary*n + ordinals
	}
	n := 1
	switch f {
	case "WEEKLY":
		n = min(7, days(1))
	case "MONTHLY":
		n = min(31, size("BYMONTHDAY"), days(5))
	case "YEARLY":
		if months := counts["BYMONTH"]; months > 0 {
			n = min(31*months, size("BYYEARDAY"), months*size("BYMONTHDAY"), 9*size("BYWEEKNO"), months*days(5))
		} else {
			n = min(366, size("BYYEARDAY"), 12*size("BYMONTHDAY"), 9*size("BYWEEKNO"), days(53))
		}
	}
	n *= max(1, counts["BYHOUR"]) * max(1, counts["BYMINUTE"])
	if n > 10080 {
		return dense(fmt.Sprintf("One FREQ period of this RRULE can contain up to %d occurrences; the limit is 10080.", n))
	}
	if strict && len(positions) > 0 && n == 1 {
		return invalid("BYSETPOS has no effect because one FREQ=" + f + " period of this RRULE contains at most 1 occurrence. BYSETPOS selects among the occurrences of one period; for example, FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1 selects the last weekday of each month.")
	}
	if len(positions) > 31 {
		return invalid("BYSETPOS must contain at most 31 values.")
	}
	for _, v := range positions {
		if v > n || v < -n {
			return invalid(fmt.Sprintf("BYSETPOS values must be from 1 to %d or from -%d to -1; one FREQ period of this RRULE contains at most %d occurrences.", n, n, n))
		}
	}
	return nil
}

func (r Rule) Next(now time.Time) (time.Time, error) {
	_, next, err := r.Window(time.Time{}, now)
	if err != nil {
		return time.Time{}, err
	}
	if next.IsZero() {
		return time.Time{}, problem("not_future", "rrule must contain an occurrence strictly in the future.")
	}
	return next, nil
}
func (r Rule) Local(t time.Time) string { return t.In(r.Location).Format("2006-01-02T15:04:05-07:00") }
func timestamp(t time.Time) string      { return t.UTC().Format(iso) }
