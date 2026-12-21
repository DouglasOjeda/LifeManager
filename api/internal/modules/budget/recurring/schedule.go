package recurring

import (
	"time"

	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

// Schedule is when a rule is due. Dates are midnight UTC, as clock.Today
// and DATE columns give them.
type Schedule struct {
	Cadence store.RecurringCadence
	// Day is 1 to 31. In a shorter month it clamps to the last day, so the
	// 31st is April 30 and February 28 (29 in a leap year).
	Day int
	// Month is 1 to 12 for a yearly rule and unused for a monthly one.
	Month time.Month
	// StartsOn and EndsOn bound the due dates, both inclusive. EndsOn nil
	// means no end.
	StartsOn time.Time
	EndsOn   *time.Time
}

// nextHorizon is how far ahead Next looks. A yearly rule is due at least
// once in any span of a year and a day.
const nextHorizonYears = 2

// dueIn returns the rule's due date in year and month, with Day clamped to
// the month's last day.
func dueIn(year int, month time.Month, day int) time.Time {
	// Day 0 of the next month is the last day of this one.
	last := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	return time.Date(year, month, min(day, last), 0, 0, 0, 0, time.UTC)
}

// DueDates returns the due dates from from through through (both
// inclusive), inside StartsOn and EndsOn, oldest first, and at most limit of
// them.
func (s Schedule) DueDates(from, through time.Time, limit int) []time.Time {
	if from.Before(s.StartsOn) {
		from = s.StartsOn
	}
	if s.EndsOn != nil && s.EndsOn.Before(through) {
		through = *s.EndsOn
	}
	var out []time.Time
	if through.Before(from) || limit <= 0 {
		return out
	}

	switch s.Cadence {
	case store.RecurringCadenceMonthly:
		year, month := from.Year(), from.Month()
		for len(out) < limit {
			d := dueIn(year, month, s.Day)
			if d.After(through) {
				break
			}
			if !d.Before(from) {
				out = append(out, d)
			}
			if month == time.December {
				year, month = year+1, time.January
			} else {
				month++
			}
		}
	case store.RecurringCadenceYearly:
		for year := from.Year(); len(out) < limit; year++ {
			d := dueIn(year, s.Month, s.Day)
			if d.After(through) {
				break
			}
			if !d.Before(from) {
				out = append(out, d)
			}
		}
	}
	return out
}

// Next returns the first due date on or after from, and false when there is
// none (the rule ends before it).
func (s Schedule) Next(from time.Time) (time.Time, bool) {
	if from.Before(s.StartsOn) {
		from = s.StartsOn
	}
	d := s.DueDates(from, from.AddDate(nextHorizonYears, 0, 0), 1)
	if len(d) == 0 {
		return time.Time{}, false
	}
	return d[0], true
}
