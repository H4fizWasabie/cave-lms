package app

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/takwim"
	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// An RPH and a whole School week each have a page for printing (spec #662): the RPH's headings as plain text, and the Teacher's
// School logo at the top when they have one. The browser prints it or saves it as a PDF; the stylesheet's @media print rules
// hide the portal's chrome. Like the pages that read an RPH, they never end with the trial or Pro, and they show
// only the account's own RPHs: every query is for the logged-in Teacher.

// printRPH is one RPH on a print page: its title, its details under it and each heading in the RPH's own language.
type printRPH struct {
	Title, Details string
	Language       string
	Fields         []rphField
}

// printDay is a day of a printed week with its RPHs in time order.
type printDay struct {
	Title string
	RPHs  []printRPH
}

// printPage is the print page of one RPH (One) or of a week (Days).
type printPage struct {
	portalPage
	Heading, Sub string
	Back         string // the page it prints, the Teacher's way back
	One          *printRPH
	Days         []printDay
}

// printOf is row as a print page shows it: day is added to its details when withDay.
func printOf(lang string, date time.Time, row rphRow, withDay bool) printRPH {
	p := printRPH{Title: row.Subject + " · " + row.Classes, Language: row.Language}
	p.Details = slot{Start: row.Start, End: row.End}.When() + " · " + text.T(lang, "teachers.year."+row.Year)
	if row.Murid > 0 {
		p.Details += " · " + text.T(lang, "teachers.schedule.murid", row.Murid)
	}
	if withDay {
		p.Details = dayLabel(lang, date) + " · " + p.Details
	}
	for i, key := range rphFields {
		p.Fields = append(p.Fields, rphField{Key: key, Label: text.T(row.Language, "rph.h."+key), Text: row.F[i]})
	}
	return p
}

// dayLabel is a date as "Monday 2 Mar".
func dayLabel(lang string, date time.Time) string {
	return text.T(lang, "teachers.day."+strconv.Itoa(int(date.Weekday()))) + " " + text.ShortDate(lang, date)
}

// printRPHPage is the print page of the Teacher's RPH for a Slot on a date; Not found when none was written.
func (a *App) printRPHPage(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
	l, lang, date, ref, ok := a.rphRequest(w, r)
	if !ok {
		return
	}
	row, ok, err := a.readRPH(r.Context(), l.ID, date, ref)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if !ok {
		a.notFound(w, r)
		return
	}
	one := printOf(lang, date, row, true)
	p := &printPage{portalPage: portalPage{Section: "rph", Access: acc}, Heading: one.Title, Sub: one.Details, Back: rphAddress(date, ref), One: &one}
	if err := a.showLogo(r.Context(), &p.portalPage, l.ID); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "teachers_print_rph", p)
}

// printWeekPage is the print page of the School week the date in the address falls in: every RPH the Teacher wrote for its days,
// in day and time order, those of Slots since removed from My schedule too.
func (a *App) printWeekPage(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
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
	st, ok := stateOfTeacher(acc)
	if err != nil || !ok { // no state, no weeks
		a.notFound(w, r)
		return
	}
	start := st.Group.WeekStart(date)
	p := &printPage{portalPage: portalPage{Section: "rph", Access: acc}, Back: "/teachers/week/" + start.Format(time.DateOnly)}
	if p.Heading, p.Sub, err = a.weekHeading(r.Context(), lang, st, start); err == nil {
		p.Days, err = a.printedDays(r.Context(), lang, l.ID, start)
	}
	if err == nil {
		err = a.showLogo(r.Context(), &p.portalPage, l.ID)
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "teachers_print_week", p)
}

// weekHeading is the title of the School week starting on start, as the week's own page has it, and the days it covers.
func (a *App) weekHeading(ctx context.Context, lang string, st takwim.State, start time.Time) (heading, sub string, err error) {
	t, saved, err := a.loadTakwim(ctx, weekYear(st.Group, start), st.Group)
	if err != nil {
		return "", "", err
	}
	end := start.AddDate(0, 0, len(st.Group.SchoolDays())-1)
	heading, sub = text.T(lang, "teachers.week.plain", text.ShortDate(lang, start)), text.ShortDate(lang, start)+" – "+text.ShortDate(lang, end)
	if saved {
		weeks := takwim.Weeks(t)
		if i := slices.IndexFunc(weeks, func(x takwim.Week) bool { return st.Group.WeekStart(x.Start).Equal(start) }); i >= 0 {
			heading = text.T(lang, "teachers.week.numbered", weeks[i].Number)
			sub = text.ShortDate(lang, weeks[i].Start) + " – " + text.ShortDate(lang, weeks[i].End) + " · " + text.T(lang, "teachers.home.term", weeks[i].Term)
		}
	}
	return heading, sub, nil
}

// printedDays is the RPHs the Teacher wrote for the 7 days from start, by day and by time of day, each day that has one.
func (a *App) printedDays(ctx context.Context, lang string, learnerID int64, start time.Time) ([]printDay, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT on_date, `+rphColumns+` FROM rphs
		WHERE learner_id = $1 AND on_date >= $2::date AND on_date < $2::date + 7 ORDER BY on_date, start_min, end_min, slot_ref`, learnerID, start)
	if err != nil {
		return nil, fmt.Errorf("look up RPHs to print: %w", err)
	}
	defer rows.Close()
	var days []printDay
	var last time.Time
	for rows.Next() {
		var date time.Time
		var row rphRow
		if err := rows.Scan(append([]any{&date}, row.dest()...)...); err != nil {
			return nil, fmt.Errorf("read RPH to print: %w", err)
		}
		if len(days) == 0 || !date.Equal(last) {
			days, last = append(days, printDay{Title: dayLabel(lang, date)}), date
		}
		d := &days[len(days)-1]
		d.RPHs = append(d.RPHs, printOf(lang, date, row, false))
	}
	return days, rows.Err()
}
