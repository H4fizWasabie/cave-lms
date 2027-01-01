package app

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// consentForms are the versions of the guardian's consent form, the present one last.
var consentForms = []string{"1"}

// pupil is a child in ADAM 6M (ADR 0037): no Account, never logs in.
type pupil struct {
	ID, SchoolID        int64
	School, Name, Class string
	ConsentOn           time.Time
	ConsentForm         string
	Research            bool
	FromDay, LeftDay    int // LeftDay is 0 until they leave
}

// pupilCode is what a pupil is called where their name must not be.
func pupilCode(id int64) string { return fmt.Sprintf("A6M-%03d", id) }

func (p pupil) Code() string { return pupilCode(p.ID) }

func (p pupil) record(cohortID int64) pupilRecord {
	return pupilRecord{CohortID: cohortID, SchoolID: p.SchoolID, ConsentOn: p.ConsentOn.Format(time.DateOnly),
		ConsentForm: p.ConsentForm, Research: p.Research, FromDay: p.FromDay, LeftDay: p.LeftDay}
}

// pupilViewer is who is asking for the pupils of a Cohort: the Account holder, and the Cohort as cohortFor gave it to
// them for this request.
type pupilViewer struct {
	l *learner
	c seenCohort
}

// mayReachPupils is whether v reaches any pupil of the Cohort at all: the Admin does, and a Monitoring teacher of it.
func (v pupilViewer) mayReachPupils() bool {
	return v.c.Track == trackADAM6M && (v.l.IsAdmin || len(v.c.Schools) > 0)
}

