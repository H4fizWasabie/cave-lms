package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// Write my week (spec #662, user stories 29 to 31 and 52) writes every empty Slot of a School week in the background, each
// from the next Standard Pembelajaran for its class group and subject, one AI call and one place in the Weekly RPH limit for
// each RPH, and the week view shows them filling in when the Teacher refreshes it, as a DSKP being read does. It skips the
// Slots weekOfTeacher says need no RPH (a holiday, a public holiday, a Day off), those that have one, and those with no DSKP to
// write from. A run is only in memory, like a bulk DSKP upload: a restart ends it and leaves what was not written empty, to
// write again.

// weekRunKey is a run's School week: the Teacher and the week's first school day, as a date.
type weekRunKey struct {
	learner int64
	week    string
}

// weekRun is a run of Write my week. It changes under App.weekRunMu.
type weekRun struct {
	want, will int            // the empty Slots the week needed, and how many the Weekly RPH limit let the run write
	done       int            // written so far
	pending    map[int64]bool // the Slots, by ref, not tried yet
	failed     map[int64]bool // the Slots that could not be written
	limited    bool           // the limit ran out while it ran
	ended      time.Time      // zero while it runs
}

// weekRunKeep is how long a finished run is still told on the week.
const weekRunKeep = time.Hour

// emptySlot is a Slot of a week that Write my week writes, on its date.
type emptySlot struct {
	date time.Time
	slot slot
}

// emptySlots are the Slots of the week's days (after showRPHs and slotsWithoutDSKP) that Write my week writes, in date and
// time order: no RPH yet, a DSKP to write from, and not on a holiday or a Day off.
func emptySlots(days []weekDay, noDSKP map[int64]bool) (todo []emptySlot) {
	for _, d := range days {
		if d.Off != "" || d.DayOff {
			continue
		}
		date, _ := time.Parse(time.DateOnly, d.Key)
		for _, s := range d.Slots {
			if !d.Written[s.Ref] && !noDSKP[s.Ref] {
				todo = append(todo, emptySlot{date, s.slot})
			}
		}
	}
	return todo
}

// weekRunOf is a copy of the run the Teacher has for the week, which is still told for weekRunKeep after it ends; nil when there is none.
func (a *App) weekRunOf(learnerID int64, start time.Time) *weekRun {
	a.weekRunMu.Lock()
	defer a.weekRunMu.Unlock()
	run := a.weekRuns[weekRunKey{learnerID, start.Format(time.DateOnly)}]
	if run == nil || (!run.ended.IsZero() && a.now().Sub(run.ended) > weekRunKeep) {
		return nil
	}
	c := *run
	c.pending, c.failed = map[int64]bool{}, map[int64]bool{}
	for ref := range run.pending {
		c.pending[ref] = true
	}
	for ref := range run.failed {
		c.failed[ref] = true
	}
	return &c
}

// Running is whether the run is still going.
func (r *weekRun) Running() bool { return r.ended.IsZero() }

// Text is what the week says of the run: how many it writes of how many the week needs, how many are done, how many failed.
func (r *weekRun) Text(lang string) string {
	var out []string
	if r.Running() {
		out = append(out, text.T(lang, "rph.week.writing", r.will, r.want, r.done+len(r.failed)))
	} else {
		out = append(out, text.T(lang, "rph.week.written", r.done, r.want))
	}
	if r.will < r.want || r.limited {
		out = append(out, text.T(lang, "rph.week.limited"))
	}
	if len(r.failed) > 0 {
		out = append(out, text.T(lang, "rph.week.failed", len(r.failed)))
	}
	return strings.Join(out, " ")
}

