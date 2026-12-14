package takwim

import (
	"slices"
	"time"
)

// Day is one weekday of a School week: Closed when the Takwim has no term on it or a school holiday covers it, and Holiday
// the name of the public holiday of the Teacher's state that falls on it, if any.
type Day struct {
	Date    time.Time
	Closed  bool
	Holiday string
}

// School reports whether there is school on the day.
func (d Day) School() bool { return !d.Closed && d.Holiday == "" }

// WeekDays are the group's school days of the School week d falls in (the next one when d is on a weekend), in order, each
// saying whether a Teacher in state, a key of States, has school on it. This is the one place that answers which days of a
// week have school for a Teacher: the portal's weeks and their Slots, and later a Teacher's Days off, ask here.
// A Takwim with no terms is none entered yet: every day is a school day, with no holidays.
func (t Takwim) WeekDays(state string, d time.Time) []Day {
	start := t.Group.WeekStart(d)
	days := make([]Day, schoolDays)
	for i := range days {
		date := start.AddDate(0, 0, i)
		days[i] = Day{Date: date}
		if len(t.Terms) == 0 {
			continue
		}
		days[i].Closed = !slices.ContainsFunc(t.Terms, func(r Range) bool { return r.has(date) }) ||
			slices.ContainsFunc(t.Holidays, func(r Range) bool { return r.has(date) })
		if p := slices.IndexFunc(t.Public, func(h PublicHoliday) bool { return h.Date.Equal(date) && slices.Contains(h.States, state) }); p >= 0 {
			days[i].Holiday = t.Public[p].Name
		}
	}
	return days
}

// has reports whether date is within the range.
func (r Range) has(date time.Time) bool { return !date.Before(r.Start) && !date.After(r.End) }
