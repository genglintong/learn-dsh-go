package schedule

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"dsh-lesson/internal/civiltime"
	"dsh-lesson/internal/wiretext"
)

// Expanding a field is not enough to serialize it: */7 and 0 select Sunday
// but differ when a second, restricted day field is present.
type cronSpec struct {
	label     string
	low, high int
}

var cronSpecs = []cronSpec{
	{"minute", 0, 59}, {"hour", 0, 23}, {"day-of-month", 1, 31}, {"month", 1, 12}, {"day-of-week", 0, 7},
}
var cronElement = regexp.MustCompile(`^(\*|[0-9]+)(?:-([0-9]+))?(?:/([0-9]+))?$`)

type mask uint64

func (s mask) has(i int) bool { return s&(1<<i) != 0 }
func (s mask) list() []int {
	var out []int
	for i := 0; i < 60; i++ {
		if s.has(i) {
			out = append(out, i)
		}
	}
	return out
}

func (f cronSpec) expand(lo, hi, step int) mask {
	var result mask
	for i := lo; i <= hi; i += step {
		v := i
		if f.label == "day-of-week" && i == 7 {
			v = 0
		}
		result |= 1 << v
	}
	return result
}

func (f cronSpec) decode(raw string) (mask, error) {
	prefix := "cron.expression " + f.label + " field "
	number := func(s string) (int, error) {
		i, err := strconv.Atoi(s)
		if err != nil || i < f.low || i > f.high {
			return 0, invalid(fmt.Sprintf("%svalue %s is outside %d-%d.", prefix, s, f.low, f.high))
		}
		return i, nil
	}
	var out mask
	for _, part := range strings.Split(raw, ",") {
		if part == "" {
			return 0, invalid(prefix + "must not contain an empty list element.")
		}
		m := cronElement.FindStringSubmatch(part)
		bad := func() error {
			return invalid(prefix + "element " + wiretext.JSON(part) + " must be *, a value, a-b, */n, a-b/n, or a comma-separated list of those.")
		}
		if m == nil || m[1] == "*" && m[2] != "" {
			return 0, bad()
		}
		lo, hi, step := f.low, f.high, 1
		if m[1] != "*" {
			var e error
			lo, e = number(m[1])
			if e != nil {
				return 0, e
			}
			hi = lo
			if m[2] != "" {
				hi, e = number(m[2])
				if e != nil {
					return 0, e
				}
				if lo > hi {
					return 0, invalid(fmt.Sprintf("%srange %d-%d is inverted.", prefix, lo, hi))
				}
			} else if m[3] != "" {
				return 0, bad()
			}
		}
		if m[3] != "" {
			n, e := strconv.ParseUint(m[3], 10, 53)
			if e != nil || n < 1 {
				return 0, invalid(prefix + "step must be a positive integer.")
			}
			step = int(min(n, 60))
		}
		out |= f.expand(lo, hi, step)
	}
	return out, nil
}
func encodeMask(values mask) string {
	ns := values.list()
	if len(ns) == 1 {
		return strconv.Itoa(ns[0])
	}
	diff := ns[1] - ns[0]
	if diff > 1 && ns[len(ns)-1]-ns[0] == diff*(len(ns)-1) {
		uniform := true
		for i, n := range ns {
			if n != ns[0]+i*diff {
				uniform = false
				break
			}
		}
		if uniform {
			return fmt.Sprintf("%d-%d/%d", ns[0], ns[len(ns)-1], diff)
		}
	}
	var parts []string
	for len(ns) > 0 {
		end := 0
		for end+1 < len(ns) && ns[end+1] == ns[end]+1 {
			end++
		}
		part := strconv.Itoa(ns[0])
		if end > 0 {
			part += "-" + strconv.Itoa(ns[end])
		}
		parts = append(parts, part)
		ns = ns[end+1:]
	}
	return strings.Join(parts, ",")
}
func (f cronSpec) encode(set mask, star bool) string {
	if !star {
		return encodeMask(set)
	}
	if set == f.expand(f.low, f.high, 1) {
		return "*"
	}
	var best mask
	var step int
	for stride := 2; stride <= f.high-f.low+1; stride++ {
		subset := f.expand(f.low, f.high, stride)
		if subset&set == subset && len(subset.list()) > len(best.list()) {
			best, step = subset, stride
		}
	}
	prefix := "*/" + strconv.Itoa(step)
	if set == best {
		return prefix
	}
	return prefix + "," + encodeMask(set&^best)
}

