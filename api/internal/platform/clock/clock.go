// Package clock tells the app what time and day it is. "Today" anywhere in
// the API is today in APP_TIMEZONE, not in UTC and not on the client.
// Services take a Clock so tests can fix the date.
package clock

import "time"

// Clock gives the current time in the app's time zone.
type Clock interface {
	Now() time.Time
}

// System is the real clock, in loc.
type System struct {
	loc *time.Location
}

// NewSystem returns the real clock in loc.
func NewSystem(loc *time.Location) System {
	return System{loc: loc}
}

// Now returns the current time in the clock's time zone.
func (s System) Now() time.Time { return time.Now().In(s.loc) }

// Fixed is a clock that always says the same time. Tests use it.
type Fixed time.Time

// Now returns the fixed time.
func (f Fixed) Now() time.Time { return time.Time(f) }

// Today returns the calendar date of c.Now() in the clock's time zone, as
// midnight UTC on that date. Dates (DATE columns) carry no zone, and UTC
// midnight keeps date arithmetic free of daylight saving surprises.
func Today(c Clock) time.Time {
	return DateOf(c.Now())
}

// DateOf returns the calendar date of t in t's own location, as midnight
// UTC on that date.
func DateOf(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
