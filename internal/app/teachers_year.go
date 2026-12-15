package app

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/takwim"
	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// today is the date in Malaysia now, as a calendar date.
func (a *App) today() time.Time {
	now := a.now().In(malaysia)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

// stateOfTeacher is the state the Teacher chose in their profile; ok is false before they have, or for an Admin with no profile.
func stateOfTeacher(acc teacherAccess) (st takwim.State, ok bool) {
	if acc.Profile == nil {
		return st, false
	}
	return stateByKey(acc.Profile.State)
}

// weekYear is the year a School week belongs to: that of its last school day, so a week that starts in December and ends in
// January is in the new year, as a term that begins on 2 January is.
func weekYear(group takwim.Group, start time.Time) int {
	return start.AddDate(0, 0, len(group.SchoolDays())-1).Year()
}

// subjectHue is the hue (1 to 6) of a subject: its place in the Teacher profile, so it keeps one hue everywhere.
func subjectHue(subjects []string, subject string) int {
	return max(slices.IndexFunc(subjects, func(x string) bool { return strings.EqualFold(x, subject) }), 0)%6 + 1
}

// schoolWeek is one School week of a Teacher's year: Start is its first school day, From and To the days it covers, which are
// narrower where a term starts or ends mid-week. Label is "M9", empty in a plain week.
type schoolWeek struct {
	Label    string
	Term     int
	Start    time.Time
	From, To time.Time
}

// schoolWeeks is the weeks of the year of t: those of its Takwim, numbered, when saved is true; with none entered, plain
// weeks of the group's school days, those whose last school day is in the year.
func schoolWeeks(t takwim.Takwim, saved bool) []schoolWeek {
	var weeks []schoolWeek
	if saved {
		for _, w := range takwim.Weeks(t) {
			weeks = append(weeks, schoolWeek{fmt.Sprintf("M%d", w.Number), w.Term, t.Group.WeekStart(w.Start), w.Start, w.End})
		}
		return weeks
	}
	for s := t.Group.WeekStart(time.Date(t.Year, time.January, 1, 0, 0, 0, 0, time.UTC)); weekYear(t.Group, s) == t.Year; s = s.AddDate(0, 0, 7) {
		weeks = append(weeks, schoolWeek{Start: s, From: s, To: s.AddDate(0, 0, len(t.Group.SchoolDays())-1)})
	}
	return weeks
}

// weekDay is one day of a School week on the page: Off says why there is no school on it, "" when there is, and Slots are the
// Teacher's, none on a day with no school. DayOff is the Teacher's own Day off: a school day whose Slots stay listed but need
// no RPH and are not counted.
type weekDay struct {
	Day    int    // the weekday, 0 for Sunday
	Num    int    // the day of the month
	Key    string // the date as 2026-03-02, the day's address
	DayOff bool
	Date   string
	Short  string // the first three letters of the day's name, for the phone's day tabs
	Off    string
	Slots  []slotView
	Shown  bool // the day a phone opens on

	ISO          string         // the day's date as the RPH addresses have it, set by showRPHs
	Written      map[int64]bool // the refs of its Slots that have an RPH, set by showRPHs
	NoReflection map[int64]bool // the refs of those whose RPH has no reflection yet, set by showRPHs
	Kept         []keptRPH      // RPHs on the day whose Slot is not, set by showRPHs
}

// weekOfTeacher is the days of the School week starting on start for a Teacher in state, with how many Slots there are on
// them that need an RPH. A Slot on a day with no school is not counted: the Takwim's holidays and the state's public holidays
// take it. Nor is one on a Day off. Whatever asks which days of a week need RPHs (Write my week) asks here: a day with no Off
// and no DayOff.
func (a *App) weekOfTeacher(ctx context.Context, lang string, learnerID int64, t takwim.Takwim, state string, subjects []string, start time.Time) (days []weekDay, slots int, err error) {
	all, err := a.slotsOfWeek(ctx, a.db, learnerID, start)
	if err != nil {
		return nil, 0, err
	}
	off, err := a.daysOffOfWeek(ctx, learnerID, start)
	if err != nil {
		return nil, 0, err
	}
	for _, d := range t.WeekDays(state, start) {
		name := text.T(lang, "teachers.day."+strconv.Itoa(int(d.Date.Weekday())))
		day := weekDay{Day: int(d.Date.Weekday()), Num: d.Date.Day(), Key: d.Date.Format(time.DateOnly), Date: text.DayMonth(lang, d.Date), Short: string([]rune(name)[:3])}
		switch {
		case d.Holiday != "":
			day.Off = text.T(lang, "teachers.week.public", d.Holiday)
		case d.Closed:
			day.Off = text.T(lang, "teachers.home.holiday")
		default:
			day.DayOff = off[day.Key]
			for _, s := range all {
				if s.Day == d.Date.Weekday() {
					day.Slots = append(day.Slots, slotView{s, subjectHue(subjects, s.Subject)})
					if !day.DayOff {
						slots++
					}
				}
			}
		}
		days = append(days, day)
	}
	return days, slots, nil
}

// yearLink is one year of the switcher.
type yearLink struct {
	Year    int
	Current bool
}

// yearItem is a School week or, with Band set, a school holiday of the year grid.
type yearItem struct {
	Band        bool
	Label       string // "M9", empty for a plain week
	Range       string // "2 Mar – 6 Mar"
	Date        string // the week's address: its first school day
	Now         bool
	Slots, RPHs int
}

// yearTerm is a term of the grid with its weeks and the holidays after them; Term is 0 for the plain weeks of a year with no Takwim.
type yearTerm struct {
	Term  int
	Items []yearItem
}

// yearPage is the portal's home: the Teacher's school year as a grid of School weeks by term.
type yearPage struct {
	portalPage
	NeedState bool // the Teacher has not chosen a state, so there is no year to show
	Year      int
	Years     []yearLink
	Sub       string
	Plain     bool // no Takwim for the year: plain weeks
	Terms     []yearTerm
	ThisWeek  string
}

// teacherYear is the school year of the year in the address, or this one: the weeks of the Teacher's Takwim by term, with the
// school holidays between them as bands, the current week marked and each week's RPHs and Slots.
func (a *App) teacherYear(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
	l, err := a.currentLearner(r)
	var lang string
	if err == nil {
		lang, err = a.language(r)
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	p := &yearPage{portalPage: portalPage{Section: "rph", Access: acc}}
	st, ok := stateOfTeacher(acc)
	if !ok {
		p.NeedState = true
		a.render(w, r, http.StatusOK, "teachers_year", p)
		return
	}
	today := a.today()
	p.Year = today.Year()
	if v := r.PathValue("year"); v != "" {
		y, err := strconv.Atoi(v)
		if err != nil || y < 2000 || y > 2100 {
			a.notFound(w, r)
			return
		}
		p.Year = y
	}
	t, saved, err := a.loadTakwim(r.Context(), p.Year, st.Group)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if err := a.addYears(r.Context(), p, st.Group, today.Year()); err != nil {
		a.serverError(w, r, err)
		return
	}
	weeks := schoolWeeks(t, saved)
	p.Plain = !saved
	p.Sub = text.T(lang, "teachers.home.sub", st.Name, string(st.Group), text.N(lang, "teachers.home.weeks", len(weeks)))
	thisWeek := st.Group.WeekStart(today)
	p.ThisWeek = thisWeek.Format(time.DateOnly)
	subjects := strings.Split(acc.Profile.Subjects, ", ")
	holidays := slices.SortedFunc(slices.Values(t.Holidays), func(x, y takwim.Range) int { return x.Start.Compare(y.Start) })
	band := func(h takwim.Range) { // a holiday joins the term before it
		if len(p.Terms) > 0 {
			last := &p.Terms[len(p.Terms)-1]
			last.Items = append(last.Items, yearItem{Band: true, Range: text.DayMonth(lang, h.Start) + " – " + text.DayMonth(lang, h.End)})
		}
	}
	// ponytail: a query for each week (about 50 a year) as slotsOfWeek is the one place that knows which Slots a week has;
	// one query for the year if it ever shows.
	for _, wk := range weeks {
		for len(holidays) > 0 && holidays[0].Start.Before(wk.From) {
			band(holidays[0])
			holidays = holidays[1:]
		}
		if len(p.Terms) == 0 || p.Terms[len(p.Terms)-1].Term != wk.Term {
			p.Terms = append(p.Terms, yearTerm{Term: wk.Term})
		}
		days, slots, err := a.weekOfTeacher(r.Context(), lang, l.ID, t, st.Key, subjects, wk.Start)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		rphs, err := a.rphsOfWeek(r.Context(), l.ID, wk.Start, days)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		last := &p.Terms[len(p.Terms)-1]
		last.Items = append(last.Items, yearItem{Label: wk.Label, Range: text.DayMonth(lang, wk.From) + " – " + text.DayMonth(lang, wk.To),
			Date: wk.Start.Format(time.DateOnly), Now: wk.Start.Equal(thisWeek), Slots: slots, RPHs: rphs})
	}
	for _, h := range holidays {
		band(h)
	}
	a.render(w, r, http.StatusOK, "teachers_year", p)
}

// addYears fills the year switcher: last year, this year, next year, the year shown and every year the group has a Takwim for.
func (a *App) addYears(ctx context.Context, p *yearPage, group takwim.Group, thisYear int) error {
	rows, err := a.db.QueryContext(ctx, `SELECT year FROM takwims WHERE state_group = $1`, string(group))
	if err != nil {
		return fmt.Errorf("look up Takwim years: %w", err)
	}
	defer rows.Close()
	years := []int{thisYear - 1, thisYear, thisYear + 1, p.Year}
	for rows.Next() {
		var y int
		if err := rows.Scan(&y); err != nil {
			return fmt.Errorf("read Takwim year: %w", err)
		}
		years = append(years, y)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	slices.Sort(years)
	for _, y := range slices.Compact(years) {
		p.Years = append(p.Years, yearLink{y, y == p.Year})
	}
	return nil
}

// weekPage is a School week: its days with their Slots, and the way to the weeks around it.
type weekPage struct {
	portalPage
	NeedState bool
	Heading   string
	Sub       string
	Holiday   bool // a week of school holiday, with no days
	Prev      string
	Next      string
	ThisWeek  string
	Year      int
	Days      []weekDay
	Strays    []keptRPH // RPHs of the week's 7 days that no day shows, also on a holiday week
	Slots     int
	RPHs      int
	NoDSKPs   map[int64]bool // the refs of its Slots, written or not, that have no DSKP to write from
	CanUpload bool           // the Teacher may upload the DSKP that is missing
	Notice    string         // what a Teacher who cannot is told
	Left      string         // how many RPHs the Teacher has left to write, "" when none is shown
	Ended     string         // that the Teacher's trial or Pro has ended, so Write leads to paying; "" while it runs

	Start        string         // the week's first school day, the address of Write my week
	CanWriteWeek bool           // Write my week is offered: a Slot is empty, no run is going, and the Teacher may write
	WriteNote    string         // that Write my week will write fewer than the week needs, as that is all the limit has room for
	RunText      string         // how Write my week's run for the week goes, "" when there is none
	RunPending   map[int64]bool // the refs of its Slots the run has still to write
	RunFailed    map[int64]bool // and those it could not
}

// teacherWeek is the School week the date in the address falls in (the next one for a weekend): its days, each with that week's
// Slots, none on a school holiday or a public holiday of the Teacher's state.
func (a *App) teacherWeek(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
	l, err := a.currentLearner(r)
	var lang string
	if err == nil {
		lang, err = a.language(r)
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	date, err := time.Parse(time.DateOnly, r.PathValue("date"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	p := &weekPage{portalPage: portalPage{Section: "rph", Access: acc}}
	st, ok := stateOfTeacher(acc)
	if !ok {
		p.NeedState, p.Heading = true, text.T(lang, "teachers.side.rph")
		a.render(w, r, http.StatusOK, "teachers_week", p)
		return
	}
	start := st.Group.WeekStart(date)
	p.Year = weekYear(st.Group, start)
	t, saved, err := a.loadTakwim(r.Context(), p.Year, st.Group)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	p.Prev, p.Next = start.AddDate(0, 0, -7).Format(time.DateOnly), start.AddDate(0, 0, 7).Format(time.DateOnly)
	today := a.today()
	p.ThisWeek = st.Group.WeekStart(today).Format(time.DateOnly)
	end := start.AddDate(0, 0, len(st.Group.SchoolDays())-1)
	p.Heading = text.T(lang, "teachers.week.plain", text.ShortDate(lang, start))
	p.Sub = text.ShortDate(lang, start) + " – " + text.ShortDate(lang, end)
	if saved {
		i := slices.IndexFunc(takwim.Weeks(t), func(x takwim.Week) bool { return st.Group.WeekStart(x.Start).Equal(start) })
		if i < 0 { // the Takwim counts no School week here: school holiday, or outside its terms
			p.Holiday = true
			if p.Strays, err = a.strayRPHs(r.Context(), lang, l.ID, start, 0); err != nil {
				a.serverError(w, r, err)
				return
			}
			a.render(w, r, http.StatusOK, "teachers_week", p)
			return
		}
		wk := takwim.Weeks(t)[i]
		p.Heading = text.T(lang, "teachers.week.numbered", wk.Number)
		p.Sub = text.ShortDate(lang, wk.Start) + " – " + text.ShortDate(lang, wk.End) + " · " + text.T(lang, "teachers.home.term", wk.Term)
	}
	if p.Days, p.Slots, err = a.weekOfTeacher(r.Context(), lang, l.ID, t, st.Key, strings.Split(acc.Profile.Subjects, ", "), start); err != nil {
		a.serverError(w, r, err)
		return
	}
	if p.RPHs, err = a.rphsOfWeek(r.Context(), l.ID, start, p.Days); err != nil {
		a.serverError(w, r, err)
		return
	}
	if p.Strays, err = a.strayRPHs(r.Context(), lang, l.ID, start, len(p.Days)); err != nil {
		a.serverError(w, r, err)
		return
	}
	if p.NoDSKPs, err = a.slotsWithoutDSKP(r.Context(), l.ID, p.Days); err != nil {
		a.serverError(w, r, err)
		return
	}
	p.CanUpload = acc.Pro() || acc.Admin()
	p.Notice = needsPro(lang, acc)
	left, err := a.rphLeftOf(r.Context(), acc, l.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	p.Left = left.leftText(lang)
	p.Start = start.Format(time.DateOnly)
	todo, run := emptySlots(p.Days, p.NoDSKPs), a.weekRunOf(l.ID, start)
	if run != nil {
		for _, d := range p.Days {
			for ref := range d.Written {
				delete(run.failed, ref) // one the Teacher wrote since is no failure
			}
		}
		p.RunText, p.RunPending, p.RunFailed = run.Text(lang), run.pending, run.failed
	}
	p.CanWriteWeek = !acc.Lapsed() && len(todo) > 0 && (run == nil || !run.Running())
	if left != nil && left.Left < len(todo) {
		p.WriteNote = text.T(lang, "rph.week.would", left.Left, len(todo))
	}
	if acc.Lapsed() {
		p.Ended = text.T(lang, map[bool]string{false: "teachers.trial.ended", true: "teachers.pro.ended"}[acc.HadPro]) + " " + text.T(lang, "rph.lapsed")
	}
	shown := slices.IndexFunc(p.Days, func(d weekDay) bool { return d.Day == int(today.Weekday()) && start.Equal(st.Group.WeekStart(today)) })
	p.Days[max(shown, 0)].Shown = true
	a.render(w, r, http.StatusOK, "teachers_week", p)
}
