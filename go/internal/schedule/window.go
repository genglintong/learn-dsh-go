package schedule

import (
	"time"

	rrule "github.com/teambition/rrule-go"
)

func later(a, b time.Time) time.Time {
	if a.Before(b) {
		return b
	}
	return a
}

// Align to the period containing from, retaining DTSTART inside period one.
// Subtract Unix seconds, not durations: this range can exceed 290 years.
func (r Rule) anchor(from time.Time) time.Time {
	base := r.start
	if r.count > 0 || !from.After(base) {
		return base
	}
	step := r.options.Interval
	align := func(n int) int { return n / step * step }
	var start time.Time
	switch r.options.Freq {
	case rrule.YEARLY:
		start = time.Date(base.Year()+align(from.Year()-base.Year()), 1, 1, 0, 0, 0, 0, time.UTC)
	case rrule.MONTHLY:
		delta := (from.Year()-base.Year())*12 + int(from.Month()-base.Month())
		start = time.Date(base.Year(), base.Month()+time.Month(align(delta)), 1, 0, 0, 0, 0, time.UTC)
	case rrule.WEEKLY, rrule.DAILY:
		period := func(v time.Time) time.Time {
			shift := 0
			if r.options.Freq == rrule.WEEKLY {
				shift = (int(v.Weekday()) + 6 - r.options.Wkst.Day() + 7) % 7
			}
			return time.Date(v.Year(), v.Month(), v.Day()-shift, 0, 0, 0, 0, time.UTC)
		}
		width := 1
		if r.options.Freq == rrule.WEEKLY {
			width = 7
		}
		origin := period(base)
		n := int((period(from).Unix()-origin.Unix())/86400) / width
		start = origin.AddDate(0, 0, align(n)*width)
	case rrule.HOURLY, rrule.MINUTELY:
		seconds := int64(60)
		if r.options.Freq == rrule.HOURLY {
			seconds = 3600
		}
		n := int((from.Unix() - base.Unix()) / seconds)
		start = time.Unix(base.Unix()+int64(align(n))*seconds, 0).UTC()
	}
	return later(base, start)
}

// A rule that always selects nonexistent local times can stop after a
// complete cycle of both the Gregorian calendar and INTERVAL.
func (r Rule) cycleDays() int64 {
	const days = 146097
	periods := [...]int64{400, 4800, days / 7, days, days * 24, days * 1440}
	n := int64(r.options.Interval)
	a, b := n, periods[r.options.Freq]
	for b != 0 {
		a, b = b, a%b
	}
	return days * (n / a)
}

// scan converts wall-clock candidates to instants before charging COUNT.
// A repeated wall time is delivered only once, even if BYSETPOS overlaps.
func (r Rule) scan(from, decision time.Time) (latest, next time.Time, err error) {
	if from.Year() > 9999 {
		return
	}
	opt := r.options
	opt.Dtstart = r.anchor(from)
	series, e := rrule.NewRRule(opt)
	if e != nil {
		return latest, next, invalid("invalid RRULE")
	}
	iterate := series.Iterator()
	previousWall := from
	count := 0
	cycle := r.cycleDays()
	for {
		t, ok := iterate()
		if !ok || t.Year() > 9999 {
			break
		}
		if t.Before(from) {
			continue
		}
		if !r.until.IsZero() && t.Unix() >= r.until.Unix()+86400 {
			break
		}
		value, valid := instant(t, r.Location)
		if !valid {
			if t.Unix()-previousWall.Unix() > cycle*86400 {
				break
			}
			continue
		}
		if !latest.IsZero() && !value.After(latest) {
			continue
		}
		previousWall = t
		if value.Year() > 9999 || !r.until.IsZero() && value.After(r.until) {
			break
		}
		if value.After(decision) {
			next = value
			break
		}
		latest = value
		count++
		if count == r.count {
			break
		}
	}
	return
}

// Window keeps the committed floor, including a saved instant that updated
// zone data would no longer produce. A zero floor requests only a successor.
func (r Rule) Window(floor, decision time.Time) (latest, next time.Time, err error) {
	if decision.Year() < 1 || decision.Year() > 9999 || !floor.IsZero() && decision.Before(floor) {
		return latest, next, invalid("Recurrence decision must be representable and at or after its committed target")
	}
	if r.count > 0 {
		latest, next, err = r.scan(r.start, decision)
		return later(latest, floor), next, err
	}
	if floor.IsZero() {
		if !r.until.IsZero() && !decision.Before(r.until) {
			return
		}
		return r.scan(wall(decision.In(r.Location)), decision)
	}
	bound := decision
	if !r.until.IsZero() && r.until.Before(bound) {
		bound = r.until
	}
	stop := wall(bound.In(r.Location))
	saved := wall(floor.In(r.Location))
	for days := 2; ; days *= 2 {
		from := later(saved, stop.AddDate(0, 0, -days))
		latest, next, err = r.scan(from, decision)
		if err != nil || !latest.IsZero() || from.Equal(saved) {
			return later(latest, floor), next, err
		}
	}
}
