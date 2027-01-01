package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// dayMarks are the Day marks; the words are the catalog keys "days.mark.<code>". A day without one is unmarked, which
// is not Missed.
var dayMarks = []string{"on_day", "late", "missed"}

// refused is why a write about a pupil is turned down, as the catalog key of the words.
type refused string

func (r refused) Error() string { return string(r) }

// startAsSeen is the Cohort's start date as tx sees it once the pupils are locked, which a change of it waits for. seen
// is the date the form's page was made with: when they differ, every day in the form means another date.
func startAsSeen(ctx context.Context, tx *sql.Tx, cohortID int64, seen string) (time.Time, error) {
	var startsOn time.Time
	err := tx.QueryRowContext(ctx, `SELECT starts_on FROM cohorts WHERE id = $1`, cohortID).Scan(&startsOn)
	if err == nil && startsOn.Format(time.DateOnly) != seen {
		err = refused("days.err.start-moved")
	}
	return startsOn, err
}

// takesPart is whether Day day is one of p's.
func (p pupil) takesPart(day int) bool {
	return p.FromDay <= day && (p.LeftDay == 0 || day <= p.LeftDay)
}

// bookOf is the Pupil workbook of Day day, 1 to cohortDays.
func bookOf(day int) int { return (day-1)/phaseDays + 1 }

// marksOf are the marks of the pupils for Days from to to, by pupil ID and then day.
func marksOf(ctx context.Context, q queryer, ids []int64, from, to int) (map[int64]map[int]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT pupil_id, day, mark FROM pupil_days WHERE pupil_id = ANY($1) AND day BETWEEN $2 AND $3`, ids, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	marks := map[int64]map[int]string{}
	for rows.Next() {
		var id int64
		var day int
		var mark string
		if err := rows.Scan(&id, &day, &mark); err != nil {
			return nil, err
		}
		if marks[id] == nil {
			marks[id] = map[int]string{}
		}
		marks[id][day] = mark
	}
	return marks, rows.Err()
}

type dayRow struct {
	pupil
	Mark string // "" when unmarked
}

type pupilDaysPage struct {
	pageBase
	Cohort          seenCohort
	Day, Prev, Next int // Day is 0 before the start; Prev and Next are 0 when there is none
	Date            string
	Marks           []string
	Rows            []dayRow
	Marked          int
	Writable, Saved bool
}

// renderDays shows Day day's marks, today's when day is 0, with the catalog key errKey when not "".
func (a *App) renderDays(w http.ResponseWriter, r *http.Request, status int, v pupilViewer, day int, errKey string) {
	ctx := r.Context()
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	p := &pupilDaysPage{Cohort: v.c, Marks: dayMarks, Saved: r.URL.Query().Get("saved") == "1"}
	if errKey != "" {
		p.Error = text.T(lang, errKey)
	}
	today, _ := cohortDay(v.c.StartsOn, a.now())
	if today == 0 {
		a.render(w, r, status, "pupil_days", p)
		return
	}
	last := min(today, cohortDays)
	if day == 0 {
		day = last
	}
	p.Day, p.Prev = day, day-1
	if day < last {
		p.Next = day + 1
	}
	date := dayDate(v.c.StartsOn, day)
	p.Date = text.T(lang, "teachers.day."+strconv.Itoa(int(date.Weekday()))) + ", " + text.Date(lang, date)
	p.Writable = v.l.IsAdmin || bookOpen(bookOf(day), today)
	pupils, err := v.pupils(ctx, a.db, nil, false)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	pupils = slices.DeleteFunc(pupils, func(pu pupil) bool { return !pu.takesPart(day) })
	ids := make([]int64, len(pupils))
	for i, pu := range pupils {
		ids[i] = pu.ID
	}
	marks, err := marksOf(ctx, a.db, ids, day, day)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	for _, pu := range pupils {
		p.Rows = append(p.Rows, dayRow{pu, marks[pu.ID][day]})
	}
	p.Marked = len(marks)
	a.render(w, r, status, "pupil_days", p)
}

// showDays is the day marks of one day for the pupils the viewer reaches.
func (a *App) showDays(w http.ResponseWriter, r *http.Request) {
	v, ok := a.pupilViewerFor(w, r)
	if !ok {
		return
	}
	day := 0
	if value := r.URL.Query().Get("day"); value != "" {
		today, _ := cohortDay(v.c.StartsOn, a.now())
		if day, ok = trackDay(value, 1); !ok || day > today {
			a.notFound(w, r)
			return
		}
	}
	a.renderDays(w, r, http.StatusOK, v, day, "")
}

// saveDays writes the marks chosen for one day. Only pupils the viewer reaches are looked up in the form, so any other
// ID sent is ignored; a pupil without a choice stays as they were.
func (a *App) saveDays(w http.ResponseWriter, r *http.Request) {
	v, ok := a.pupilViewerFor(w, r)
	if !ok {
		return
	}
	day, ok := trackDay(r.PostFormValue("day"), 1)
	if !ok {
		a.renderDays(w, r, http.StatusUnprocessableEntity, v, 0, "days.err.day")
		return
	}
	err := a.changing(r, func(tx *sql.Tx, actor int64) error {
		ctx := r.Context()
		pupils, err := v.pupils(ctx, tx, nil, true)
		if err != nil {
			return err
		}
		startsOn, err := startAsSeen(ctx, tx, v.c.ID, r.PostFormValue("starts_on"))
		if err != nil {
			return err
		}
		today, _ := cohortDay(startsOn, a.now())
		if day > today {
			return refused("days.err.future")
		}
		if !v.l.IsAdmin && !bookOpen(bookOf(day), today) {
			return refused("days.err.closed")
		}
		ids := make([]int64, len(pupils))
		for i, p := range pupils {
			ids[i] = p.ID
		}
		marks, err := marksOf(ctx, tx, ids, day, day)
		if err != nil {
			return err
		}
		for _, p := range pupils {
			mark, was := r.PostFormValue("mark_"+strconv.FormatInt(p.ID, 10)), marks[p.ID][day]
			if !p.takesPart(day) || !slices.Contains(dayMarks, mark) || mark == was {
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO pupil_days (pupil_id, day, mark) VALUES ($1, $2, $3)
				ON CONFLICT (pupil_id, day) DO UPDATE SET mark = excluded.mark`, p.ID, day, mark); err != nil {
				return err
			}
			action, before := actionCreate, any(nil)
			if was != "" {
				action, before = actionUpdate, dayRecord{day, was}
			}
			if err := recordChange(ctx, tx, actor, action, kindPupilDay, p.ID, before, dayRecord{day, mark}); err != nil {
				return err
			}
		}
		return nil
	})
	var why refused
	switch {
	case errors.As(err, &why):
		if today, _ := cohortDay(v.c.StartsOn, a.now()); day > today {
			day = 0
		}
		a.renderDays(w, r, http.StatusUnprocessableEntity, v, day, string(why))
	case errors.Is(err, sql.ErrNoRows): // the Cohort is gone
		a.notFound(w, r)
	case err != nil:
		a.serverError(w, r, err)
	default:
		http.Redirect(w, r, "/my-cohorts/"+strconv.FormatInt(v.c.ID, 10)+"/days?day="+strconv.Itoa(day)+"&saved=1", http.StatusSeeOther)
	}
}
