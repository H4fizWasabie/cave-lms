package app

import (
	"testing"
	"time"
)

func TestTheFifteenReportsFollowTheSchedule(t *testing.T) {
	t.Parallel()
	due := []int{7, 14, 21, 28, 30, 37, 44, 51, 58, 60, 67, 74, 81, 88, 90}
	from := []int{1, 8, 15, 22, 1, 31, 38, 45, 52, 31, 61, 68, 75, 82, 61}
	opens := []int{1, 8, 15, 22, 29, 31, 38, 45, 52, 59, 61, 68, 75, 82, 89}
	for i := range reportCount {
		r := scheduledReport(i + 1)
		book, week := i/5+1, (i+1)%5
		if r.Number != i+1 || r.Book != book || r.Week != week || r.From != from[i] || r.To != due[i] || r.Opens != opens[i] || r.Due != due[i] {
			t.Errorf("report %d = %+v, want Pupil workbook %d, week %d, Days %d to %d, open from %d", i+1, r, book, week, from[i], due[i], opens[i])
		}
	}
}

func TestTheReportsOfTheDayAreTheOnesBeingWorkedOn(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ day, current, next int }{
		{0, 1, 1}, {1, 1, 1}, {7, 1, 2}, {8, 2, 2}, {28, 4, 5}, {29, 5, 5}, {30, 5, 6},
		{31, 6, 6}, {59, 10, 10}, {60, 10, 11}, {61, 11, 11}, {88, 14, 15}, {89, 15, 15},
		{90, 15, 0}, {91, 15, 0}, {97, 15, 0}, {98, 15, 0},
	} {
		if current, next := currentReport(c.day), nextReport(c.day); current != c.current || next != c.next {
			t.Errorf("Day %d: current %d, next %d; want %d, %d", c.day, current, next, c.current, c.next)
		}
	}
}

func TestAReportsStatus(t *testing.T) {
	t.Parallel()
	week2, closing := scheduledReport(2), scheduledReport(5)
	for _, c := range []struct {
		name              string
		r                 scheduled
		from, left, today int
		saved, submitted  bool
		want              string
	}{
		{"the day before it opens", week2, 1, 0, 7, false, false, reportNotYet},
		{"its first day", week2, 1, 0, 8, false, false, reportOpen},
		{"its due day", week2, 1, 0, 14, false, false, reportOpen},
		{"the day after", week2, 1, 0, 15, false, false, reportOverdue},
		{"a draft on its due day", week2, 1, 0, 14, true, false, reportDraft},
		{"a draft after it", week2, 1, 0, 15, true, false, reportOverdue},
		{"submitted, whenever", week2, 1, 0, 60, true, true, reportSubmitted},
		{"joined on its last day", week2, 14, 0, 14, false, false, reportOpen},
		{"joined the day after", week2, 15, 0, 14, false, false, reportNotNeeded},
		{"left on its first day", week2, 1, 8, 20, false, false, reportOverdue},
		{"left the day before", week2, 1, 7, 20, true, false, reportNotNeeded},
		{"a closing report on Day 28", closing, 1, 0, 28, false, false, reportNotYet},
		{"a closing report on Day 29", closing, 1, 0, 29, false, false, reportOpen},
		{"a closing report on Day 31", closing, 1, 0, 31, false, false, reportOverdue},
		{"a closing report counts the whole book", closing, 1, 10, 31, false, false, reportOverdue},
		{"joined after the book", closing, 31, 0, 40, false, false, reportNotNeeded},
		{"a baseline before the start", baselineReport(1), 1, 0, 0, false, false, reportOpen},
		{"a baseline on Day 1", baselineReport(1), 1, 0, 1, false, false, reportOverdue},
		{"a late joiner's baseline the day before", baselineReport(20), 20, 0, 19, true, false, reportDraft},
		{"a late joiner's baseline on the day", baselineReport(20), 20, 0, 20, false, false, reportOverdue},
	} {
		if got := c.r.status(c.from, c.left, c.today, c.saved, c.submitted); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestAWorkbookClosesSevenDaysAfterItsLastDay(t *testing.T) {
	t.Parallel()
	for book, last := range map[int]int{1: 37, 2: 67, 3: 97} {
		if lastEditDay(book) != last || !bookOpen(book, last) || bookOpen(book, last+1) {
			t.Errorf("Pupil workbook %d is not open through Day %d only", book, last)
		}
	}
	// Day 97 is 97 days on, which cohortDay must say past Day 90.
	starts := time.Date(2027, time.March, 1, 0, 0, 0, 0, time.UTC)
	at := dayDate(starts, 97)
	midnight := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, malaysia)
	if day, _ := cohortDay(starts, midnight); day != 97 {
		t.Errorf("Day %d, want 97", day)
	}
	if day, _ := cohortDay(starts, midnight.Add(-time.Second)); day != 96 {
		t.Errorf("Day %d, want 96", day)
	}
}

func TestAPupilsStatus(t *testing.T) {
	t.Parallel()
	all := func(int) bool { return true }
	none := func(int) bool { return false }
	but := func(missing int) func(int) bool { return func(n int) bool { return n != missing } }
	for _, c := range []struct {
		name              string
		from, left, today int
		submitted         func(int) bool
		want              string
	}{
		{"before the start", 1, 0, 0, none, pupilActive},
		{"Day 97", 1, 0, 97, none, pupilActive},
		{"Day 98 with all", 1, 0, 98, all, pupilCompleted},
		{"Day 98 with one missing", 1, 0, 98, but(15), pupilIncomplete},
		{"Day 98, the missing one not needed", 8, 0, 98, but(1), pupilCompleted},
		{"the last day of one who leaves", 1, 40, 40, none, pupilActive},
		{"the day after", 1, 40, 41, none, pupilLeft},
		{"one who left stays Left", 1, 40, 120, all, pupilLeft},
	} {
		if got := pupilStatus(c.from, c.left, c.today, c.submitted); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestTheRatesAreOfTheMarkedDaysRoundedHalfUp(t *testing.T) {
	t.Parallel()
	c := countDays(map[int]string{1: "on_day", 2: "on_day", 3: "late", 4: "on_day", 5: "missed", 8: "on_day"}, 1, 7)
	if c != (dayCounts{OnDay: 3, Late: 1, Missed: 1, Unmarked: 2}) || c.Marked() != 5 || c.Completion() != 80 || c.Consistency() != 60 {
		t.Errorf("counts %+v, completion %d, consistency %d", c, c.Completion(), c.Consistency())
	}
	if none := countDays(nil, 1, 7); none.Unmarked != 7 || none.Completion() != 0 || none.Consistency() != 0 {
		t.Errorf("no marks: %+v", none)
	}
	if empty := countDays(nil, 8, 7); empty != (dayCounts{}) {
		t.Errorf("no days: %+v", empty)
	}
	for _, p := range []struct{ n, of, want int }{{6, 7, 86}, {5, 7, 71}, {1, 8, 13}, {3, 8, 38}, {1, 3, 33}, {2, 3, 67}, {1, 200, 1}, {0, 7, 0}, {7, 7, 100}, {1, 0, 0}} {
		if got := percent(p.n, p.of); got != p.want {
			t.Errorf("percent(%d, %d) = %d, want %d", p.n, p.of, got, p.want)
		}
	}
}