// pupils is the one place that reads pupils, and so decides which v reaches: the Admin every School's, a Monitoring
// teacher only those of their own Schools in this Cohort. With an id it is that pupil or nothing; forUpdate locks the
// rows, which every write of anything about a pupil does first.
func (v pupilViewer) pupils(ctx context.Context, q queryer, id *int64, forUpdate bool) ([]pupil, error) {
	var own []int64
	for _, s := range v.c.Schools {
		own = append(own, s.ID)
	}
	order := "lower(p.name), p.id"
	if forUpdate {
		order = "p.id FOR UPDATE OF p" // one order for everyone who locks several, as startDateFree does
	}
	rows, err := q.QueryContext(ctx, `SELECT p.id, p.school_id, s.name, p.name, p.class, p.consent_on, p.consent_form,
		p.consent_research, p.from_day, coalesce(p.left_day, 0)
		FROM pupils p JOIN schools s ON s.id = p.school_id
		WHERE p.cohort_id = $1 AND ($2 OR p.school_id = ANY($3)) AND ($4::bigint IS NULL OR p.id = $4)
		ORDER BY `+order, v.c.ID, v.l.IsAdmin, own, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []pupil
	for rows.Next() {
		var p pupil
		if err := rows.Scan(&p.ID, &p.SchoolID, &p.School, &p.Name, &p.Class, &p.ConsentOn, &p.ConsentForm, &p.Research, &p.FromDay, &p.LeftDay); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// locked is the pupil with id locked in tx, or sql.ErrNoRows when v does not reach one: it was erased meanwhile.
func (v pupilViewer) locked(ctx context.Context, tx *sql.Tx, id int64) (pupil, error) {
	list, err := v.pupils(ctx, tx, &id, true)
	if err == nil && len(list) == 0 {
		err = sql.ErrNoRows
	}
	if err != nil {
		return pupil{}, err
	}
	return list[0], nil
}

// pupilViewerFor is the viewer of the Cohort named by the {id} path value. When they reach none of its pupils it writes
// the Not found page, the one a missing Cohort gets, and returns false. No browser keeps what these pages show.
func (a *App) pupilViewerFor(w http.ResponseWriter, r *http.Request) (pupilViewer, bool) {
	w.Header().Set("Cache-Control", "no-store")
	l, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return pupilViewer{}, false
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		a.notFound(w, r)
		return pupilViewer{}, false
	}
	c, ok, err := a.cohortFor(r.Context(), l, id)
	if err != nil {
		a.serverError(w, r, err)
		return pupilViewer{}, false
	}
	v := pupilViewer{l, c}
	if !ok || !v.mayReachPupils() {
		a.notFound(w, r)
		return pupilViewer{}, false
	}
	return v, true
}

// pupilFor is pupilViewerFor with the pupil of the {pupil} path value, who must be one the viewer reaches.
func (a *App) pupilFor(w http.ResponseWriter, r *http.Request) (pupilViewer, pupil, bool) {
	v, ok := a.pupilViewerFor(w, r)
	if !ok {
		return v, pupil{}, false
	}
	id, err := strconv.ParseInt(r.PathValue("pupil"), 10, 64)
	if err != nil {
		a.notFound(w, r)
		return v, pupil{}, false
	}
	list, err := v.pupils(r.Context(), a.db, &id, false)
	if err != nil {
		a.serverError(w, r, err)
		return v, pupil{}, false
	}
	if len(list) == 0 {
		a.notFound(w, r)
		return v, pupil{}, false
	}
	return v, list[0], true
}

// savedReports are the reports saved for each of the pupils, by number; true when submitted.
func savedReports(ctx context.Context, q queryer, ids []int64) (map[int64]map[int]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT pupil_id, number, submitted_at IS NOT NULL FROM pupil_reports WHERE pupil_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	saved := map[int64]map[int]bool{}
	for rows.Next() {
		var id int64
		var number int
		var submitted bool
		if err := rows.Scan(&id, &number, &submitted); err != nil {
			return nil, err
		}
		if saved[id] == nil {
			saved[id] = map[int]bool{}
		}
		saved[id][number] = submitted
	}
	return saved, rows.Err()
}

// reportName is "Week 2" or "Book 1 closing".
func reportName(lang string, r scheduled) string {
	if r.Week == 0 {
		return text.T(lang, "pupils.closing", r.Book)
	}
	return text.T(lang, "pupils.week", r.Week)
}

type pupilCard struct{ Title, Text, Href string } // Href is "" when the card leads nowhere

// pupilRow is a pupil as the list shows them: their status, and that of the report being worked on.
type pupilRow struct {
	pupil
	Status, Report string
	Number         int // of that report
}

type pupilListPage struct {
	pageBase
	Cohort           seenCohort
	Day, Book        int // today's, 0 outside Days 1 to 90
	Ended, Erased    bool
	Cards            []pupilCard
	Report, ReportOf string // "Week 2" and "Week 2 report"
	Pupils           []pupilRow
}

// pupilList is an ADAM 6M Cohort's page for who reaches its pupils.
func (a *App) pupilList(w http.ResponseWriter, r *http.Request, v pupilViewer) {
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
	ids := make([]int64, len(pupils))
	for i, p := range pupils {
		ids[i] = p.ID
	}
	saved, err := savedReports(ctx, a.db, ids)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	day, phase := cohortDay(v.c.StartsOn, a.now())
	markDay := min(day, cohortDays)
	marked, err := marksOf(ctx, a.db, ids, markDay, markDay)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	current := scheduledReport(currentReport(day))
	p := &pupilListPage{Cohort: v.c, Book: phase, Ended: day > cohortDays, Erased: r.URL.Query().Get("erased") == "1", Report: reportName(lang, current)}
	if phase != 0 {
		p.Day = day
	}
	p.ReportOf = text.T(lang, "pupils.report-of", p.Report)
	var present, presentMarked, baselines, submitted, drafts, others int
	for _, pu := range pupils {
		of := saved[pu.ID]
		sent, isSaved := of[current.Number]
		row := pupilRow{pupil: pu,
			Status: pupilStatus(pu.FromDay, pu.LeftDay, day, func(n int) bool { return of[n] }),
			Report: current.status(pu.FromDay, pu.LeftDay, day, isSaved, sent), Number: current.Number}
		p.Pupils = append(p.Pupils, row)
		switch {
		case !current.needed(pu.FromDay, pu.LeftDay): // one submitted before the pupil's days changed stays, uncounted
		case row.Report == reportSubmitted:
			submitted++
		case row.Report == reportDraft:
			drafts++
		default:
			others++
		}
		if of[0] {
			baselines++
		}
		if pu.takesPart(markDay) {
			present++
			if marked[pu.ID] != nil {
				presentMarked++
			}
		}
	}
	slices.SortStableFunc(p.Pupils, func(x, y pupilRow) int { // those who left are listed last
		left := func(r pupilRow) int {
			if r.Status == pupilLeft {
				return 1
			}
			return 0
		}
		return cmp.Compare(left(x), left(y))
	})
	// The cards lead to the day marks, and to the first listed pupil with that work still to do.
	base := "/my-cohorts/" + strconv.FormatInt(v.c.ID, 10)
	pupilHref := func(want func(pupilRow) bool, rest string) string {
		if i := slices.IndexFunc(p.Pupils, want); i >= 0 {
			return base + "/pupils/" + strconv.FormatInt(p.Pupils[i].ID, 10) + rest
		}
		return ""
	}
	first := pupilCard{text.T(lang, "pupils.card.days"), text.T(lang, "pupils.card.days-text", markDay, presentMarked, present), base + "/days"}
	if day == 0 {
		first = pupilCard{text.T(lang, "pupils.card.baseline"), text.T(lang, "pupils.card.baseline-text", baselines, len(pupils)),
			pupilHref(func(row pupilRow) bool { return !saved[row.ID][0] }, "/reports/0")}
	}
	report := pupilCard{p.ReportOf, text.T(lang, "pupils.card.report-text", submitted, drafts, others),
		pupilHref(func(row pupilRow) bool {
			return row.Report == reportOpen || row.Report == reportDraft || row.Report == reportOverdue
		},
			"/reports/"+strconv.Itoa(current.Number))}
	schedule := pupilCard{Title: text.T(lang, "pupils.card.schedule"), Text: text.T(lang, "pupils.card.no-next"),
		Href: pupilHref(func(pupilRow) bool { return true }, "")}
	if n := nextReport(day); n != 0 {
		next := scheduledReport(n)
		schedule.Text = text.T(lang, "pupils.card.next", reportName(lang, next), next.Due)
	}
	p.Cards = []pupilCard{first, report, schedule}
	a.render(w, r, http.StatusOK, "pupil_list", p)
}

type reportRow struct {
	scheduled
	Name, Date, Status string
}

type bookSection struct {
	Book, From, To int
	Until          string // the last day the teacher may write its records
	Reports        []reportRow
}

type pupilPage struct {
	pageBase
	Cohort           seenCohort
	Pupil            pupil
	Admin            bool
	Status, Baseline string
	Books            []bookSection
	Dash             pupilDashboard
}

// showPupil is a pupil's page: their details, the baseline and the 15 reports with where each stands.
func (a *App) showPupil(w http.ResponseWriter, r *http.Request) {
	v, pu, ok := a.pupilFor(w, r)
	if !ok {
		return
	}
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	g, err := a.progressOf(r.Context(), v.c.StartsOn, []pupil{pu})
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	of, day := g.saved[pu.ID], g.today
	status := func(n int, s scheduled) string {
		sent, isSaved := of[n]
		return s.status(pu.FromDay, pu.LeftDay, day, isSaved, sent)
	}
	p := &pupilPage{Cohort: v.c, Pupil: pu, Admin: v.l.IsAdmin,
		Status:   pupilStatus(pu.FromDay, pu.LeftDay, day, func(n int) bool { return of[n] }),
		Baseline: status(0, baselineReport(pu.FromDay))}
	for n := 1; n <= reportCount; n++ {
		s := scheduledReport(n)
		if len(p.Books) < s.Book {
			p.Books = append(p.Books, bookSection{Book: s.Book, From: s.From, To: s.Book * phaseDays,
				Until: text.Date(lang, dayDate(v.c.StartsOn, lastEditDay(s.Book)))})
		}
		name := text.T(lang, "pupils.closing", s.Book)
		if s.Week != 0 {
			name = text.T(lang, "pupils.weekly", s.Week)
		}
		book := &p.Books[s.Book-1]
		book.Reports = append(book.Reports, reportRow{s, name, text.DayMonth(lang, dayDate(v.c.StartsOn, s.Due)), status(n, s)})
	}
	p.Dash = g.pupilDashboard(lang, pu)
	a.render(w, r, http.StatusOK, "pupil", p)
}

// pupilInput is the pupil form as typed.
type pupilInput struct {
	Name, Class            string
	SchoolID               int64
	Consent, Research      bool
	ConsentOn, ConsentForm string
	FromDay, LeftDay       string
}

func readPupilInput(r *http.Request) pupilInput {
	school, _ := strconv.ParseInt(r.PostFormValue("school_id"), 10, 64)
	return pupilInput{
		Name: strings.TrimSpace(r.PostFormValue("name")), Class: strings.TrimSpace(r.PostFormValue("class")), SchoolID: school,
		Consent: r.PostFormValue("consent") == "yes", Research: r.PostFormValue("research") == "yes",
		ConsentOn: r.PostFormValue("consent_on"), ConsentForm: r.PostFormValue("consent_form"),
		FromDay: r.PostFormValue("from_day"), LeftDay: r.PostFormValue("left_day"),
	}
}

// pastDate reads a date input that cannot be later than today in Malaysia. A year before 2000 is a typing slip.
func (a *App) pastDate(value string) (time.Time, bool) {
	d, err := time.Parse(time.DateOnly, value)
	return d, err == nil && d.Year() >= 2000 && !d.After(a.today())
}

// consentInto puts what was typed of the guardian's consent into p, and reports whether it can be recorded.
func (a *App) consentInto(in pupilInput, p *pupil) bool {
	on, ok := a.pastDate(in.ConsentOn)
	p.ConsentOn, p.ConsentForm, p.Research = on, in.ConsentForm, in.Research
	return ok && slices.Contains(consentForms, in.ConsentForm)
}

func bidiControl(r rune) bool { return unicode.Is(unicode.Bidi_Control, r) }

// detailsInto puts the name and class into p, and returns the catalog key of why they are refused, or "".
func detailsInto(in pupilInput, p *pupil) string {
	p.Name, p.Class = in.Name, in.Class
	switch {
	case p.Name == "" || utf8.RuneCountInString(p.Name) > 100 || !storable(p.Name) ||
		!strings.ContainsFunc(p.Name, unicode.IsLetter) || strings.ContainsFunc(p.Name, bidiControl):
		return "pupils.err.name" // or one that nobody could see in a list, or that turns the text around it about
	case utf8.RuneCountInString(p.Class) > 40 || !storable(p.Class) || strings.ContainsFunc(p.Class, bidiControl):
		return "pupils.err.class"
	}
	return ""
}

// trackDay reads a Day of the track, from first to 90.
func trackDay(value string, first int) (int, bool) {
	n, err := strconv.Atoi(value)
	return n, err == nil && n >= first && n <= cohortDays
}

type pupilFormPage struct {
	pageBase
	Cohort      seenCohort
	Pupil       pupil // as saved; ID 0 when adding
	Form        pupilInput
	Schools     []school
	Versions    []string
	Today       string
	StartsOn    string // what the form says the start date was
	AskFirstDay bool
}

// pupilSchools are the Schools v may add a pupil to: those with a Monitoring teacher in the Cohort, and for a teacher
// only their own.
func (a *App) pupilSchools(ctx context.Context, q queryer, v pupilViewer) ([]school, error) {
	rows, err := q.QueryContext(ctx, `SELECT s.id, s.name, s.state FROM schools s WHERE EXISTS (SELECT 1 FROM cohort_roles g
		WHERE g.school_id = s.id AND g.cohort_id = $1 AND g.role = $2 AND ($3 OR g.learner_id = $4)) ORDER BY lower(s.name), s.id`,
		v.c.ID, roleMonitoringTeacher, v.l.IsAdmin, v.l.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []school
	for rows.Next() {
		var s school
		if err := rows.Scan(&s.ID, &s.Name, &s.State); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

// renderPupilForm shows the form to add a pupil, or to edit saved, with the catalog key errKey, filled with args, when
// not "".
func (a *App) renderPupilForm(w http.ResponseWriter, r *http.Request, status int, v pupilViewer, saved pupil, in pupilInput, errKey string, args ...any) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	day, _ := cohortDay(v.c.StartsOn, a.now())
	p := &pupilFormPage{Cohort: v.c, Pupil: saved, Form: in, Versions: consentForms, Today: a.today().Format(time.DateOnly),
		StartsOn: v.c.StartDate(), AskFirstDay: saved.ID != 0 || day >= 2}
	if errKey != "" {
		p.Error = text.T(lang, errKey, args...)
		p.StartsOn = r.PostFormValue("starts_on") // a stale page stays stale until it is opened again
	}
	if saved.ID == 0 {
		if p.Schools, err = a.pupilSchools(r.Context(), a.db, v); err != nil {
			a.serverError(w, r, err)
			return
		}
	}
	a.render(w, r, status, "pupil_form", p)
}

func (a *App) newPupil(w http.ResponseWriter, r *http.Request) {
	if v, ok := a.pupilViewerFor(w, r); ok {
		a.renderPupilForm(w, r, http.StatusOK, v, pupil{}, pupilInput{ConsentForm: consentForms[len(consentForms)-1], FromDay: "1"}, "")
	}
}

// createPupil saves the guardian's consent and the pupil together, or nothing.
func (a *App) createPupil(w http.ResponseWriter, r *http.Request) {
	v, ok := a.pupilViewerFor(w, r)
	if !ok {
		return
	}
	in := readPupilInput(r)
	fail := func(key string) { a.renderPupilForm(w, r, http.StatusUnprocessableEntity, v, pupil{}, in, key) }
	p := pupil{FromDay: 1}
	errKey := ""
	if !in.Consent {
		errKey = "pupils.err.consent"
	} else if !a.consentInto(in, &p) {
		errKey = "pupils.err.consent-details"
	}
	if errKey != "" {
		in.Name, in.Class = "", "" // without consent nothing of the child is kept, not even in the form
		fail(errKey)
		return
	}
	if key := detailsInto(in, &p); key != "" {
		fail(key)
		return
	}
	err := a.changing(r, func(tx *sql.Tx, actor int64) error {
		ctx := r.Context()
		// Held until the pupil is saved: a change of the start date, or a deletion of the Cohort, waits for it.
		if _, err := tx.ExecContext(ctx, `SELECT 1 FROM cohorts WHERE id = $1 FOR KEY SHARE`, v.c.ID); err != nil {
			return err
		}
		startsOn, err := startAsSeen(ctx, tx, v.c.ID, r.PostFormValue("starts_on"))
		if err != nil {
			return err
		}
		schools, err := a.pupilSchools(ctx, tx, v)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(schools, func(s school) bool { return s.ID == in.SchoolID }) {
			return refused("invite.err.school")
		}
		p.SchoolID = in.SchoolID
		if day, _ := cohortDay(startsOn, a.now()); day >= 2 && in.FromDay != "" {
			from, ok := trackDay(in.FromDay, 1)
			if !ok {
				return refused("pupils.err.days")
			}
			p.FromDay = from
		}
		var id int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO pupils (cohort_id, school_id, name, class, consent_on, consent_form, consent_research, from_day)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
			v.c.ID, p.SchoolID, p.Name, p.Class, p.ConsentOn, p.ConsentForm, p.Research, p.FromDay).Scan(&id); err != nil {
			return err
		}
		return recordChange(ctx, tx, actor, actionCreate, kindPupil, id, nil, p.record(v.c.ID))
	})
	var why refused
	switch {
	case errors.As(err, &why):
		fail(string(why))
	case errors.Is(err, sql.ErrNoRows): // the Cohort is gone
		a.notFound(w, r)
	case isForeignKeyError(err): // the School is gone
		fail("invite.err.gone")
	case err != nil:
		a.serverError(w, r, err)
	default:
		http.Redirect(w, r, "/my-cohorts/"+strconv.FormatInt(v.c.ID, 10), http.StatusSeeOther)
	}
}

func (a *App) editPupilForm(w http.ResponseWriter, r *http.Request) {
	v, p, ok := a.pupilFor(w, r)
	if !ok {
		return
	}
	in := pupilInput{Name: p.Name, Class: p.Class, Research: p.Research, ConsentOn: p.ConsentOn.Format(time.DateOnly),
		ConsentForm: p.ConsentForm, FromDay: strconv.Itoa(p.FromDay)}
	if p.LeftDay != 0 {
		in.LeftDay = strconv.Itoa(p.LeftDay)
	}
	a.renderPupilForm(w, r, http.StatusOK, v, p, in, "")
}

// updatePupil saves a pupil's name, class, consent details and first and last days. The School stays.
func (a *App) updatePupil(w http.ResponseWriter, r *http.Request) {
	v, saved, ok := a.pupilFor(w, r)
	if !ok {
		return
	}
	in := readPupilInput(r)
	fail := func(key string, args ...any) {
		a.renderPupilForm(w, r, http.StatusUnprocessableEntity, v, saved, in, key, args...)
	}
	p := saved
	if !a.consentInto(in, &p) {
		fail("pupils.err.consent-details")
		return
	}
	if key := detailsInto(in, &p); key != "" {
		fail(key)
		return
	}
	p.LeftDay = 0
	from, fromOK := trackDay(in.FromDay, 1)
	leftOK := true
	if in.LeftDay != "" {
		p.LeftDay, leftOK = trackDay(in.LeftDay, from)
	}
	if !fromOK || !leftOK {
		fail("pupils.err.days")
		return
	}
	p.FromDay = from
	err := a.changing(r, func(tx *sql.Tx, actor int64) error {
		ctx := r.Context()
		old, err := v.locked(ctx, tx, p.ID)
		if err != nil {
			return err
		}
		startsOn, err := startAsSeen(ctx, tx, v.c.ID, r.PostFormValue("starts_on"))
		if err != nil {
			return err
		}
		if p.FromDay != old.FromDay || p.LeftDay != old.LeftDay {
			if !v.l.IsAdmin {
				today, _ := cohortDay(startsOn, a.now())
				if err := teacherMayMoveDays(ctx, tx, old, p, today); err != nil {
					return err
				}
			}
			if err := fitDays(ctx, tx, actor, p); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE pupils SET name = $2, class = $3, consent_on = $4, consent_form = $5,
			consent_research = $6, from_day = $7, left_day = NULLIF($8::int, 0) WHERE id = $1`,
			p.ID, p.Name, p.Class, p.ConsentOn, p.ConsentForm, p.Research, p.FromDay, p.LeftDay); err != nil {
			return err
		}
		// The history holds no name or class, only that one changed.
		after := p.record(v.c.ID)
		after.NameChanged, after.ClassChanged = p.Name != old.Name, p.Class != old.Class
		return recordChange(ctx, tx, actor, actionUpdate, kindPupil, p.ID, old.record(v.c.ID), after)
	})
	var why refused
	var outside daysOutside
	switch {
	case errors.Is(err, sql.ErrNoRows):
		a.notFound(w, r)
	case errors.As(err, &why):
		fail(string(why))
	case errors.As(err, &outside):
		fail("pupils.err.outside", strings.Join(outside, ", "))
	case err != nil:
		a.serverError(w, r, err)
	default:
		http.Redirect(w, r, "/my-cohorts/"+strconv.FormatInt(v.c.ID, 10)+"/pupils/"+strconv.FormatInt(p.ID, 10), http.StatusSeeOther)
	}
}

// teacherMayMoveDays refuses a teacher new first and last days that change what is settled: a day of a closed Pupil
// workbook taken in or left out, which would also make its overdue reports not needed, or a day added to what a
// submitted report counts. Those are for the Admin. The pupil is locked in tx.
func teacherMayMoveDays(ctx context.Context, tx *sql.Tx, old, p pupil, today int) error {
	saved, err := savedReports(ctx, tx, []int64{p.ID})
	if err != nil {
		return err
	}
	for day := 1; day <= cohortDays; day++ {
		if old.takesPart(day) == p.takesPart(day) {
			continue
		}
		if !bookOpen(bookOf(day), today) {
			return refused("pupils.err.days-admin")
		}
		for number, submitted := range saved[p.ID] {
			if s := scheduledReport(number); number > 0 && submitted && p.takesPart(day) && s.From <= day && day <= s.To {
				return refused("pupils.err.days-admin")
			}
		}
	}
	return nil
}

// daysOutside are the days that have an On the day or Late mark and are not among those a form asks for.
type daysOutside []string

func (daysOutside) Error() string { return "On the day or Late marks lie outside the pupil's days" }

// fitDays makes the marks of p, locked in tx, fit p's days. Nobody can clear a mark, so the Missed ones outside are
// removed, each with its line of the history: one given after a pupil left would otherwise hold them there. On the day
// or Late outside says the pupil did take part: those days are returned as daysOutside and nothing is removed. Reports
// stay as they are, and those outside count as not needed.
func fitDays(ctx context.Context, tx *sql.Tx, actor int64, p pupil) error {
	marks, err := marksOf(ctx, tx, []int64{p.ID}, 1, cohortDays)
	if err != nil {
		return err
	}
	var missed []int
	var filled daysOutside
	for day := 1; day <= cohortDays; day++ {
		switch mark := marks[p.ID][day]; {
		case mark == "" || p.takesPart(day):
		case mark == "missed":
			missed = append(missed, day)
		default:
			filled = append(filled, strconv.Itoa(day))
		}
	}
	if filled != nil {
		return filled
	}
	for _, day := range missed {
		if _, err := tx.ExecContext(ctx, `DELETE FROM pupil_days WHERE pupil_id = $1 AND day = $2`, p.ID, day); err != nil {
			return err
		}
		if err := recordChange(ctx, tx, actor, actionDelete, kindPupilDay, p.ID, dayRecord{day, "missed"}, nil); err != nil {
			return err
		}
	}
	return nil
}

type pupilErasePage struct {
	pageBase
	Cohort             seenCohort
	Pupil              pupil
	WithdrawnOn, Today string
}

// eraserFor is pupilFor for erasing, which is for the Admin only.
func (a *App) eraserFor(w http.ResponseWriter, r *http.Request) (pupilViewer, pupil, bool) {
	v, p, ok := a.pupilFor(w, r)
	if ok && !v.l.IsAdmin {
		a.notFound(w, r)
		ok = false
	}
	return v, p, ok
}

func (a *App) renderErase(w http.ResponseWriter, r *http.Request, status int, v pupilViewer, p pupil, withdrawnOn, errKey string) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	page := &pupilErasePage{Cohort: v.c, Pupil: p, WithdrawnOn: withdrawnOn, Today: a.today().Format(time.DateOnly)}
	if errKey != "" {
		page.Error = text.T(lang, errKey)
	}
	a.render(w, r, status, "pupil_erase", page)
}

func (a *App) erasePupilForm(w http.ResponseWriter, r *http.Request) {
	if v, p, ok := a.eraserFor(w, r); ok {
		a.renderErase(w, r, http.StatusOK, v, p, "", "")
	}
}

// erasePupil removes everything about a pupil whose guardian has withdrawn consent, once the Admin has typed the code:
// the pupil, with their marks and reports, then the values of every history line about them. One line stays, which says
// that a pupil was erased and when consent was withdrawn, and not who.
func (a *App) erasePupil(w http.ResponseWriter, r *http.Request) {
	v, p, ok := a.eraserFor(w, r)
	if !ok {
		return
	}
	withdrawnOn := r.PostFormValue("withdrawn_on")
	if _, ok := a.pastDate(withdrawnOn); !ok {
		a.renderErase(w, r, http.StatusUnprocessableEntity, v, p, withdrawnOn, "pupils.err.withdrawn")
		return
	}
	if !strings.EqualFold(strings.TrimSpace(r.PostFormValue("code")), p.Code()) {
		a.renderErase(w, r, http.StatusUnprocessableEntity, v, p, withdrawnOn, "pupils.err.code")
		return
	}
	err := a.changing(r, func(tx *sql.Tx, actor int64) error {
		ctx := r.Context()
		// In this order: the database lets a line be emptied only once its pupil is gone.
		if _, err := v.locked(ctx, tx, p.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM pupils WHERE id = $1`, p.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE change_history SET before = NULL, after = NULL, entity_id = 0
			WHERE entity = ANY($2) AND entity_id = $1`, p.ID, pupilKinds); err != nil {
			return err
		}
		return recordChange(ctx, tx, actor, actionDelete, kindPupil, 0, withdrawalRecord{withdrawnOn}, nil)
	})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		a.notFound(w, r)
	case err != nil:
		a.serverError(w, r, err)
	default:
		http.Redirect(w, r, "/my-cohorts/"+strconv.FormatInt(v.c.ID, 10)+"?erased=1", http.StatusSeeOther)
	}
}
