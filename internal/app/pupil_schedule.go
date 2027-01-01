package app

import "time"

// ADAM 6M's calendar, as pure functions. Days are the Cohort's, Day 1 being its start date (cohortDay). A Pupil workbook
// covers phaseDays of them and has five reports: four weekly and a closing one.
const (
	reportCount  = 15
	reportsABook = 5
	graceDays    = 7 // a Pupil workbook's records stay open to the teacher this long after its last day
)

// The status of one report of one pupil; the words are the catalog keys "pupils.report.<code>".
const (
	reportNotNeeded = "not_needed"
	reportNotYet    = "not_yet"
	reportOpen      = "open"
	reportDraft     = "draft"
	reportSubmitted = "submitted"
	reportOverdue   = "overdue"
)

// The status of a pupil, worked out and never stored; the words are the catalog keys "pupils.status.<code>".
const (
	pupilActive     = "active"
	pupilLeft       = "left"
	pupilCompleted  = "completed"
	pupilIncomplete = "incomplete"
)

// scheduled is one report on the calendar.
type scheduled struct {
	Number, Book int
	Week         int // 1 to 4, 0 for a closing report
	From, To     int // the days it counts: its week, or the whole Pupil workbook for a closing report
	Opens, Due   int // it can be written from Opens, and is due on Due
}

// scheduledReport is report number, 1 to reportCount.
func scheduledReport(number int) scheduled {
	book, week := (number-1)/reportsABook+1, (number-1)%reportsABook+1
	before := phaseDays * (book - 1)
	if week < reportsABook {
		from, to := before+7*(week-1)+1, before+7*week
		return scheduled{Number: number, Book: book, Week: week, From: from, To: to, Opens: from, Due: to}
	}
	to := before + phaseDays
	return scheduled{Number: number, Book: book, From: before + 1, To: to, Opens: to - 1, Due: to}
}

// baselineReport is the character baseline of a pupil whose first day is fromDay: it may be written at any time and is
// due the day before.
func baselineReport(fromDay int) scheduled {
	return scheduled{From: fromDay, To: fromDay, Due: fromDay - 1}
}

// counted are the days of r the pupil takes part in, first to last; first is after last when there are none. leftDay
// is 0 for a pupil who has not left.
func (r scheduled) counted(fromDay, leftDay int) (first, last int) {
	if leftDay == 0 {
		leftDay = cohortDays
	}
	return max(r.From, fromDay), min(r.To, leftDay)
}

// needed is whether any day of r is one of the pupil's.
func (r scheduled) needed(fromDay, leftDay int) bool {
	first, last := r.counted(fromDay, leftDay)
	return first <= last
}

// status is where the report stands on Day today (0 before the start). saved is whether anything of it is saved.
func (r scheduled) status(fromDay, leftDay, today int, saved, submitted bool) string {
	switch {
	case submitted:
		return reportSubmitted
	case !r.needed(fromDay, leftDay):
		return reportNotNeeded
	case today > r.Due:
		return reportOverdue
	case saved:
		return reportDraft
	case today >= r.Opens:
		return reportOpen
	}
	return reportNotYet
}

// lastEditDay is the last day on which the teacher may write Pupil workbook book's records; after it only the Admin.
func lastEditDay(book int) int { return book*phaseDays + graceDays }

// bookOpen is whether the teacher may still write Pupil workbook book's records on Day today.
func bookOpen(book, today int) bool { return today <= lastEditDay(book) }

// dayDate is the date of Day day of a track starting on startsOn.
func dayDate(startsOn time.Time, day int) time.Time { return startsOn.AddDate(0, 0, day-1) }

// currentReport is the report whose days Day today falls on: the first before Day 1, the last after Day 90. A Pupil workbook's
// Days 29 and 30 belong to its closing report.
func currentReport(today int) int {
	d := min(max(today, 1), cohortDays) - 1
	return d/phaseDays*reportsABook + min(d%phaseDays/7, reportsABook-1) + 1
}

// nextReport is the first report due after Day today, or 0 when every report day has passed.
func nextReport(today int) int {
	for n := 1; n <= reportCount; n++ {
		if scheduledReport(n).Due > today {
			return n
		}
	}
	return 0
}

// pupilStatus is the status on Day today of a pupil with the reports of submitted, by number. One who left stays Left;
// any other is Active until the last Pupil workbook closes, then Completed when every report they needed was submitted. The
// baseline is not one of the 15.
func pupilStatus(fromDay, leftDay, today int, submitted func(number int) bool) string {
	switch {
	case leftDay != 0 && today > leftDay:
		return pupilLeft
	case bookOpen(cohortDays/phaseDays, today):
		return pupilActive
	}
	for n := 1; n <= reportCount; n++ {
		if scheduledReport(n).needed(fromDay, leftDay) && !submitted(n) {
			return pupilIncomplete
		}
	}
	return pupilCompleted
}

// dayCounts are the marks of the days a report counts.
type dayCounts struct{ OnDay, Late, Missed, Unmarked int }

// countDays counts the marks, by day, of Days first to last.
func countDays(marks map[int]string, first, last int) (c dayCounts) {
	for day := first; day <= last; day++ {
		switch marks[day] {
		case "on_day":
			c.OnDay++
		case "late":
			c.Late++
		case "missed":
			c.Missed++
		default:
			c.Unmarked++
		}
	}
	return c
}

// Marked is how many of the days have a mark.
func (c dayCounts) Marked() int { return c.OnDay + c.Late + c.Missed }

// Filled is how many of the days were filled in, on the day or late.
func (c dayCounts) Filled() int { return c.OnDay + c.Late }

// The Completion rate and the Consistency rate are never combined. Both are of the marked days, so an unmarked day is
// never taken as Missed; with every day marked those are all the days counted.
func (c dayCounts) Completion() int  { return percent(c.Filled(), c.Marked()) }
func (c dayCounts) Consistency() int { return percent(c.OnDay, c.Marked()) }

// percent is n of total as a whole percent, halves rounded up; 0 when total is 0.
func percent(n, total int) int {
	if total == 0 {
		return 0
	}
	return (200*n + total) / (2 * total)
}
