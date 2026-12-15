package app

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// copyDay is a day of the week the copy page shows, with the Slots an RPH can be copied to on it.
type copyDay struct {
	Name, Date, ISO string
	Targets         []slotView
}

// rphCopyPage is where a Teacher picks the Slot to copy an RPH to, a School week at a time.
type rphCopyPage struct {
	portalPage
	Subject, Classes, Day, When string // the RPH's
	Address                     string // the RPH's own address
	Heading, Sub                string // the School week shown
	Prev, Next                  string // its neighbours, as dates
	Days                        []copyDay
}

// teacherCopy is the page to copy an RPH to another Slot, and what its Copy here buttons post. A copy is the RPH's headings under
// the target Slot's date, time, classes and murid, with no reflection (it is about another lesson). The target must be what
// slotOn says a Teacher may write for on a date (a school day, not a Day off, a Slot of that weekday), empty, and of the RPH's
// own subject and year, so an RPH never sits under a Slot it is not about. It asks no AI, so it never counts toward the Weekly
// RPH limit: the limit (#671) must count writes in a record of its own, not the rows of rphs, for that to hold. The copy keeps
// the original's written and edited times.
func (a *App) teacherCopy(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
	l, lang, date, ref, ok := a.rphRequest(w, r)
	if !ok {
		return
	}
	row, ok, err := a.readRPH(r.Context(), l.ID, date, ref)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	st, hasState := stateOfTeacher(acc)
	if !ok || !hasState {
		a.notFound(w, r)
		return
	}
	address := rphAddress(date, ref)
	status, problem, week := http.StatusOK, "", date
	if r.Method == http.MethodPost {
		_ = r.ParseForm()
		to, dateErr := time.Parse(time.DateOnly, r.PostForm.Get("date"))
		toRef, refErr := strconv.ParseInt(r.PostForm.Get("ref"), 10, 64)
		if dateErr == nil {
			week = to
		}
		if dateErr == nil && refErr == nil {
			s, _, ok, err := a.slotOn(r.Context(), acc, l.ID, to, toRef)
			if err != nil {
				a.serverError(w, r, err)
				return
			}
			if ok && strings.EqualFold(s.Subject, row.Subject) && s.Year == row.Year {
				res, err := a.db.ExecContext(r.Context(), `
					INSERT INTO rphs (learner_id, on_date, slot_ref, start_min, end_min, subject, year, classes, murid, dskp_id, language, sp_codes,
						topic, standard_kandungan, standard_pembelajaran, objectives, success_criteria, activity_start, activity_development,
						activity_closing, bbm, emk, assessment, written_at, edited_at)
					SELECT learner_id, $4::date, $5::bigint, $6::smallint, $7::smallint, $8::text, year, $9::text, NULLIF($10::smallint, 0), dskp_id, language, sp_codes,
						topic, standard_kandungan, standard_pembelajaran, objectives, success_criteria, activity_start, activity_development,
						activity_closing, bbm, emk, assessment, written_at, edited_at
					FROM rphs WHERE learner_id = $1 AND on_date = $2 AND slot_ref = $3
					ON CONFLICT DO NOTHING`, l.ID, date, ref, to, toRef, s.Start, s.End, s.Subject, s.Classes, s.Murid)
				if err != nil {
					a.serverError(w, r, fmt.Errorf("copy RPH: %w", err))
					return
				}
				if n, _ := res.RowsAffected(); n == 1 {
					http.Redirect(w, r, rphAddress(to, toRef), http.StatusSeeOther)
					return
				}
			}
		}
		status, problem = http.StatusUnprocessableEntity, text.T(lang, "rph.err.copy")
	} else if v, err := time.Parse(time.DateOnly, r.URL.Query().Get("week")); err == nil {
		week = v
	}

	start := st.Group.WeekStart(week)
	t, _, err := a.loadTakwim(r.Context(), weekYear(st.Group, start), st.Group)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	days, _, err := a.weekOfTeacher(r.Context(), lang, l.ID, t, st.Key, strings.Split(acc.Profile.Subjects, ", "), start)
	if err == nil {
		err = a.showRPHs(r.Context(), l.ID, start, days)
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	end := start.AddDate(0, 0, len(st.Group.SchoolDays())-1)
	p := &rphCopyPage{portalPage: portalPage{Section: "rph", Access: acc}, Subject: row.Subject, Classes: row.Classes, Address: address,
		Prev: start.AddDate(0, 0, -7).Format(time.DateOnly), Next: start.AddDate(0, 0, 7).Format(time.DateOnly),
		Heading: text.T(lang, "teachers.week.plain", text.ShortDate(lang, start)), Sub: text.ShortDate(lang, start) + " – " + text.ShortDate(lang, end)}
	p.Error = problem
	p.Day, p.When = text.T(lang, "teachers.day."+strconv.Itoa(int(date.Weekday())))+" "+text.ShortDate(lang, date), slot{Start: row.Start, End: row.End}.When()
	subjects := strings.Split(acc.Profile.Subjects, ", ")
	for _, d := range days {
		if d.Off != "" || d.DayOff {
			continue
		}
		day := copyDay{Name: text.T(lang, "teachers.day."+strconv.Itoa(d.Day)), Date: d.Date, ISO: d.ISO}
		for _, s := range d.Slots {
			if !d.Written[s.Ref] && strings.EqualFold(s.Subject, row.Subject) && s.Year == row.Year {
				day.Targets = append(day.Targets, slotView{s.slot, subjectHue(subjects, s.Subject)})
			}
		}
		if len(day.Targets) > 0 {
			p.Days = append(p.Days, day)
		}
	}
	a.render(w, r, status, "teachers_rph_copy", p)
}
