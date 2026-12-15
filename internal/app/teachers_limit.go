package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// The Weekly RPH limit (spec #662): how many RPHs CAVELMS writes for a Teacher, which a write and a rewrite both use up, and
// editing, copying and deleting never do. The Admin has none.
const (
	rphsPerWeek = 40 // with Teachers Portal Pro, in one School week
	rphsInTrial = 10 // during the Teacher trial, in all
)

// rphLeft is how much of the Weekly RPH limit a Teacher has left now.
type rphLeft struct {
	Left, Max int
	Trial     bool
	Opens     time.Time // when the next School week, and its whole limit, begins
}

// rphThisWeek is the first school day of the School week the Teacher writes in now, Malaysia time: a weekend is the next one's.
func (a *App) rphThisWeek(acc teacherAccess) (time.Time, bool) {
	st, ok := stateOfTeacher(acc)
	if !ok {
		return time.Time{}, false
	}
	return st.Group.WeekStart(a.today()), true
}

// rphLimitOf is the limit the Teacher's access gives: ok is false for the Admin, who has none, and for a Teacher who may not
// write at all.
func rphLimitOf(acc teacherAccess) (max int, trial, ok bool) {
	switch acc.State {
	case teacherTrial:
		return rphsInTrial, true, true
	case teacherPro:
		return rphsPerWeek, false, true
	}
	return 0, false, false
}

// rphWritesMade is how many writes the Teacher has made that the limit counts: all of them during the trial, those of the School
// week starting on week with Pro.
func rphWritesMade(ctx context.Context, q rowQueryer, learnerID int64, trial bool, week time.Time) (made int, err error) {
	query, args := `SELECT count(*) FROM rph_writes WHERE learner_id = $1 AND week_start = $2`, []any{learnerID, week}
	if trial {
		query, args = `SELECT count(*) FROM rph_writes WHERE learner_id = $1`, args[:1]
	}
	if err := q.QueryRowContext(ctx, query, args...).Scan(&made); err != nil {
		return 0, fmt.Errorf("count RPH writes: %w", err)
	}
	return made, nil
}

// rphLeftOf is what the Teacher has left of the limit, or nil when none is shown: the Admin, a lapsed Teacher, and a Teacher with
// no state, who has no School week.
func (a *App) rphLeftOf(ctx context.Context, acc teacherAccess, learnerID int64) (*rphLeft, error) {
	limit, trial, ok := rphLimitOf(acc)
	week, hasWeek := a.rphThisWeek(acc)
	if !ok || !hasWeek {
		return nil, nil
	}
	made, err := rphWritesMade(ctx, a.db, learnerID, trial, week)
	if err != nil {
		return nil, err
	}
	return &rphLeft{Left: max(0, limit-made), Max: limit, Trial: trial, Opens: week.AddDate(0, 0, 7)}, nil
}

// leftText says how many RPHs are left, for the week and write pages; "" when no limit is shown.
func (l *rphLeft) leftText(lang string) string {
	switch {
	case l == nil:
		return ""
	case l.Trial:
		return text.T(lang, "rph.left.trial", l.Left, l.Max)
	}
	return text.T(lang, "rph.left.pro", l.Left, l.Max)
}

// limitText is the reason a Teacher with nothing left is refused.
func (l *rphLeft) limitText(lang string) string {
	if l.Trial {
		return text.T(lang, "rph.err.limit.trial", l.Max, rphsPerWeek)
	}
	return text.T(lang, "rph.err.limit.pro", l.Max, text.Date(lang, l.Opens))
}

// errRPHLimit is mayWriteRPH's refusal for a Teacher who has used up the limit.
var errRPHLimit = errors.New("the Weekly RPH limit is used up")

// mayWriteRPH is where the Weekly RPH limit checks that the Teacher may have one more RPH written, and reserves that write, just
// before the AI is asked. It refuses with errRPHLimit past the limit. The count and the reservation happen under a lock on the
// Teacher's row, so two writes at once never both pass the last place; the lock is held only for that, not while the AI is asked.
// The caller calls release when the write fails or stores nothing, which gives the place back; after a write that is kept, it
// does not. The write counts in the School week it happens in, whatever date its RPH is for.
func (a *App) mayWriteRPH(ctx context.Context, acc teacherAccess, learnerID int64) (release func(), err error) {
	limit, trial, ok := rphLimitOf(acc)
	if acc.Admin() {
		return func() {}, nil
	}
	week, hasWeek := a.rphThisWeek(acc)
	if !ok || !hasWeek {
		return nil, errors.New("write RPH: the account may not write")
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("reserve RPH write: %w", err)
	}
	defer tx.Rollback()
	var locked int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM learners WHERE id = $1 FOR UPDATE`, learnerID).Scan(&locked); err != nil {
		return nil, fmt.Errorf("reserve RPH write: %w", err)
	}
	made, err := rphWritesMade(ctx, tx, learnerID, trial, week)
	if err != nil {
		return nil, err
	}
	if made >= limit {
		return nil, errRPHLimit
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO rph_writes (learner_id, week_start, written_at) VALUES ($1, $2, $3) RETURNING id`, learnerID, week, a.now()).Scan(&id); err != nil {
		return nil, fmt.Errorf("reserve RPH write: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("reserve RPH write: %w", err)
	}
	return func() {
		// Even when the Teacher has left and the request is cancelled, the place goes back.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, err := a.db.ExecContext(ctx, `DELETE FROM rph_writes WHERE id = $1`, id); err != nil {
			a.logError(nil, fmt.Errorf("release RPH write of learner %d: %w", learnerID, err))
		}
	}, nil
}

// previewReadPage is previewPage for a page that only reads a Teacher's own RPHs, which never ends: it lets a Teacher whose
// trial and Pro have ended in too.
func (a *App) previewReadPage(h func(http.ResponseWriter, *http.Request, teacherAccess)) http.HandlerFunc {
	return a.previewAccess(true, h)
}
