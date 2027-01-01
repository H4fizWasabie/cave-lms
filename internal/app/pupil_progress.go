package app

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// ADAM 6M's dashboards: the programme's page, a School's, and the top of a pupil's. They only read. Every figure is
// counted here with pupil_schedule.go's rules from the pupils, reports and marks of a fixed number of queries.

// minAveraged is how many pupils with marks a School needs before the programme's page shows its averages.
const minAveraged = 5

// progress is the reports and marks of some pupils as they stand on Day today (0 before the start).
type progress struct {
	today int
	saved map[int64]map[int]bool   // see savedReports
	marks map[int64]map[int]string // by pupil, then day
}

func (a *App) progressOf(ctx context.Context, startsOn time.Time, pupils []pupil) (progress, error) {
	today, _ := cohortDay(startsOn, a.now())
	g := progress{today: today, marks: map[int64]map[int]string{}}
	ids := make([]int64, len(pupils))
	for i, p := range pupils {
		ids[i] = p.ID
	}
	var err error
	if g.saved, err = a.savedReports(ctx, ids); err != nil {
		return g, err
	}
	rows, err := a.db.QueryContext(ctx, `SELECT pupil_id, day, mark FROM pupil_days WHERE pupil_id = ANY($1)`, ids)
	if err != nil {
		return g, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var day int
		var mark string
		if err := rows.Scan(&id, &day, &mark); err != nil {
			return g, err
		}
		if g.marks[id] == nil {
			g.marks[id] = map[int]string{}
		}
		g.marks[id][day] = mark
	}
	return g, rows.Err()
}

// days counts the marks of the pupil's own days among Days from to to that have arrived.
func (g progress) days(p pupil, from, to int) dayCounts {
	first, last := scheduled{From: from, To: min(to, g.today)}.counted(p.FromDay, p.LeftDay)
	return countDays(g.marks[p.ID], first, last)
}

func (c *dayCounts) add(o dayCounts) {
	c.OnDay, c.Late, c.Missed, c.Unmarked = c.OnDay+o.OnDay, c.Late+o.Late, c.Missed+o.Missed, c.Unmarked+o.Unmarked
}

// tally is where some pupils stand with their 15 reports. Due are those whose report day has come; Needed all of them,
// come or not. Oldest is the earliest overdue one.
type tally struct {
	Submitted, Due, Overdue, Needed int
	Oldest                          scheduled
}

// totals are the figures of a group of pupils. Marked is how many of them have a marked day.
type totals struct {
	Pupils, Marked int
	Days           dayCounts
	Reports        tally
}

func (g progress) totals(pupils []pupil) (t totals) {
	t.Pupils = len(pupils)
	for _, p := range pupils {
		d := g.days(p, 1, cohortDays)
		t.Days.add(d)
		if d.Marked() > 0 {
			t.Marked++
		}
		for n := 1; n <= reportCount; n++ {
			s := scheduledReport(n)
			if !s.needed(p.FromDay, p.LeftDay) {
				continue
			}
			sent, saved := g.saved[p.ID][n]
			status := s.status(p.FromDay, p.LeftDay, g.today, saved, sent)
			t.Reports.Needed++
			if s.Due <= g.today {
				t.Reports.Due++
				if status == reportSubmitted {
					t.Reports.Submitted++
				}
			}
			if status == reportOverdue {
				t.Reports.Overdue++
				if o := t.Reports.Oldest; o.Number == 0 || s.Due < o.Due {
					t.Reports.Oldest = s
				}
			}
		}
	}
	return t
}

// figure is one card of the row at the top of a dashboard.
type figure struct {
	Label, Value string
	Notes        []string
}

