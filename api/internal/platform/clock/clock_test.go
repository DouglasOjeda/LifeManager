package clock

import (
	"testing"
	"time"
)

func TestToday(t *testing.T) {
	t.Parallel()
	chicago, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		now  time.Time
		want string
	}{
		// 03:30 UTC on Dec 20 is still Dec 19 in Chicago.
		{"evening in Chicago is the next day in UTC", time.Date(2026, 12, 20, 3, 30, 0, 0, time.UTC).In(chicago), "2026-12-19"},
		{"midday", time.Date(2026, 12, 19, 12, 0, 0, 0, chicago), "2026-12-19"},
		{"just after midnight", time.Date(2027, 1, 1, 0, 0, 1, 0, chicago), "2027-01-01"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := Today(Fixed(tt.now))
			if s := got.Format(time.DateOnly); s != tt.want {
				t.Errorf("Today = %s, want %s", s, tt.want)
			}
			if got.Location() != time.UTC || got.Hour() != 0 {
				t.Errorf("Today = %v, want midnight UTC", got)
			}
		})
	}
}

func TestSystemUsesLocation(t *testing.T) {
	t.Parallel()
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	if got := NewSystem(tokyo).Now().Location(); got != tokyo {
		t.Errorf("location = %v, want %v", got, tokyo)
	}
}
