// Package takwim counts the School weeks of a Takwim: KPM's calendar of one school year for one state group.
// Dates are calendar dates: a time.Time at midnight UTC, as time.Parse(time.DateOnly, ...) gives.
package takwim

import (
	"errors"
	"slices"
	"time"
)

// Group is a state group: A is Kedah, Kelantan and Terengganu, whose school week is Sunday to Thursday; B is every other
// state, Monday to Friday.
type Group string

const (
	GroupA Group = "A"
	GroupB Group = "B"
)

// schoolDays is how many days a School week has.
const schoolDays = 5

// firstDay is the day a School week starts on.
func (g Group) firstDay() time.Weekday {
	if g == GroupA {
		return time.Sunday
	}
	return time.Monday
}

// SchoolDays are the weekdays of a School week in order: Sunday to Thursday in Group A, Monday to Friday in Group B.
func (g Group) SchoolDays() []time.Weekday {
	days := make([]time.Weekday, schoolDays)
	for i := range days {
		days[i] = (g.firstDay() + time.Weekday(i)) % 7
	}
	return days
}

// WeekStart is the first school day of the School week d falls in, or of the next one when d is on a weekend.
func (g Group) WeekStart(d time.Time) time.Time {
	offset := (int(d.Weekday()) - int(g.firstDay()) + 7) % 7
	if offset >= schoolDays {
		return d.AddDate(0, 0, 7-offset)
	}
	return d.AddDate(0, 0, -offset)
}

// Range is a run of days, both ends included.
type Range struct{ Start, End time.Time }

// PublicHoliday is a day off in the states it names; States are the keys the app uses for them.
type PublicHoliday struct {
	Date   time.Time
	Name   string
	States []string
}

// Takwim is one school year's calendar for one group: its terms, its school holidays and its public holidays.
type Takwim struct {
	Year     int
	Group    Group
	Terms    []Range
	Holidays []Range
	Public   []PublicHoliday
}

// Week is one numbered School week: Number runs from 1 across the whole year, Term is the 1-based term it falls in,
// and Start and End are its first and last school day, cut to the term where the term starts or ends mid-week.
type Week struct {
	Number, Term int
	Start, End   time.Time
}

// Weeks is the Takwim's School weeks in date order. A week counts from its term's start, and is skipped, taking no number,
// when every one of its school days is a school holiday; a public holiday never skips a week, as it is a day off in some
// states only. A Takwim that fails Check gives weeks no one should rely on.
func Weeks(t Takwim) []Week {
	terms := slices.SortedFunc(slices.Values(t.Terms), func(a, b Range) int { return a.Start.Compare(b.Start) })
	var weeks []Week
	for i, term := range terms {
		for start := t.schoolWeekFrom(term.Start); !start.After(term.End); start = start.AddDate(0, 0, 7) {
			w := Week{Term: i + 1, Start: laterOf(start, term.Start), End: earlierOf(start.AddDate(0, 0, schoolDays-1), term.End)}
			if !t.onSchoolHoliday(w) {
				w.Number = len(weeks) + 1
				weeks = append(weeks, w)
			}
		}
	}
	return weeks
}

// schoolWeekFrom is the first day of the School week d falls in, or of the next one when d is on a weekend.
func (t Takwim) schoolWeekFrom(d time.Time) time.Time { return t.Group.WeekStart(d) }

// onSchoolHoliday reports whether every day of w is within a school holiday.
func (t Takwim) onSchoolHoliday(w Week) bool {
	for d := w.Start; !d.After(w.End); d = d.AddDate(0, 0, 1) {
		if !slices.ContainsFunc(t.Holidays, func(h Range) bool { return !d.Before(h.Start) && !d.After(h.End) }) {
			return false
		}
	}
	return true
}

func laterOf(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earlierOf(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// What Check refuses.
var (
	ErrGroup        = errors.New("takwim: group is not A or B")
	ErrNoTerm       = errors.New("takwim: no term")
	ErrRangeOrder   = errors.New("takwim: a term or school holiday ends before it starts")
	ErrTermsOverlap = errors.New("takwim: two terms overlap")
	ErrTermYear     = errors.New("takwim: a term starts more than a year before the Takwim's year or ends more than a year after it")
)

// Check reports why Weeks cannot count the Takwim, or nil.
func (t Takwim) Check() error {
	if t.Group != GroupA && t.Group != GroupB {
		return ErrGroup
	}
	if len(t.Terms) == 0 {
		return ErrNoTerm
	}
	for _, r := range slices.Concat(t.Terms, t.Holidays) {
		if r.End.Before(r.Start) {
			return ErrRangeOrder
		}
	}
	terms := slices.SortedFunc(slices.Values(t.Terms), func(a, b Range) int { return a.Start.Compare(b.Start) })
	for i := 1; i < len(terms); i++ {
		if !terms[i].Start.After(terms[i-1].End) {
			return ErrTermsOverlap
		}
	}
	for _, term := range terms { // KPM's sessions have crossed years, but never by more than the one on each side
		if term.Start.Year() < t.Year-1 || term.End.Year() > t.Year+1 {
			return ErrTermYear
		}
	}
	return nil
}