// rateFigures are the Completion and Consistency cards, never one figure for both.
func rateFigures(lang string, d dayCounts) []figure {
	var unmarked []string
	if d.Unmarked > 0 {
		unmarked = []string{text.N(lang, "pupils.dash.unmarked", d.Unmarked)}
	}
	completion := figure{Label: text.T(lang, "pupils.dash.completion-rate"), Value: text.T(lang, "pupils.dash.no-marks"), Notes: unmarked}
	consistency := figure{Label: text.T(lang, "pupils.dash.consistency-rate"), Value: completion.Value, Notes: unmarked}
	if d.Marked() > 0 {
		completion.Value, consistency.Value = strconv.Itoa(d.Completion())+"%", strconv.Itoa(d.Consistency())+"%"
		completion.Notes = append([]string{text.T(lang, "pupils.dash.completion-of", d.Filled(), d.Marked())}, unmarked...)
		consistency.Notes = append([]string{text.T(lang, "pupils.dash.consistency-of", d.OnDay, d.Marked())}, unmarked...)
	}
	return []figure{completion, consistency}
}

// reportsFigure is the reports submitted out of those due so far.
func reportsFigure(lang string, t tally) figure {
	f := figure{Label: text.T(lang, "pupils.dash.reports"), Value: text.T(lang, "pupils.dash.none-due")}
	if t.Due > 0 {
		f.Value = text.T(lang, "pupils.dash.of", t.Submitted, t.Due)
		f.Notes = []string{overdueText(lang, t.Overdue)}
	}
	return f
}

func overdueText(lang string, n int) string {
	if n == 0 {
		return text.T(lang, "pupils.dash.no-overdue")
	}
	return text.T(lang, "pupils.dash.overdue", n)
}

// trendWeek is one week of the calendar on the chart. X and the Y values are places in its SVG.
type trendWeek struct {
	Label, Text              string // Text says the values to a screen reader
	Days                     dayCounts
	X, CompletionY, ConsistY int
	CompletionAt, ConsistAt  int // where each value is written: above its point and below it
	Completion, Consistency  int
}

type trendChart struct {
	Weeks    []trendWeek
	Lines    []trendLine // one for each unbroken run of marked weeks and rate
	Marked   bool
	Unmarked int
}

type trendLine struct{ Class, Points string }

// trend is the weekly periods that have begun, with a gap where one has no marks. Days 29 and 30 of a Workbook are in
// no week: the schedule counts them in its closing report only.
func (g progress) trend(lang string, pupils []pupil) (c trendChart) {
	for n := 1; n <= reportCount; n++ {
		s := scheduledReport(n)
		if s.Week == 0 || s.From > g.today {
			continue
		}
		w := trendWeek{Label: text.T(lang, "pupils.dash.week-label", len(c.Weeks)+1)}
		for _, p := range pupils {
			w.Days.add(g.days(p, s.From, s.To))
		}
		said := text.T(lang, "pupils.dash.no-marks")
		if w.Days.Marked() > 0 {
			c.Marked = true
			w.Completion, w.Consistency = w.Days.Completion(), w.Days.Consistency()
			w.CompletionY, w.ConsistY = 160-w.Completion*140/100, 160-w.Consistency*140/100
			w.CompletionAt, w.ConsistAt = w.CompletionY-10, w.ConsistY+18
			said = text.T(lang, "pupils.dash.week-rates", w.Completion, w.Consistency)
		}
		w.Text = text.T(lang, "pupils.dash.week-text", s.Book, s.Week, s.From, s.To) + ": " + said
		if w.Days.Unmarked > 0 {
			w.Text += ", " + text.N(lang, "pupils.dash.unmarked", w.Days.Unmarked)
			c.Unmarked += w.Days.Unmarked
		}
		c.Weeks = append(c.Weeks, w)
	}
	for i := range c.Weeks {
		c.Weeks[i].X = 60 + i*448/max(len(c.Weeks)-1, 4)
	}
	for _, rate := range []string{"completion", "consistency"} {
		points := ""
		for i, w := range c.Weeks {
			if w.Days.Marked() > 0 {
				y := w.CompletionY
				if rate == "consistency" {
					y = w.ConsistY
				}
				points += strconv.Itoa(w.X) + "," + strconv.Itoa(y) + " "
			}
			if points != "" && (w.Days.Marked() == 0 || i == len(c.Weeks)-1) {
				c.Lines = append(c.Lines, trendLine{rate, points})
				points = ""
			}
		}
	}
	return c
}

// cohortSchool is a School that has a part in a Cohort: a Monitoring teacher in it, or pupils.
type cohortSchool struct {
	ID       int64
	Name     string
	Teachers []int64
}