// teacherWriteWeek starts Write my week for the School week the date in the address falls in, and returns to the week. It
// counts the Slots to write and what is left of the Weekly RPH limit first and writes only what fits; the week says how many
// ("Writing N of the M"). A press while a run for the week is going starts nothing more.
func (a *App) teacherWriteWeek(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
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
	if err != nil || !ok {
		a.notFound(w, r)
		return
	}
	start := st.Group.WeekStart(date)
	t, _, err := a.loadTakwim(r.Context(), weekYear(st.Group, start), st.Group)
	var (
		days   []weekDay
		noDSKP map[int64]bool
		left   *rphLeft
	)
	if err == nil {
		days, _, err = a.weekOfTeacher(r.Context(), lang, l.ID, t, st.Key, strings.Split(acc.Profile.Subjects, ", "), start)
	}
	if err == nil {
		err = a.showRPHs(r.Context(), l.ID, start, days)
	}
	if err == nil {
		noDSKP, err = a.slotsWithoutDSKP(r.Context(), l.ID, days)
	}
	if err == nil {
		left, err = a.rphLeftOf(r.Context(), acc, l.ID)
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	todo := emptySlots(days, noDSKP)
	run := &weekRun{want: len(todo), will: len(todo), pending: map[int64]bool{}, failed: map[int64]bool{}}
	if left != nil {
		run.will = min(run.will, left.Left)
	}
	if run.will == 0 {
		run.ended = a.now() // nothing fits: it says so, and writes none
	}
	todo = todo[:run.will]
	for _, e := range todo {
		run.pending[e.slot.Ref] = true
	}
	key := weekRunKey{l.ID, start.Format(time.DateOnly)}
	if run.want > 0 && a.beginWeekRun(key, run) && run.will > 0 {
		a.reading.Add(1) // Close waits for it, as for a DSKP read
		go a.writeWeek(acc, l.ID, run, todo)
	}
	http.Redirect(w, r, portalPath+"/week/"+key.week, http.StatusSeeOther)
}

// beginWeekRun records run as the week's, unless one is going already; it reports whether it did.
func (a *App) beginWeekRun(key weekRunKey, run *weekRun) bool {
	a.weekRunMu.Lock()
	defer a.weekRunMu.Unlock()
	if old := a.weekRuns[key]; old != nil && old.ended.IsZero() {
		return false
	}
	if a.weekRuns == nil {
		a.weekRuns = map[weekRunKey]*weekRun{}
	}
	for k, old := range a.weekRuns { // forget the runs nobody came back to
		if !old.ended.IsZero() && a.now().Sub(old.ended) > weekRunKeep {
			delete(a.weekRuns, k)
		}
	}
	a.weekRuns[key] = run
	return true
}

// writeWeek writes the Slots of todo one after the other, in order, each stored before the next is asked for, so a Slot of the
// same class group and subject that follows takes the standard after the one just written. A Slot whose write fails stays
// empty and is told as failed; a limit that runs out ends the run.
// ponytail: one at a time, so a week takes as long as its RPHs added up; a few at once if that is too slow, with each Slot's
// standard fixed before they start.
func (a *App) writeWeek(acc teacherAccess, learnerID int64, run *weekRun, todo []emptySlot) {
	defer a.reading.Done()
	a.survive("Write my week", func() {
		defer func() {
			a.weekRunMu.Lock()
			run.ended, run.pending = a.now(), map[int64]bool{}
			a.weekRunMu.Unlock()
		}()
		for _, e := range todo {
			if a.readCtx.Err() != nil {
				return // a restart: what is left stays empty
			}
			err := a.writeNextRPH(a.readCtx, acc, learnerID, e)
			if err != nil && !errors.Is(err, errRPHLimit) && !errors.Is(err, context.Canceled) {
				a.logError(nil, fmt.Errorf("write my week: %w", err))
			}
			a.weekRunMu.Lock()
			delete(run.pending, e.slot.Ref)
			switch {
			case err == nil:
				run.done++
			case errors.Is(err, errRPHLimit):
				run.limited = true
			default:
				run.failed[e.slot.Ref] = true
			}
			limited := run.limited
			a.weekRunMu.Unlock()
			if limited {
				return
			}
		}
	})
}

// errNoDSKPStandard is writeNextRPH's failure when the Slot has no DSKP, or one with no standards, to write from.
var errNoDSKPStandard = errors.New("no standard to write from")

// writeNextRPH writes the RPH of a Slot from the Standard Pembelajaran after the furthest the Teacher's RPHs for its class group
// and subject reached, as the Write page suggests.
func (a *App) writeNextRPH(ctx context.Context, acc teacherAccess, learnerID int64, e emptySlot) error {
	id, found, err := a.dskpForSlot(ctx, learnerID, e.slot.Subject, e.slot.Year)
	if err != nil {
		return err
	}
	var sks []rphSK
	var d dskp
	if found {
		d, sks, found, err = a.openableDSKP(ctx, learnerID, id)
	}
	if err != nil {
		return err
	}
	all, owner := standardsOf(sks)
	if !found || len(all) == 0 {
		return errNoDSKPStandard
	}
	used, err := a.usedStandards(ctx, learnerID, e.slot)
	if err != nil {
		return err
	}
	i := nextStandard(all, used)
	return a.writeSlotRPH(ctx, acc, learnerID, e.date, e.slot, d, []rphPick{{sks[owner[i]], all[i]}})
}
