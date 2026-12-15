package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/takwim"
	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// maxMurid is the most murid a Slot may say it has.
const maxMurid = 200

// weekReach is how many days after a School week's first school day a version of My schedule may take effect and still
// belong to that week. A Teacher who moves to a state of the other group in mid-week has their week begin a day earlier or
// later, and the week keeps the Slots it had.
const weekReach = 4

// slot is one Slot of My schedule: Start and End are minutes after midnight, and Murid is 0 when the Teacher gave none.
type slot struct {
	Ref                    int64
	Day                    time.Weekday
	Start, End             int
	Subject, Year, Classes string
	Murid                  int
}

// minutesText writes minutes after midnight as "07:30".
func minutesText(m int) string { return fmt.Sprintf("%02d:%02d", m/60, m%60) }

// When is the Slot's start and end, as "07:30 – 08:30".
func (s slot) When() string { return minutesText(s.Start) + " – " + minutesText(s.End) }

// slotsOfWeek is the Slots of the School week that starts on start (its first school day, a calendar date): those of the
// latest version of My schedule taking effect in or before that week. A Teacher with no version yet, or none that early,
// has no Slots. Every other part of the portal that needs a week's Slots asks here.
func (a *App) slotsOfWeek(ctx context.Context, q queryer, learnerID int64, start time.Time) ([]slot, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT ref, weekday, start_min, end_min, subject, year, classes, COALESCE(murid, 0)
		FROM teacher_slots
		WHERE learner_id = $1 AND from_date = (
			SELECT max(from_date) FROM teacher_schedules WHERE learner_id = $1 AND from_date <= $2::date + $3::int)
		ORDER BY weekday, start_min, ref`, learnerID, start, weekReach)
	if err != nil {
		return nil, fmt.Errorf("look up Slots: %w", err)
	}
	defer rows.Close()
	var slots []slot
	for rows.Next() {
		var s slot
		if err := rows.Scan(&s.Ref, &s.Day, &s.Start, &s.End, &s.Subject, &s.Year, &s.Classes, &s.Murid); err != nil {
			return nil, fmt.Errorf("read Slot: %w", err)
		}
		slots = append(slots, s)
	}
	return slots, rows.Err()
}

// errNoSlot is a change to a Slot the Teacher does not have in their current week.
var errNoSlot = errors.New("no such Slot")

// changeSchedule applies a change to My schedule from the School week starting on start: change is given the Slots in force
// that week and returns the Slots there should be. They become the version taking effect that week, replacing any the
// Teacher already made in it, so a week has at most one version; earlier weeks keep theirs.
func (a *App) changeSchedule(ctx context.Context, learnerID int64, start time.Time, change func([]slot) ([]slot, error)) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("change My schedule: %w", err)
	}
	defer tx.Rollback()
	// One change at a time for a Teacher, so two at once cannot each start from the Slots the other has since replaced.
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM teacher_profiles WHERE learner_id = $1 FOR UPDATE`, learnerID); err != nil {
		return fmt.Errorf("lock Teacher profile: %w", err)
	}
	slots, err := a.slotsOfWeek(ctx, tx, learnerID, start)
	if err != nil {
		return err
	}
	if slots, err = change(slots); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM teacher_schedules WHERE learner_id = $1 AND from_date >= $2`, learnerID, start); err != nil {
		return fmt.Errorf("replace this week's version: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO teacher_schedules (learner_id, from_date) VALUES ($1, $2)`, learnerID, start); err != nil {
		return fmt.Errorf("save version: %w", err)
	}
	for _, s := range slots {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO teacher_slots (learner_id, from_date, ref, weekday, start_min, end_min, subject, year, classes, murid)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, 0))`,
			learnerID, start, s.Ref, int(s.Day), s.Start, s.End, s.Subject, s.Year, s.Classes, s.Murid); err != nil {
			return fmt.Errorf("save Slot: %w", err)
		}
	}
	return tx.Commit()
}

// teacherStates lists the states of both groups by name, for the Teacher profile's picker.
func teacherStates() []takwim.State {
	states := slices.Concat(takwim.StatesOf(takwim.GroupA), takwim.StatesOf(takwim.GroupB))
	slices.SortFunc(states, func(x, y takwim.State) int { return strings.Compare(x.Name, y.Name) })
	return states
}

// stateByKey is the state with that key, and false when there is none.
func stateByKey(key string) (takwim.State, bool) {
	i := slices.IndexFunc(teacherStates(), func(s takwim.State) bool { return s.Key == key })
	if i < 0 {
		return takwim.State{}, false
	}
	return teacherStates()[i], true
}

// scheduleForm is a Slot form as typed.
type scheduleForm struct{ Day, Start, End, Subject, Year, Classes, Murid string }

// scheduleErrs is what is wrong with each field of a Slot form, in the page's language.
type scheduleErrs struct{ Day, Start, End, Subject, Year, Classes, Murid string }

func (e scheduleErrs) any() bool { return e != scheduleErrs{} }

// slotView is a Slot on the page, with the hue of its subject (1 to 6).
type slotView struct {
	slot
	Hue int
}

// scheduleDay is one day of the week with its Slots.
type scheduleDay struct {
	Day    int // the weekday, 0 for Sunday
	Slots  []slotView
	Others bool // a day the Teacher's state has no school on, shown because it still has Slots
}

// schedulePage is My schedule: the week of days, and the form to add a Slot or, with Ref set, to change that one.
type schedulePage struct {
	portalPage
	group      takwim.Group
	start      time.Time // the first school day of the current School week
	NeedState  bool      // the Teacher has not chosen a state, so there is no week to show
	From       string    // start, as a date in the page's language
	Days       []scheduleDay
	DayOptions []int // the weekdays a Slot may be on
	Subjects   []string
	Years      []string
	Ref        int64 // the Slot being changed, 0 when adding one
	Form       scheduleForm
	Errs       scheduleErrs
}

// previewPage is teacherPage for a page of the redesigned portal, which is a 404 for anyone but the Admin until #676.
func (a *App) previewPage(h func(http.ResponseWriter, *http.Request, teacherAccess)) http.HandlerFunc {
	return a.previewAccess(false, h)
}

// previewAccess is previewPage, which also lets in a Teacher whose trial and Pro have ended when lapsedToo.
func (a *App) previewAccess(lapsedToo bool, h func(http.ResponseWriter, *http.Request, teacherAccess)) http.HandlerFunc {
	return a.portalAccess(lapsedToo, func(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
		if !acc.Admin() && !a.previewOpen {
			a.notFound(w, r)
			return
		}
		h(w, r, acc)
	})
}

// newSchedulePage starts My schedule's page: the Teacher's group, the current School week and what a Slot's fields may be.
func (a *App) newSchedulePage(acc teacherAccess) *schedulePage {
	p := &schedulePage{portalPage: portalPage{Section: "schedule", Access: acc}}
	if acc.Profile != nil {
		if st, ok := stateByKey(acc.Profile.State); ok {
			p.group = st.Group
		}
	}
	if p.group == "" {
		p.NeedState = true
		return p
	}
	now := a.now().In(malaysia)
	p.start = p.group.WeekStart(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC))
	p.Subjects, p.Years = strings.Split(acc.Profile.Subjects, ", "), acc.Profile.Years
	for _, d := range p.group.SchoolDays() {
		p.DayOptions = append(p.DayOptions, int(d))
	}
	return p
}

// showSlots fills the week's days with slots: the group's school days in order, then any other day that has a Slot, as when
// the Teacher moved to a state of the other group. A subject keeps the hue of its place in the Teacher profile.
func (p *schedulePage) showSlots(slots []slot) {
	byDay := map[int][]slotView{}
	for _, s := range slots {
		byDay[int(s.Day)] = append(byDay[int(s.Day)], slotView{s, subjectHue(p.Subjects, s.Subject)})
	}
	p.Days = nil
	for _, d := range p.DayOptions {
		p.Days = append(p.Days, scheduleDay{Day: d, Slots: byDay[d]})
		delete(byDay, d)
	}
	for d := range 7 {
		if byDay[d] != nil {
			p.Days = append(p.Days, scheduleDay{Day: d, Slots: byDay[d], Others: true})
		}
	}
}

// load reads the current week's Slots onto the page, and the date a change applies from in lang.
func (a *App) loadSchedule(ctx context.Context, l *learner, p *schedulePage, lang string) error {
	p.From = text.Date(lang, p.start)
	slots, err := a.slotsOfWeek(ctx, a.db, l.ID, p.start)
	if err != nil {
		return err
	}
	p.showSlots(slots)
	return nil
}

// scheduleRequest is what every My schedule handler starts from: the Admin's account, language and a page for them.
func (a *App) scheduleRequest(w http.ResponseWriter, r *http.Request, acc teacherAccess) (l *learner, lang string, p *schedulePage, ok bool) {
	l, err := a.currentLearner(r)
	if err == nil {
		lang, err = a.language(r)
	}
	if err != nil {
		a.serverError(w, r, err)
		return nil, "", nil, false
	}
	return l, lang, a.newSchedulePage(acc), true
}

// renderSchedule shows the page with the status given, loading its week first.
func (a *App) renderSchedule(w http.ResponseWriter, r *http.Request, l *learner, lang string, p *schedulePage, status int) {
	if p.NeedState {
		a.render(w, r, status, "teachers_schedule", p)
		return
	}
	if err := a.loadSchedule(r.Context(), l, p, lang); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, status, "teachers_schedule", p)
}

// teacherSchedule is My schedule: the week of days and the form to add a Slot.
func (a *App) teacherSchedule(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
	l, lang, p, ok := a.scheduleRequest(w, r, acc)
	if !ok {
		return
	}
	a.renderSchedule(w, r, l, lang, p, http.StatusOK)
}

// refOf reads the Slot a request names from its address; ok is false for anything that is not a number.
func refOf(r *http.Request) (ref int64, ok bool) {
	ref, err := strconv.ParseInt(r.PathValue("ref"), 10, 64)
	return ref, err == nil && ref > 0
}

// teacherSlotForm is My schedule with one Slot's form filled in to change.
func (a *App) teacherSlotForm(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
	l, lang, p, ok := a.scheduleRequest(w, r, acc)
	if !ok {
		return
	}
	ref, ok := refOf(r)
	if p.NeedState || !ok {
		a.notFound(w, r)
		return
	}
	slots, err := a.slotsOfWeek(r.Context(), a.db, l.ID, p.start)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	i := slices.IndexFunc(slots, func(s slot) bool { return s.Ref == ref })
	if i < 0 {
		a.notFound(w, r)
		return
	}
	s := slots[i]
	p.Ref, p.Form = ref, scheduleForm{strconv.Itoa(int(s.Day)), minutesText(s.Start), minutesText(s.End), s.Subject, s.Year, s.Classes, ""}
	if s.Murid > 0 {
		p.Form.Murid = strconv.Itoa(s.Murid)
	}
	a.renderSchedule(w, r, l, lang, p, http.StatusOK)
}

// readSlot reads a Slot form into p.Form and checks it, putting what is wrong on p.Errs; ok is false when anything is.
// The subject is taken as the Teacher profile spells it.
func (p *schedulePage) readSlot(r *http.Request, lang string) (s slot, ok bool) {
	f := scheduleForm{
		Day: strings.TrimSpace(r.PostFormValue("day")), Start: strings.TrimSpace(r.PostFormValue("start")), End: strings.TrimSpace(r.PostFormValue("end")),
		Subject: strings.TrimSpace(r.PostFormValue("subject")), Year: strings.TrimSpace(r.PostFormValue("year")),
		Classes: r.PostFormValue("classes"), Murid: strings.TrimSpace(r.PostFormValue("murid")),
	}
	p.Form = f
	var e scheduleErrs
	if day, err := strconv.Atoi(f.Day); err == nil && slices.Contains(p.DayOptions, day) {
		s.Day = time.Weekday(day)
	} else {
		e.Day = text.T(lang, "teachers.schedule.err.day")
	}
	start, startErr := time.Parse("15:04", f.Start)
	end, endErr := time.Parse("15:04", f.End)
	s.Start, s.End = start.Hour()*60+start.Minute(), end.Hour()*60+end.Minute()
	switch {
	case startErr != nil:
		e.Start = text.T(lang, "teachers.schedule.err.times")
	case endErr != nil:
		e.End = text.T(lang, "teachers.schedule.err.times")
	case s.End <= s.Start:
		e.End = text.T(lang, "teachers.schedule.err.order")
	}
	if i := slices.IndexFunc(p.Subjects, func(x string) bool { return strings.EqualFold(x, f.Subject) }); i >= 0 {
		s.Subject = p.Subjects[i]
	} else {
		e.Subject = text.T(lang, "teachers.schedule.err.subject")
	}
	if slices.Contains(p.Years, f.Year) {
		s.Year = f.Year
	} else {
		e.Year = text.T(lang, "teachers.schedule.err.year")
	}
	var classesOK bool
	if s.Classes, classesOK = cleanSubjects(f.Classes); !classesOK { // classes are typed as subjects are: commas between, no repeats
		e.Classes = text.T(lang, "teachers.schedule.err.classes")
	}
	if f.Murid != "" {
		if n, err := strconv.Atoi(f.Murid); err == nil && n >= 1 && n <= maxMurid {
			s.Murid = n
		} else {
			e.Murid = text.T(lang, "teachers.schedule.err.murid")
		}
	}
	p.Errs = e
	return s, !e.any()
}

// saveSlot adds a Slot to My schedule from this School week on, or with a ref in its address, changes that one.
func (a *App) saveSlot(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
	l, lang, p, ok := a.scheduleRequest(w, r, acc)
	if !ok {
		return
	}
	if p.NeedState {
		a.renderSchedule(w, r, l, lang, p, http.StatusUnprocessableEntity)
		return
	}
	var ref int64
	if r.PathValue("ref") != "" {
		if ref, ok = refOf(r); !ok {
			a.notFound(w, r)
			return
		}
	}
	p.Ref = ref
	s, ok := p.readSlot(r, lang)
	if !ok {
		a.renderSchedule(w, r, l, lang, p, http.StatusUnprocessableEntity)
		return
	}
	if ref == 0 {
		if err := a.db.QueryRowContext(r.Context(), `SELECT nextval('teacher_slot_refs')`).Scan(&ref); err != nil {
			a.serverError(w, r, fmt.Errorf("name Slot: %w", err))
			return
		}
	}
	s.Ref = ref
	err := a.changeSchedule(r.Context(), l.ID, p.start, func(slots []slot) ([]slot, error) {
		if p.Ref == 0 {
			return append(slots, s), nil
		}
		i := slices.IndexFunc(slots, func(x slot) bool { return x.Ref == p.Ref })
		if i < 0 {
			return nil, errNoSlot
		}
		slots[i] = s
		return slots, nil
	})
	a.finishScheduleChange(w, r, err)
}

// removeSlot removes a Slot from My schedule from this School week on.
func (a *App) removeSlot(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
	l, _, p, ok := a.scheduleRequest(w, r, acc)
	if !ok {
		return
	}
	ref, ok := refOf(r)
	if p.NeedState || !ok {
		a.notFound(w, r)
		return
	}
	err := a.changeSchedule(r.Context(), l.ID, p.start, func(slots []slot) ([]slot, error) {
		i := slices.IndexFunc(slots, func(x slot) bool { return x.Ref == ref })
		if i < 0 {
			return nil, errNoSlot
		}
		return slices.Delete(slots, i, i+1), nil
	})
	a.finishScheduleChange(w, r, err)
}

// finishScheduleChange answers a change to My schedule: back to the week, a 404 for a Slot that is not there.
func (a *App) finishScheduleChange(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, errNoSlot):
		a.notFound(w, r)
	case err != nil:
		a.serverError(w, r, err)
	default:
		http.Redirect(w, r, portalPath+"/schedule", http.StatusSeeOther)
	}
}
