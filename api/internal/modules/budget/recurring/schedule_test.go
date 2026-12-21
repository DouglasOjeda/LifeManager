package recurring

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

func d(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func dp(s string) *time.Time {
	t := d(s)
	return &t
}

func dates(ts []time.Time) string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.Format(time.DateOnly)
	}
	return strings.Join(out, " ")
}

func monthly(day int, start string) Schedule {
	return Schedule{Cadence: store.RecurringCadenceMonthly, Day: day, StartsOn: d(start)}
}

func yearly(month time.Month, day int, start string) Schedule {
	return Schedule{Cadence: store.RecurringCadenceYearly, Month: month, Day: day, StartsOn: d(start)}
}

func TestDueIn(t *testing.T) {
	t.Parallel()
	tests := []struct {
		year  int
		month time.Month
		day   int
		want  string
	}{
		{2026, time.January, 31, "2026-01-31"},
		{2026, time.February, 31, "2026-02-28"},
		{2028, time.February, 31, "2028-02-29"}, // leap year
		{2028, time.February, 29, "2028-02-29"},
		{2027, time.February, 29, "2027-02-28"},
		{2100, time.February, 29, "2100-02-28"}, // divisible by 100, not a leap year
		{2000, time.February, 30, "2000-02-29"}, // divisible by 400, a leap year
		{2026, time.April, 31, "2026-04-30"},
		{2026, time.April, 30, "2026-04-30"},
		{2026, time.December, 31, "2026-12-31"},
		{2026, time.June, 1, "2026-06-01"},
	}
	for _, tt := range tests {
		if got := dueIn(tt.year, tt.month, tt.day).Format(time.DateOnly); got != tt.want {
			t.Errorf("dueIn(%d, %s, %d) = %s, want %s", tt.year, tt.month, tt.day, got, tt.want)
		}
	}
}

