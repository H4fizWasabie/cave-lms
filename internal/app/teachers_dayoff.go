package app

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/takwim"
	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// daysOffOfWeek is the dates in the week of seven days from start that the Teacher marked a Day off, as DateOnly strings.
// weekOfTeacher is the one place that reads them: a week's days say which are Days off, and #673 Write my week asks there.
func (a *App) daysOffOfWeek(ctx context.Context, learnerID int64, start time.Time) (map[string]bool, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT day FROM teacher_days_off WHERE learner_id = $1 AND day >= $2::date AND day < $2::date + 7`, learnerID, start)
	if err != nil {
		return nil, fmt.Errorf("look up Days off: %w", err)
	}
	defer rows.Close()
	off := map[string]bool{}
	for rows.Next() {
		var d time.Time
		if err := rows.Scan(&d); err != nil {
			return nil, fmt.Errorf("read Day off: %w", err)
		}
		off[d.Format(time.DateOnly)] = true
	}
	return off, rows.Err()
}

// setDayOff marks the date in the address a Day off, or with on false takes the mark back, and returns to its week. Only a
// school day of the Teacher's own state and Takwim can be marked: takwim.WeekDays says which, and a date it does not list
// (a weekend) has none. Undoing needs no school day, so a mark outlives a Takwim corrected to a holiday. A mark is private.
func (a *App) setDayOff(on bool) func(http.ResponseWriter, *http.Request, teacherAccess) {
	return func(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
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
		st, ok := stateOfTeacher(acc)
		if !ok {
			http.Error(w, text.T(lang, "teachers.dayoff.err.state"), http.StatusUnprocessableEntity)
			return
		}
		if on {
			t, _, err := a.loadTakwim(r.Context(), weekYear(st.Group, st.Group.WeekStart(date)), st.Group)
			if err != nil {
				a.serverError(w, r, err)
				return
			}
			if !slices.ContainsFunc(t.WeekDays(st.Key, date), func(d takwim.Day) bool { return d.Date.Equal(date) && d.School() }) {
				http.Error(w, text.T(lang, "teachers.dayoff.err.school"), http.StatusUnprocessableEntity)
				return
			}
			_, err = a.db.ExecContext(r.Context(), `INSERT INTO teacher_days_off (learner_id, day) VALUES ($1, $2) ON CONFLICT DO NOTHING`, l.ID, date)
		} else {
			_, err = a.db.ExecContext(r.Context(), `DELETE FROM teacher_days_off WHERE learner_id = $1 AND day = $2`, l.ID, date)
		}
		if err != nil {
			a.serverError(w, r, fmt.Errorf("change Day off: %w", err))
			return
		}
		http.Redirect(w, r, portalPath+"/week/"+date.Format(time.DateOnly), http.StatusSeeOther)
	}
}
