package app

import (
	"testing"
	"time"
)

func TestACohortsDayAndPhaseFollowItsStartDateInMalaysiaTime(t *testing.T) {
	t.Parallel()
	starts := time.Date(2027, time.March, 1, 0, 0, 0, 0, time.UTC) // as a date column is read
	// at is midnight in Malaysia at the start of the n-th day of the track, Day 1 being the start date.
	at := func(n int) time.Time { return time.Date(2027, time.March, n, 0, 0, 0, 0, malaysia) }
	for _, c := range []struct {
		name       string
		now        time.Time
		day, phase int
	}{
		{"the last second before the start", at(1).Add(-time.Second), 0, 0},
		{"Malaysia midnight of the start date, still the day before in UTC", at(1), 1, 1},
		{"the end of Day 1", at(2).Add(-time.Second), 1, 1},
		{"Day 2", at(2), 2, 1},
		{"Day 30", at(31).Add(-time.Second), 30, 1},
		{"Day 31", at(31), 31, 2},
		{"Day 60", at(61).Add(-time.Second), 60, 2},
		{"Day 61", at(61), 61, 3},
		{"Day 90", at(91).Add(-time.Second), 90, 3},
		{"ended", at(91), 91, 0},
	} {
		if day, phase := cohortDay(starts, c.now.UTC()); day != c.day || phase != c.phase {
			t.Errorf("%s: Day %d, Phase %d; want Day %d, Phase %d", c.name, day, phase, c.day, c.phase)
		}
	}
}