func TestDueDates(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		s       Schedule
		from    string
		through string
		limit   int
		want    string
	}{
		{
			name: "monthly on the 31st through a non leap February",
			s:    monthly(31, "2026-01-01"), from: "2026-01-01", through: "2026-05-31", limit: 24,
			want: "2026-01-31 2026-02-28 2026-03-31 2026-04-30 2026-05-31",
		},
		{
			name: "monthly on the 31st through a leap February",
			s:    monthly(31, "2028-01-01"), from: "2028-01-01", through: "2028-03-31", limit: 24,
			want: "2028-01-31 2028-02-29 2028-03-31",
		},
		{
			name: "monthly on the 30th in February clamps, then goes back to the 30th",
			s:    monthly(30, "2027-01-01"), from: "2027-01-31", through: "2027-03-30", limit: 24,
			want: "2027-02-28 2027-03-30",
		},
		{
			name: "start mid month: the start month's date has passed",
			s:    monthly(10, "2026-03-15"), from: "2026-03-15", through: "2026-06-09", limit: 24,
			want: "2026-04-10 2026-05-10",
		},
		{
			name: "start mid month: the start month's date is still ahead",
			s:    monthly(20, "2026-03-15"), from: "2026-03-15", through: "2026-05-20", limit: 24,
			want: "2026-03-20 2026-04-20 2026-05-20",
		},
		{
			name: "start on the due date counts it",
			s:    monthly(15, "2026-03-15"), from: "2026-03-15", through: "2026-03-15", limit: 24,
			want: "2026-03-15",
		},
		{
			name: "from before the start is moved to the start",
			s:    monthly(1, "2026-03-02"), from: "2026-01-01", through: "2026-05-01", limit: 24,
			want: "2026-04-01 2026-05-01",
		},
		{
			name: "from the day after the last occurrence",
			s:    monthly(1, "2025-01-01"), from: "2026-11-02", through: "2026-12-15", limit: 24,
			want: "2026-12-01",
		},
		{
			name: "end date stops it, inclusive",
			s:    Schedule{Cadence: store.RecurringCadenceMonthly, Day: 5, StartsOn: d("2026-01-01"), EndsOn: dp("2026-03-05")},
			from: "2026-01-01", through: "2026-12-31", limit: 24,
			want: "2026-01-05 2026-02-05 2026-03-05",
		},
		{
			name: "end date the day before a due date",
			s:    Schedule{Cadence: store.RecurringCadenceMonthly, Day: 5, StartsOn: d("2026-01-01"), EndsOn: dp("2026-03-04")},
			from: "2026-01-01", through: "2026-12-31", limit: 24,
			want: "2026-01-05 2026-02-05",
		},
		{
			name: "end date before from gives nothing",
			s:    Schedule{Cadence: store.RecurringCadenceMonthly, Day: 5, StartsOn: d("2026-01-01"), EndsOn: dp("2026-03-04")},
			from: "2026-04-01", through: "2026-12-31", limit: 24,
			want: "",
		},
		{
			name: "through before from gives nothing",
			s:    monthly(5, "2026-01-01"), from: "2026-06-01", through: "2026-05-31", limit: 24,
			want: "",
		},
		{
			name: "across a year end",
			s:    monthly(15, "2026-01-01"), from: "2026-11-16", through: "2027-02-15", limit: 24,
			want: "2026-12-15 2027-01-15 2027-02-15",
		},
		{
			name: "catch up cap keeps the oldest",
			s:    monthly(1, "2020-01-01"), from: "2020-01-01", through: "2026-12-15", limit: 24,
			want: "2020-01-01 2020-02-01 2020-03-01 2020-04-01 2020-05-01 2020-06-01 2020-07-01 2020-08-01 " +
				"2020-09-01 2020-10-01 2020-11-01 2020-12-01 2021-01-01 2021-02-01 2021-03-01 2021-04-01 " +
				"2021-05-01 2021-06-01 2021-07-01 2021-08-01 2021-09-01 2021-10-01 2021-11-01 2021-12-01",
		},
		{
			name: "the next run carries on after the cap",
			s:    monthly(1, "2020-01-01"), from: "2021-12-02", through: "2022-03-15", limit: 24,
			want: "2022-01-01 2022-02-01 2022-03-01",
		},
		{
			name: "zero limit gives nothing",
			s:    monthly(1, "2026-01-01"), from: "2026-01-01", through: "2026-12-31", limit: 0,
			want: "",
		},
		{
			name: "yearly on Feb 29 through leap and non leap years",
			s:    yearly(time.February, 29, "2027-01-01"), from: "2027-01-01", through: "2030-12-31", limit: 24,
			want: "2027-02-28 2028-02-29 2029-02-28 2030-02-28",
		},
		{
			name: "yearly starting after this year's date waits a year",
			s:    yearly(time.March, 10, "2026-03-11"), from: "2026-03-11", through: "2028-03-10", limit: 24,
			want: "2027-03-10 2028-03-10",
		},
		{
			name: "yearly on the 31st of a 30 day month",
			s:    yearly(time.September, 31, "2026-01-01"), from: "2026-01-01", through: "2027-12-31", limit: 24,
			want: "2026-09-30 2027-09-30",
		},
		{
			name: "yearly with an end date",
			s:    Schedule{Cadence: store.RecurringCadenceYearly, Month: time.June, Day: 1, StartsOn: d("2020-01-01"), EndsOn: dp("2022-06-01")},
			from: "2020-01-01", through: "2026-12-31", limit: 24,
			want: "2020-06-01 2021-06-01 2022-06-01",
		},
		{
			name: "yearly catch up cap",
			s:    yearly(time.January, 1, "2000-01-01"), from: "2000-01-01", through: "2100-12-31", limit: 3,
			want: "2000-01-01 2001-01-01 2002-01-01",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := tt.s.DueDates(d(tt.from), d(tt.through), tt.limit)
			if dates(got) != tt.want {
				t.Errorf("DueDates = %q\nwant        %q", dates(got), tt.want)
			}
			if !slices.IsSortedFunc(got, func(a, b time.Time) int { return a.Compare(b) }) {
				t.Errorf("not oldest first: %s", dates(got))
			}
		})
	}
}

func TestNext(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		s      Schedule
		from   string
		want   string
		wantOK bool
	}{
		{"monthly, later this month", monthly(20, "2026-01-01"), "2026-12-15", "2026-12-20", true},
		{"monthly, due today", monthly(15, "2026-01-01"), "2026-12-15", "2026-12-15", true},
		{"monthly, next month", monthly(1, "2026-01-01"), "2026-12-15", "2027-01-01", true},
		{"monthly on the 31st into February", monthly(31, "2026-01-01"), "2027-02-01", "2027-02-28", true},
		{"not started yet", monthly(1, "2027-03-15"), "2026-12-15", "2027-04-01", true},
		{"yearly, next year", yearly(time.March, 1, "2020-01-01"), "2026-12-15", "2027-03-01", true},
		{"yearly Feb 29 lands on Feb 28", yearly(time.February, 29, "2020-01-01"), "2026-12-15", "2027-02-28", true},
		{
			"ended", Schedule{Cadence: store.RecurringCadenceMonthly, Day: 1, StartsOn: d("2026-01-01"), EndsOn: dp("2026-12-01")},
			"2026-12-15", "", false,
		},
		{
			"ends after the next date", Schedule{Cadence: store.RecurringCadenceMonthly, Day: 1, StartsOn: d("2026-01-01"), EndsOn: dp("2027-01-01")},
			"2026-12-15", "2027-01-01", true,
		},
	}
	for _, tt := range tests {
		got, ok := tt.s.Next(d(tt.from))
		if ok != tt.wantOK || (ok && got.Format(time.DateOnly) != tt.want) {
			t.Errorf("%s: Next = %s %v, want %s %v", tt.name, got.Format(time.DateOnly), ok, tt.want, tt.wantOK)
		}
	}
}
