package takwim

import (
	"strings"
	"testing"
)

// schoolDates lists the dates of the days with school as "03-02 03-03", then after a bar the others with why.
func schoolDates(days []Day) string {
	var school, off []string
	for _, d := range days {
		switch {
		case d.School():
			school = append(school, d.Date.Format("01-02"))
		case d.Holiday != "":
			off = append(off, d.Date.Format("01-02")+" "+d.Holiday)
		default:
			off = append(off, d.Date.Format("01-02")+" closed")
		}
	}
	return strings.Join(school, " ") + " | " + strings.Join(off, ", ")
}

func TestWeekDaysAreTheGroupsSchoolDaysLessHolidaysAndThePublicHolidaysOfTheTeachersState(t *testing.T) {
	year := Takwim{
		Group:    GroupB,
		Terms:    []Range{rng("2026-01-07", "2026-03-20"), rng("2026-03-30", "2026-04-10")}, // term 1 starts on a Wednesday
		Holidays: []Range{rng("2026-03-21", "2026-03-29")},
		Public: []PublicHoliday{
			{Date: day("2026-03-04"), Name: "Hari Contoh", States: []string{"selangor"}},
			{Date: day("2026-03-05"), Name: "Hari Johor", States: []string{"johor", "sabah"}},
		},
	}
	for _, c := range []struct{ name, state, date, want string }{
		{"a state's own public holiday", "selangor", "2026-03-02", "03-02 03-03 03-05 03-06 | 03-04 Hari Contoh"},
		{"another state's is a school day", "johor", "2026-03-02", "03-02 03-03 03-04 03-06 | 03-05 Hari Johor"},
		{"any day of the week gives the week", "selangor", "2026-03-06", "03-02 03-03 03-05 03-06 | 03-04 Hari Contoh"},
		{"a weekend gives the next week", "selangor", "2026-03-07", "03-09 03-10 03-11 03-12 03-13 | "},
		{"a term starting mid-week has school from its start", "selangor", "2026-01-05", "01-07 01-08 01-09 | 01-05 closed, 01-06 closed"},
		{"a week of school holiday has none", "selangor", "2026-03-23", " | 03-23 closed, 03-24 closed, 03-25 closed, 03-26 closed, 03-27 closed"},
		{"a week outside every term has none", "selangor", "2026-05-04", " | 05-04 closed, 05-05 closed, 05-06 closed, 05-07 closed, 05-08 closed"},
		{"a term ending on a Friday has school to its end", "selangor", "2026-04-06", "04-06 04-07 04-08 04-09 04-10 | "},
	} {
		if got := schoolDates(year.WeekDays(c.state, day(c.date))); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestWithNoTermsWeekDaysAreEveryDayOfTheGroupsSchoolWeek(t *testing.T) {
	b := Takwim{Year: 2026, Group: GroupB}
	if got, want := schoolDates(b.WeekDays("selangor", day("2026-03-04"))), "03-02 03-03 03-04 03-05 03-06 | "; got != want {
		t.Errorf("Group B: got %q, want %q", got, want)
	}
	a := Takwim{Year: 2026, Group: GroupA}
	if got, want := schoolDates(a.WeekDays("kedah", day("2026-03-04"))), "03-01 03-02 03-03 03-04 03-05 | "; got != want {
		t.Errorf("Group A: got %q, want %q", got, want)
	}
}
