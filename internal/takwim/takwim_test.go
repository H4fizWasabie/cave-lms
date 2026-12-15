package takwim

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func day(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func rng(start, end string) Range { return Range{day(start), day(end)} }

// shown writes each week as "M<number>/t<term> <start>..<end>", so a whole year reads as one list.
func shown(weeks []Week) []string {
	var out []string
	for _, w := range weeks {
		out = append(out, fmt.Sprintf("M%d/t%d %s..%s", w.Number, w.Term, w.Start.Format("01-02"), w.End.Format("01-02")))
	}
	return out
}

func expect(t *testing.T, got []Week, want ...string) {
	t.Helper()
	if g, w := strings.Join(shown(got), "\n"), strings.Join(want, "\n"); g != w {
		t.Errorf("weeks:\n%s\nwant:\n%s", g, w)
	}
}

func TestGroupBWeeksRunMondayToFridayFromTheTermStart(t *testing.T) {
	// 2026-01-05 is a Monday.
	got := Weeks(Takwim{Group: GroupB, Terms: []Range{rng("2026-01-05", "2026-01-23")}})
	expect(t, got, "M1/t1 01-05..01-09", "M2/t1 01-12..01-16", "M3/t1 01-19..01-23")
}

func TestGroupAWeeksRunSundayToThursday(t *testing.T) {
	// 2026-01-04 is a Sunday.
	got := Weeks(Takwim{Group: GroupA, Terms: []Range{rng("2026-01-04", "2026-01-22")}})
	expect(t, got, "M1/t1 01-04..01-08", "M2/t1 01-11..01-15", "M3/t1 01-18..01-22")
}

func TestAWholeWeekOfSchoolHolidayIsSkippedAndNumberingCarriesOn(t *testing.T) {
	got := Weeks(Takwim{
		Group:    GroupB,
		Terms:    []Range{rng("2026-01-05", "2026-02-06")},
		Holidays: []Range{rng("2026-01-17", "2026-01-25")}, // Saturday to Sunday round the week of 19 January
	})
	expect(t, got, "M1/t1 01-05..01-09", "M2/t1 01-12..01-16", "M3/t1 01-26..01-30", "M4/t1 02-02..02-06")
}

func TestAHolidayInGroupAIsMeasuredAgainstSundayToThursday(t *testing.T) {
	// Sunday 18 to Thursday 22 January is a whole Group A week; Friday and Saturday are not school days.
	got := Weeks(Takwim{
		Group:    GroupA,
		Terms:    []Range{rng("2026-01-04", "2026-02-05")},
		Holidays: []Range{rng("2026-01-18", "2026-01-22")},
	})
	expect(t, got, "M1/t1 01-04..01-08", "M2/t1 01-11..01-15", "M3/t1 01-25..01-29", "M4/t1 02-01..02-05")
}

func TestAWeekWithSomeSchoolDaysLeftStillCounts(t *testing.T) {
	got := Weeks(Takwim{
		Group:    GroupB,
		Terms:    []Range{rng("2026-01-05", "2026-01-16")},
		Holidays: []Range{rng("2026-01-14", "2026-01-16")}, // Wednesday to Friday
	})
	expect(t, got, "M1/t1 01-05..01-09", "M2/t1 01-12..01-16")
}

func TestPublicHolidaysNeverSkipAWeek(t *testing.T) {
	got := Weeks(Takwim{
		Group:  GroupB,
		Terms:  []Range{rng("2026-01-05", "2026-01-16")},
		Public: []PublicHoliday{{Date: day("2026-01-12"), Name: "x", States: []string{"johor"}}},
	})
	expect(t, got, "M1/t1 01-05..01-09", "M2/t1 01-12..01-16")
}

func TestWeeksAreNumberedOnAcrossTermsInDateOrder(t *testing.T) {
	got := Weeks(Takwim{Group: GroupB, Terms: []Range{
		rng("2026-01-26", "2026-02-06"), // given before the earlier term
		rng("2026-01-05", "2026-01-16"),
	}})
	expect(t, got, "M1/t1 01-05..01-09", "M2/t1 01-12..01-16", "M3/t2 01-26..01-30", "M4/t2 02-02..02-06")
}

func TestATermStartingOrEndingMidWeekCountsItsPartWeeks(t *testing.T) {
	got := Weeks(Takwim{Group: GroupB, Terms: []Range{rng("2026-01-07", "2026-01-14")}}) // Wednesday to Wednesday
	expect(t, got, "M1/t1 01-07..01-09", "M2/t1 01-12..01-14")
}

func TestATermStartingOnAWeekendCountsFromTheNextSchoolWeek(t *testing.T) {
	b := Weeks(Takwim{Group: GroupB, Terms: []Range{rng("2026-01-03", "2026-01-09")}}) // Saturday
	expect(t, b, "M1/t1 01-05..01-09")
	a := Weeks(Takwim{Group: GroupA, Terms: []Range{rng("2026-01-02", "2026-01-08")}}) // Friday
	expect(t, a, "M1/t1 01-04..01-08")
}

func TestNoTermsGiveNoWeeks(t *testing.T) {
	if got := Weeks(Takwim{Group: GroupB}); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestCheckRefusesWhatWeeksCannotCount(t *testing.T) {
	term := rng("2026-01-05", "2026-01-09")
	back := rng("2026-01-09", "2026-01-05")
	for name, tc := range map[string]struct {
		t    Takwim
		want error
	}{
		"no term":            {Takwim{Group: GroupB}, ErrNoTerm},
		"term ends first":    {Takwim{Group: GroupB, Terms: []Range{back}}, ErrRangeOrder},
		"holiday ends first": {Takwim{Group: GroupB, Terms: []Range{term}, Holidays: []Range{back}}, ErrRangeOrder},
		"terms overlap":      {Takwim{Group: GroupB, Terms: []Range{rng("2026-01-05", "2026-01-16"), rng("2026-01-16", "2026-01-23")}}, ErrTermsOverlap},
		"no group":           {Takwim{Terms: []Range{term}}, ErrGroup},
		"term in 2031":       {Takwim{Year: 2026, Group: GroupB, Terms: []Range{rng("2031-01-05", "2031-01-09")}}, ErrTermYear},
		"starts too early":   {Takwim{Year: 2026, Group: GroupB, Terms: []Range{rng("2024-12-30", "2025-01-03")}}, ErrTermYear},
		"ends too late":      {Takwim{Year: 2026, Group: GroupB, Terms: []Range{rng("2026-12-28", "2028-01-07")}}, ErrTermYear},
	} {
		if err := tc.t.Check(); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
	}
	ok := Takwim{Year: 2026, Group: GroupA, Terms: []Range{rng("2026-01-04", "2026-01-08"), rng("2026-01-18", "2026-01-22")}}
	if err := ok.Check(); err != nil {
		t.Errorf("a valid Takwim: %v", err)
	}
	// A session may cross years: it starts in the year before or ends in the year after.
	crossing := Takwim{Year: 2026, Group: GroupB, Terms: []Range{rng("2025-12-29", "2026-03-20"), rng("2026-11-30", "2027-01-08")}}
	if err := crossing.Check(); err != nil {
		t.Errorf("a Takwim whose terms cross years: %v", err)
	}
}

func TestSchoolDaysAreSundayToThursdayInGroupAAndMondayToFridayInGroupB(t *testing.T) {
	a, b := GroupA.SchoolDays(), GroupB.SchoolDays()
	if fmt.Sprint(a) != "[Sunday Monday Tuesday Wednesday Thursday]" || fmt.Sprint(b) != "[Monday Tuesday Wednesday Thursday Friday]" {
		t.Errorf("school days A %v, B %v", a, b)
	}
}

func TestWeekStartIsTheFirstSchoolDayOfTheWeekAndTheNextWeeksOnAWeekend(t *testing.T) {
	// 2026-03-01 is a Sunday; 03-02 a Monday.
	for _, c := range []struct {
		g          Group
		date, want string
	}{
		{GroupB, "2026-03-02", "2026-03-02"}, {GroupB, "2026-03-06", "2026-03-02"}, {GroupB, "2026-03-07", "2026-03-09"}, {GroupB, "2026-03-08", "2026-03-09"},
		{GroupA, "2026-03-01", "2026-03-01"}, {GroupA, "2026-03-05", "2026-03-01"}, {GroupA, "2026-03-06", "2026-03-08"}, {GroupA, "2026-03-07", "2026-03-08"},
	} {
		if got := c.g.WeekStart(day(c.date)); !got.Equal(day(c.want)) {
			t.Errorf("Group %s, %s: week starts %s, want %s", c.g, c.date, got.Format(time.DateOnly), c.want)
		}
	}
}