// Cron keeps the written day semantics, the expanded masks, and a sorted
// list of minute offsets. The time zone belongs to the schedule, never TZ.
type Cron struct {
	Expression              string
	Location                *time.Location
	months, dates, weekdays mask
	either                  bool
	minutes                 []int
}

func location(name string) (*time.Location, bool) {
	canonical := civiltime.Canonical(name)
	if canonical == "" {
		return nil, false
	}
	loc, e := time.LoadLocation(canonical)
	return loc, e == nil
}

func ParseCron(text, zone string) (Cron, error) {
	var c Cron
	if text == "" || strings.TrimSpace(text) != text {
		return c, invalid("cron.expression must be a non-empty trimmed string.")
	}
	fields := strings.Fields(text)
	if len(fields) != 5 {
		return c, invalid("cron.expression must contain exactly five whitespace-separated fields: minute hour day-of-month month day-of-week.")
	}
	var masks [5]mask
	var canonical []string
	for i, spec := range cronSpecs {
		values, e := spec.decode(fields[i])
		if e != nil {
			return c, e
		}
		masks[i] = values
		canonical = append(canonical, spec.encode(values, strings.HasPrefix(fields[i], "*")))
	}
	loc, ok := location(zone)
	if !ok {
		return c, problem("invalid_time_zone", "Cron requires a valid UTC or IANA Area/Location zone.")
	}
	c.Location = loc
	c.Expression = strings.Join(canonical, " ")
	c.dates, c.months, c.weekdays = masks[2], masks[3], masks[4]
	c.either = !strings.HasPrefix(fields[2], "*") && !strings.HasPrefix(fields[4], "*")
	mins := masks[0].list()
	for _, hour := range masks[1].list() {
		for _, m := range mins {
			c.minutes = append(c.minutes, 60*hour+m)
		}
	}
	return c, nil
}

func (c Cron) matches(date time.Time) bool {
	byDate, byDay := c.dates.has(date.Day()), c.weekdays.has(int(date.Weekday()))
	if c.either {
		return byDate || byDay
	}
	return byDate && byDay
}

func midnight(v time.Time) time.Time {
	return time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, time.UTC)
}

// Walk at most one Gregorian cycle. The next minute on the wall might
// share a label with an earlier instant during a backward transition.
func (c Cron) Next(after time.Time) time.Time {
	local := after.In(c.Location)
	start := midnight(local)
	horizon := start.AddDate(400, 0, 0)
	for date := start; !date.After(horizon) && date.Year() <= 10000; {
		if !c.months.has(int(date.Month())) {
			date = time.Date(date.Year(), date.Month()+1, 1, 0, 0, 0, 0, time.UTC)
			continue
		}
		if c.matches(date) {
			begin := 0
			if date.Equal(start) {
				begin, _ = slices.BinarySearch(c.minutes, 60*local.Hour()+local.Minute())
			}
			for _, minute := range c.minutes[begin:] {
				v, ok := instant(date.Add(time.Duration(minute)*time.Minute), c.Location)
				if !ok {
					continue
				}
				if v.Year() > 9999 {
					return time.Time{}
				}
				if v.Year() >= 1 && v.After(after) {
					return v
				}
			}
		}
		date = date.AddDate(0, 0, 1)
	}
	return time.Time{}
}

func (c Cron) latest(floor, decision time.Time) time.Time {
	// A positive offset can put the occurrence on tomorrow's local date.
	d := midnight(decision.UTC()).AddDate(0, 0, 1)
	horizon := later(d.AddDate(-400, 0, 0), midnight(floor.In(c.Location)).AddDate(0, 0, -1))
	for !d.Before(horizon) {
		if !c.months.has(int(d.Month())) {
			d = time.Date(d.Year(), d.Month(), 0, 0, 0, 0, 0, time.UTC)
			continue
		}
		if c.matches(d) {
			at := func(minute int) (time.Time, bool) {
				return instant(d.Add(time.Duration(minute)*time.Minute), c.Location)
			}
			first, ok := at(c.minutes[0])
			if !ok || !first.After(decision) {
				for _, m := range slices.Backward(c.minutes) {
					v, valid := at(m)
					if valid && !v.After(decision) {
						return later(floor, v)
					}
				}
			}
		}
		d = d.AddDate(0, 0, -1)
	}
	return floor
}
func (c Cron) Window(floor, decision time.Time) (time.Time, time.Time) {
	return c.latest(floor, decision), c.Next(decision)
}