// cohortSchools are the Schools of the Cohort, by name. It is for the Admin only: a teacher's are in seenCohort.
func (a *App) cohortSchools(ctx context.Context, cohortID int64) ([]cohortSchool, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT s.id, s.name, coalesce(g.learner_id, 0) FROM schools s
		LEFT JOIN cohort_roles g ON g.school_id = s.id AND g.cohort_id = $1 AND g.role = $2
		WHERE g.id IS NOT NULL OR s.id IN (SELECT school_id FROM pupils WHERE cohort_id = $1)
		ORDER BY lower(s.name), s.id`, cohortID, roleMonitoringTeacher)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []cohortSchool
	for rows.Next() {
		var s cohortSchool
		var teacher int64
		if err := rows.Scan(&s.ID, &s.Name, &teacher); err != nil {
			return nil, err
		}
		if len(list) == 0 || list[len(list)-1].ID != s.ID {
			list = append(list, s)
		}
		if teacher != 0 {
			list[len(list)-1].Teachers = append(list[len(list)-1].Teachers, teacher)
		}
	}
	return list, rows.Err()
}

// bookStates says where each of the three Workbooks stands.
func (g progress) bookStates(lang string, startsOn time.Time, pupils []pupil) (states []bookState) {
	for book := 1; book <= cohortDays/phaseDays; book++ {
		first, last := (book-1)*phaseDays+1, book*phaseDays
		var said []string
		switch {
		case g.today < first:
			said = []string{text.T(lang, "pupils.dash.book-starts", first, text.Date(lang, dayDate(startsOn, first)))}
		case g.today <= last:
			said = []string{text.T(lang, "pupils.dash.book-running", g.today-first+1)}
		case bookOpen(book, g.today):
			said = []string{text.T(lang, "pupils.dash.book-grace", text.Date(lang, dayDate(startsOn, lastEditDay(book))))}
		default:
			var full, missed, unmarked int
			for _, p := range pupils {
				d := g.days(p, first, last)
				if d.Missed > 0 {
					missed++
				}
				if d.Unmarked > 0 {
					unmarked++
				}
				if d.Marked() > 0 && d.Missed == 0 && d.Unmarked == 0 {
					full++
				}
			}
			said = []string{text.T(lang, "pupils.dash.book-closed"), text.N(lang, "pupils.dash.book-full", full),
				text.N(lang, "pupils.dash.book-missed", missed)}
			if unmarked > 0 {
				said = append(said, text.N(lang, "pupils.dash.book-unmarked", unmarked))
			}
		}
		states = append(states, bookState{book, said})
	}
	return states
}

type bookState struct {
	Book int
	Said []string
}

// schoolRow is a School on the programme's page. Shown is whether it has enough pupils with marks for averages.
type schoolRow struct {
	ID    int64
	Name  string
	Badge string
	Shown bool
	totals
}

type progressPage struct {
	pageBase
	Cohort    seenCohort
	Day, Book int
	Ended     bool
	Figures   []figure
	Books     []bookState
	Trend     trendChart
	Schools   []schoolRow
}

// programmeProgress is the whole programme's dashboard, for the Admin only.
func (a *App) programmeProgress(w http.ResponseWriter, r *http.Request) {
	v, ok := a.pupilViewerFor(w, r)
	if !ok {
		return
	}
	if !v.l.IsAdmin {
		a.notFound(w, r)
		return
	}
	ctx := r.Context()
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	pupils, err := v.pupils(ctx, a.db, nil, false)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	schools, err := a.cohortSchools(ctx, v.c.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	g, err := a.progressOf(ctx, v.c.StartsOn, pupils)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	day, book := cohortDay(v.c.StartsOn, a.now())
	p := &progressPage{Cohort: v.c, Book: book, Ended: day > cohortDays, Books: g.bookStates(lang, v.c.StartsOn, pupils), Trend: g.trend(lang, pupils)}
	if book != 0 {
		p.Day = day
	}
	of := map[int64][]pupil{}
	var left, baselines, baselinesOverdue int
	for _, pu := range pupils {
		of[pu.SchoolID] = append(of[pu.SchoolID], pu)
		if pupilStatus(pu.FromDay, pu.LeftDay, g.today, func(n int) bool { return g.saved[pu.ID][n] }) == pupilLeft {
			left++
		}
		sent, saved := g.saved[pu.ID][0]
		switch baselineReport(pu.FromDay).status(pu.FromDay, pu.LeftDay, g.today, saved, sent) {
		case reportSubmitted:
			baselines++
		case reportOverdue:
			baselinesOverdue++
		}
	}
	teachers := map[int64]bool{}
	overdueSchools := 0
	for _, s := range schools {
		for _, t := range s.Teachers {
			teachers[t] = true
		}
		row := schoolRow{ID: s.ID, Name: s.Name, totals: g.totals(of[s.ID])}
		row.Shown = row.Marked >= minAveraged
		row.Badge = overdueText(lang, row.Reports.Overdue)
		if row.Reports.Overdue > 0 {
			overdueSchools++
			row.Badge = text.N(lang, "pupils.dash.school-overdue", row.Reports.Overdue)
		}
		p.Schools = append(p.Schools, row)
	}
	// Most overdue reports first, then lowest Completion; a School with no average shown is not placed by it.
	slices.SortStableFunc(p.Schools, func(x, y schoolRow) int {
		completion := func(r schoolRow) int {
			if !r.Shown {
				return 101
			}
			return r.Days.Completion()
		}
		return cmp.Or(cmp.Compare(y.Reports.Overdue, x.Reports.Overdue), cmp.Compare(completion(x), completion(y)))
	})
	all := g.totals(pupils)
	reports := reportsFigure(lang, all.Reports)
	if all.Reports.Overdue > 0 {
		reports.Notes = []string{text.N(lang, "pupils.dash.overdue-from", overdueSchools, all.Reports.Overdue)}
	}
	baseline := figure{Label: text.T(lang, "pupils.dash.baselines"), Value: text.T(lang, "pupils.dash.of", baselines, len(pupils)),
		Notes: []string{text.T(lang, "pupils.dash.baseline-due")}}
	if baselinesOverdue > 0 {
		baseline.Notes = []string{text.T(lang, "pupils.dash.overdue", baselinesOverdue)}
	}
	p.Figures = []figure{
		{Label: text.T(lang, "pupils.dash.schools"), Value: strconv.Itoa(len(schools)), Notes: []string{text.N(lang, "pupils.dash.teachers", len(teachers))}},
		{Label: text.T(lang, "pupils.title"), Value: strconv.Itoa(len(pupils)), Notes: []string{text.T(lang, "pupils.dash.active-left", len(pupils)-left, left)}},
		reports, baseline,
	}
	a.render(w, r, http.StatusOK, "pupil_progress", p)
}

// recentDays is how many days the School page's first column looks back over.
const recentDays = 7

// pupilProgressRow is a pupil on a School's page.
type pupilProgressRow struct {
	pupil
	Left         bool
	Recent, Days dayCounts
}

type schoolProgressPage struct {
	pageBase
	Cohort    seenCohort
	School    string
	Day, Book int
	Ended     bool
	Figures   []figure
	Pupils    []pupilProgressRow
}

// schoolProgress is one School's dashboard, for its Monitoring teachers and the Admin. Anyone else, and a School with
// no part in the Cohort, gets what a missing one gets.
func (a *App) schoolProgress(w http.ResponseWriter, r *http.Request) {
	v, ok := a.pupilViewerFor(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	id, err := strconv.ParseInt(r.PathValue("school"), 10, 64)
	if err != nil {
		a.notFound(w, r)
		return
	}
	name := ""
	if v.l.IsAdmin {
		schools, err := a.cohortSchools(ctx, v.c.ID)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		if i := slices.IndexFunc(schools, func(s cohortSchool) bool { return s.ID == id }); i >= 0 {
			name = schools[i].Name
		}
	} else if i := slices.IndexFunc(v.c.Schools, func(s school) bool { return s.ID == id }); i >= 0 {
		name = v.c.Schools[i].Name
	}
	if name == "" {
		a.notFound(w, r)
		return
	}
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	pupils, err := v.pupils(ctx, a.db, nil, false)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	pupils = slices.DeleteFunc(pupils, func(p pupil) bool { return p.SchoolID != id })
	g, err := a.progressOf(ctx, v.c.StartsOn, pupils)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	day, book := cohortDay(v.c.StartsOn, a.now())
	all := g.totals(pupils)
	p := &schoolProgressPage{Cohort: v.c, School: name, Book: book, Ended: day > cohortDays,
		Figures: append(rateFigures(lang, all.Days), reportsFigure(lang, all.Reports))}
	if book != 0 {
		p.Day = day
	}
	for _, pu := range pupils {
		p.Pupils = append(p.Pupils, pupilProgressRow{pupil: pu,
			Left:   pupilStatus(pu.FromDay, pu.LeftDay, g.today, func(n int) bool { return g.saved[pu.ID][n] }) == pupilLeft,
			Recent: g.days(pu, min(g.today, cohortDays)-recentDays+1, cohortDays),
			Days:   g.days(pu, 1, cohortDays)})
	}
	slices.SortStableFunc(p.Pupils, func(x, y pupilProgressRow) int { // most Missed days first, those who left last
		left := func(r pupilProgressRow) int {
			if r.Left {
				return 1
			}
			return 0
		}
		return cmp.Or(cmp.Compare(left(x), left(y)), cmp.Compare(y.Days.Missed, x.Days.Missed), cmp.Compare(y.Recent.Missed, x.Recent.Missed))
	})
	a.render(w, r, http.StatusOK, "pupil_school", p)
}

// dayCell is one of the 90 squares of a pupil's grid. State is the mark, or "unmarked", "ahead" for a day to come, or
// "outside" for one that is not the pupil's; its words are the catalog keys "pupils.dash.mark.<state>".
type dayCell struct{ State, Said string }

type gridBook struct {
	Book int
	Days []dayCell
}

// pupilDashboard is what a pupil's page shows above the schedule.
type pupilDashboard struct {
	Figures []figure
	Grid    []gridBook
	Outside bool // some days are not the pupil's
	Trend   trendChart
}

func (a *App) pupilDashboard(ctx context.Context, lang string, startsOn time.Time, p pupil) (d pupilDashboard, err error) {
	g, err := a.progressOf(ctx, startsOn, []pupil{p})
	if err != nil {
		return d, err
	}
	all := g.totals([]pupil{p})
	// Of all the reports the pupil needs, as the preview has it; the other pages count those due so far.
	reports := figure{Label: text.T(lang, "pupils.dash.reports"), Value: text.T(lang, "pupils.dash.of", all.Reports.Submitted, all.Reports.Needed),
		Notes: []string{overdueText(lang, all.Reports.Overdue)}}
	if o := all.Reports.Oldest; o.Number != 0 {
		oldest := text.T(lang, "pupils.closing", o.Book)
		if o.Week != 0 {
			oldest = text.T(lang, "pupils.dash.week-of-book", o.Week, o.Book)
		}
		reports.Notes = []string{text.T(lang, "pupils.dash.overdue-oldest", all.Reports.Overdue, oldest)}
	}
	d = pupilDashboard{Figures: append(rateFigures(lang, all.Days), reports), Trend: g.trend(lang, []pupil{p})}
	first, last := scheduled{From: 1, To: cohortDays}.counted(p.FromDay, p.LeftDay)
	for day := 1; day <= cohortDays; day++ {
		state := cmp.Or(g.marks[p.ID][day], "unmarked")
		switch {
		case day < first || day > last:
			state, d.Outside = "outside", true
		case day > g.today:
			state = "ahead"
		}
		if (day-1)%phaseDays == 0 {
			d.Grid = append(d.Grid, gridBook{Book: (day-1)/phaseDays + 1})
		}
		book := &d.Grid[len(d.Grid)-1]
		book.Days = append(book.Days, dayCell{state, text.T(lang, "pupils.dash.day-state", day, text.T(lang, "pupils.dash.mark."+state))})
	}
	return d, nil
}
