package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// The character baseline is number 0 and the 15 reports are 1 to reportCount (pupil_schedule.go). One page and one
// handler write all of them.
const (
	reportBaseline = "baseline"
	reportWeekly   = "weekly"
	reportClosing  = "closing"
)

const maxReportText = 2000

func reportKind(number int) string {
	switch {
	case number == 0:
		return reportBaseline
	case scheduledReport(number).Week == 0:
		return reportClosing
	}
	return reportWeekly
}

// reportOf is report number of a pupil whose first day is fromDay, on the calendar.
func reportOf(number, fromDay int) scheduled {
	if number == 0 {
		return baselineReport(fromDay)
	}
	return scheduledReport(number)
}

// reportRefusal is why report number of p cannot be written on Day today, as a catalog key, or "". The baseline has no
// day of its own: it may be written at any time, and once submitted only the Admin changes it. A report of a Workbook
// is written from its first day until the Workbook closes, and after that by the Admin only.
func reportRefusal(number int, p pupil, today int, submitted, admin bool) refused {
	s := reportOf(number, p.FromDay)
	switch {
	case number == 0 && submitted && !admin:
		return "report.err.locked"
	case number == 0:
		return ""
	case !s.needed(p.FromDay, p.LeftDay) && !submitted:
		return "report.err.not-needed"
	case today < s.Opens:
		return "report.err.not-open"
	case !admin && !bookOpen(s.Book, today):
		return "report.err.closed"
	}
	return ""
}

// reportText is one of the texts a teacher writes: its form field and column, and the text.
type reportText struct{ Field, Value string }

// reportFields are the texts of each kind of report.
var reportFields = map[string][]string{
	reportWeekly:  {"note", "action"},
	reportClosing: {"summary", "achievements", "improvements", "suggestions"},
}

type reportIndicator struct {
	ID     int64
	Name   string
	Cannot bool
	Note   string // the baseline only
}

// reportDoc is what is written of one report of one pupil.
type reportDoc struct {
	Saved                    bool
	SubmittedAt              sql.NullTime
	ObservedFrom, AssessedOn string // as date inputs take them; the baseline only
	Texts                    []reportText
	Indicators               []reportIndicator
}

type rowQuerier interface {
	querier
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// loadReport reads report number of a pupil, with the indicators of the rubric it was saved with, or of the latest
// rubric when none is saved. A report that is not saved comes back empty.
func loadReport(ctx context.Context, q rowQuerier, lang string, pupilID int64, number int) (reportDoc, error) {
	var d reportDoc
	var from, on sql.NullTime
	var note, action, summary, achievements, improvements, suggestions string
	err := q.QueryRowContext(ctx, `SELECT observed_from, assessed_on, note, action, summary, achievements, improvements,
		suggestions, submitted_at FROM pupil_reports WHERE pupil_id = $1 AND number = $2`, pupilID, number).
		Scan(&from, &on, &note, &action, &summary, &achievements, &improvements, &suggestions, &d.SubmittedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return d, err
	}
	d.Saved = err == nil
	if from.Valid {
		d.ObservedFrom = from.Time.Format(time.DateOnly)
	}
	if on.Valid {
		d.AssessedOn = on.Time.Format(time.DateOnly)
	}
	values := map[string]string{"note": note, "action": action, "summary": summary, "achievements": achievements,
		"improvements": improvements, "suggestions": suggestions}
	for _, field := range reportFields[reportKind(number)] {
		d.Texts = append(d.Texts, reportText{field, values[field]})
	}
	rows, err := q.QueryContext(ctx, `SELECT i.id, CASE WHEN $3 = 'en' THEN i.name_en ELSE i.name_ms END,
		coalesce(r.cannot_assess, false), coalesce(r.note, '')
		FROM indicators i LEFT JOIN pupil_report_indicators r ON r.indicator_id = i.id AND r.pupil_id = $1 AND r.number = $2
		WHERE i.rubric_version = coalesce((SELECT x.rubric_version FROM pupil_report_indicators y JOIN indicators x ON x.id = y.indicator_id
			WHERE y.pupil_id = $1 AND y.number = $2 LIMIT 1), (SELECT max(rubric_version) FROM indicators))
		ORDER BY i.position`, pupilID, number, lang)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var i reportIndicator
		if err := rows.Scan(&i.ID, &i.Name, &i.Cannot, &i.Note); err != nil {
			return d, err
		}
		d.Indicators = append(d.Indicators, i)
	}
	return d, rows.Err()
}

// typed is d with what the form holds in place of what is saved: every text with line ends as a textarea counts them.
func (d reportDoc) typed(r *http.Request, number int) reportDoc {
	value := func(name string) string {
		return strings.TrimSpace(strings.ReplaceAll(r.PostFormValue(name), "\r\n", "\n"))
	}
	d.Texts = slices.Clone(d.Texts)
	for i, t := range d.Texts {
		d.Texts[i].Value = value(t.Field)
	}
	d.Indicators = slices.Clone(d.Indicators)
	for i, ind := range d.Indicators {
		id := strconv.FormatInt(ind.ID, 10)
		d.Indicators[i].Cannot = r.PostFormValue("cannot_"+id) == "yes"
		if number == 0 {
			d.Indicators[i].Note = value("note_" + id)
		}
	}
	if number == 0 {
		d.ObservedFrom, d.AssessedOn = value("observed_from"), value("assessed_on")
	}
	return d
}

// checkReport is why d cannot be saved as it is, or "". A submitted report, the baseline included, must also be complete.
// For a Workbook's report that is its due day and every counted day marked.
func (a *App) checkReport(d reportDoc, number int, submit bool, today int, s scheduled, unmarked int) refused {
	tooLong := func(v string) bool { return utf8.RuneCountInString(v) > maxReportText || !storable(v) }
	for _, t := range d.Texts {
		if tooLong(t.Value) {
			return "report.err.text"
		}
	}
	for _, i := range d.Indicators {
		if tooLong(i.Note) {
			return "report.err.text"
		}
	}
	if number != 0 {
		switch {
		case submit && today < s.Due:
			return "report.err.early"
		case submit && unmarked > 0:
			return "report.err.unmarked"
		}
		return ""
	}
	var dates []time.Time
	for _, v := range []string{d.ObservedFrom, d.AssessedOn} {
		if v != "" {
			date, ok := a.pastDate(v)
			if !ok {
				return "report.err.dates"
			}
			dates = append(dates, date)
		}
	}
	if len(dates) == 2 && dates[0].After(dates[1]) {
		return "report.err.dates"
	}
	if submit {
		if len(dates) != 2 {
			return "report.err.dates"
		}
		for _, i := range d.Indicators {
			if i.Note == "" {
				return "report.err.indicators"
			}
		}
	}
	return ""
}

// record is what the Change history keeps of a report: its number, whether it is submitted, and what is filled in.
func (d reportDoc) record(number int) map[string]any {
	rec := map[string]any{"number": number, "submitted": d.SubmittedAt.Valid}
	put := func(key, value string) {
		if value != "" {
			rec[key] = value
		}
	}
	put("observed_from", d.ObservedFrom)
	put("assessed_on", d.AssessedOn)
	for _, t := range d.Texts {
		put(t.Field, t.Value)
	}
	for _, i := range d.Indicators {
		id := strconv.FormatInt(i.ID, 10)
		put("note_"+id, i.Note)
		if i.Cannot {
			rec["cannot_"+id] = true
		}
	}
	return rec
}

// indicatorFields are the indicators' fields in either record of a report, in the order of the indicators' IDs.
func indicatorFields(records ...map[string]any) []string {
	var fields []string
	for _, rec := range records {
		for key := range rec {
			if strings.HasPrefix(key, "note_") || strings.HasPrefix(key, "cannot_") {
				fields = append(fields, key)
			}
		}
	}
	slices.SortFunc(fields, func(x, y string) int {
		xp, xid, _ := strings.Cut(x, "_")
		yp, yid, _ := strings.Cut(y, "_")
		a, _ := strconv.Atoi(xid)
		b, _ := strconv.Atoi(yid)
		if a != b {
			return a - b
		}
		return strings.Compare(xp, yp)
	})
	return slices.Compact(fields)
}

// writeReport saves d in tx. SubmittedAt, once set, stays.
func writeReport(ctx context.Context, tx *sql.Tx, pupilID int64, number int, d reportDoc) error {
	values := map[string]string{}
	for _, t := range d.Texts {
		values[t.Field] = t.Value
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO pupil_reports (pupil_id, number, observed_from, assessed_on, note, action,
		summary, achievements, improvements, suggestions, submitted_at)
		VALUES ($1, $2, NULLIF($3, '')::date, NULLIF($4, '')::date, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (pupil_id, number) DO UPDATE SET observed_from = excluded.observed_from, assessed_on = excluded.assessed_on,
		note = excluded.note, action = excluded.action, summary = excluded.summary, achievements = excluded.achievements,
		improvements = excluded.improvements, suggestions = excluded.suggestions, submitted_at = excluded.submitted_at`,
		pupilID, number, d.ObservedFrom, d.AssessedOn, values["note"], values["action"], values["summary"],
		values["achievements"], values["improvements"], values["suggestions"], d.SubmittedAt); err != nil {
		return err
	}
	for _, i := range d.Indicators {
		if _, err := tx.ExecContext(ctx, `INSERT INTO pupil_report_indicators (pupil_id, number, indicator_id, cannot_assess, note)
			VALUES ($1, $2, $3, $4, $5) ON CONFLICT (pupil_id, number, indicator_id)
			DO UPDATE SET cannot_assess = excluded.cannot_assess, note = excluded.note`,
			pupilID, number, i.ID, i.Cannot, i.Note); err != nil {
			return err
		}
	}
	return nil
}

// readDayMarks are a pupil's marks, by day.
func readDayMarks(ctx context.Context, q querier, pupilID int64) (map[int]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT day, mark FROM pupil_days WHERE pupil_id = $1`, pupilID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	marks := map[int]string{}
	for rows.Next() {
		var day int
		var mark string
		if err := rows.Scan(&day, &mark); err != nil {
			return nil, err
		}
		marks[day] = mark
	}
	return marks, rows.Err()
}

// periodCounts are the marks of the days of s that are p's; needed is false when none of them is.
func periodCounts(s scheduled, p pupil, marks map[int]string) (c dayCounts, needed bool) {
	first, last := s.counted(p.FromDay, p.LeftDay)
	return countDays(marks, first, last), first <= last
}

type reportDay struct {
	Day   int
	Mark  string // "" when unmarked
	Taken bool   // whether the day is one of the pupil's
}

type bookTrendRow struct {
	Week, From, To int // Week is 0 for the last two days of a Workbook
	Needed         bool
	Counts         dayCounts
}

// bookTrend is the four weeks of the Workbook of closing report s, and its last two days.
func bookTrend(s scheduled, p pupil, marks map[int]string) []bookTrendRow {
	var rows []bookTrendRow
	for from := s.From; from <= s.To; from += 7 {
		part := scheduled{From: from, To: min(from+6, s.To)}
		counts, needed := periodCounts(part, p, marks)
		row := bookTrendRow{From: part.From, To: part.To, Needed: needed, Counts: counts}
		if len(rows) < reportsABook-1 {
			row.Week = len(rows) + 1
		}
		rows = append(rows, row)
	}
	return rows
}

type pupilReportPage struct {
	pageBase
	Cohort           seenCohort
	Pupil            pupil
	S                scheduled
	Kind, Name, When string // When is the line under the title
	Status           string
	Doc              reportDoc
	Write            bool   // the form is shown
	Why              string // why it is not, in words
	Shown            bool   // the figures and what is written are shown
	Submitted        bool
	LateDay          int // the Day a baseline was submitted on, when that was not before the pupil's first day
	Days             []reportDay
	Counts           dayCounts
	Trend            []bookTrendRow
	NextBook         int // the Workbook a closing report makes suggestions for, 0 after the last
	Today            string
	Observed         string // the baseline's dates in words, for where they are not typed
	Assessed         string
	Saved            string // "draft", "submitted" or "" after a save
	StartsOn         string // what the form says the start date was
	MaxText          int
}

// renderReport shows report number of pu, with what was typed in place of what is saved when a save was refused.
func (a *App) renderReport(w http.ResponseWriter, r *http.Request, status int, v pupilViewer, pu pupil, number int, errKey refused) {
	ctx := r.Context()
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	d, err := loadReport(ctx, a.db, lang, pu.ID, number)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	marks, err := readDayMarks(ctx, a.db, pu.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	today, _ := cohortDay(v.c.StartsOn, a.now())
	s := reportOf(number, pu.FromDay)
	kind := reportKind(number)
	why := reportRefusal(number, pu, today, d.SubmittedAt.Valid, v.l.IsAdmin)
	p := &pupilReportPage{Cohort: v.c, Pupil: pu, S: s, Kind: kind, Write: why == "",
		// A report that cannot be opened yet, or is not needed, has nothing to show.
		Shown:     why != "report.err.not-open" && why != "report.err.not-needed",
		Status:    s.status(pu.FromDay, pu.LeftDay, today, d.Saved, d.SubmittedAt.Valid),
		Submitted: d.SubmittedAt.Valid, Today: a.today().Format(time.DateOnly), MaxText: maxReportText}
	if saved := r.URL.Query().Get("saved"); saved == "draft" || saved == "submitted" {
		p.Saved = saved
	}
	switch why {
	case "":
	case "report.err.not-open":
		p.Why = text.T(lang, "report.opens", s.Opens, text.Date(lang, dayDate(v.c.StartsOn, s.Opens)))
	default:
		p.Why = text.T(lang, "report.why."+strings.TrimPrefix(string(why), "report.err."))
	}
	p.StartsOn = v.c.StartDate()
	if errKey != "" {
		p.Error = text.T(lang, string(errKey))
		p.StartsOn = r.PostFormValue("starts_on") // a stale page stays stale until it is opened again
		if p.Write {
			d = d.typed(r, number)
		}
	}
	p.Doc = d
	words := func(value string) string {
		if day, err := time.Parse(time.DateOnly, value); err == nil {
			return text.Date(lang, day)
		}
		return "–"
	}
	p.Observed, p.Assessed = words(d.ObservedFrom), words(d.AssessedOn)
	date := func(day int) string { return text.Date(lang, dayDate(v.c.StartsOn, day)) }
	switch kind {
	case reportBaseline:
		p.Name = text.T(lang, "pupils.card.baseline")
		p.When = text.T(lang, "report.before", date(pu.FromDay), pu.FromDay)
		if d.SubmittedAt.Valid {
			if day, _ := cohortDay(v.c.StartsOn, d.SubmittedAt.Time); day >= pu.FromDay {
				p.LateDay = day
			}
		}
	case reportWeekly:
		p.Name = text.T(lang, "report.weekly-title")
		p.When = text.T(lang, "report.week-when", s.Book, s.Week, s.From, s.To, date(s.From), date(s.To))
		first, last := s.counted(pu.FromDay, pu.LeftDay)
		for day := s.From; day <= s.To; day++ {
			p.Days = append(p.Days, reportDay{day, marks[day], first <= day && day <= last})
		}
		p.Counts, _ = periodCounts(s, pu, marks)
	case reportClosing:
		p.Name = text.T(lang, "report.closing-title", s.Book)
		p.When = text.T(lang, "report.closing-when", s.From, s.To, date(s.Due))
		p.Counts, _ = periodCounts(s, pu, marks)
		p.Trend = bookTrend(s, pu, marks)
		if s.Book < cohortDays/phaseDays {
			p.NextBook = s.Book + 1
		}
	}
	a.render(w, r, status, "pupil_report", p)
}

// reportFor is pupilFor with the report number of the {n} path value.
func (a *App) reportFor(w http.ResponseWriter, r *http.Request) (pupilViewer, pupil, int, bool) {
	v, p, ok := a.pupilFor(w, r)
	if !ok {
		return v, p, 0, false
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 0 || n > reportCount || strconv.Itoa(n) != r.PathValue("n") {
		a.notFound(w, r)
		return v, p, 0, false
	}
	return v, p, n, true
}

// showReport is the character baseline or one of the 15 reports of a pupil.
func (a *App) showReport(w http.ResponseWriter, r *http.Request) {
	if v, p, n, ok := a.reportFor(w, r); ok {
		a.renderReport(w, r, http.StatusOK, v, p, n, "")
	}
}

// saveReport saves a report as a draft, or submits it. A submitted report that is corrected stays submitted.
func (a *App) saveReport(w http.ResponseWriter, r *http.Request) {
	v, pu, number, ok := a.reportFor(w, r)
	if !ok {
		return
	}
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	saved := "draft"
	err = a.changing(r, func(tx *sql.Tx, actor int64) error {
		ctx := r.Context()
		// Everything the decision rests on is read again here, with the pupil locked.
		p, err := v.locked(ctx, tx, pu.ID)
		if err != nil {
			return err
		}
		pu = p
		startsOn, err := startAsSeen(ctx, tx, v.c.ID, r.PostFormValue("starts_on"))
		if err != nil {
			return err
		}
		today, _ := cohortDay(startsOn, a.now())
		old, err := loadReport(ctx, tx, lang, p.ID, number)
		if err != nil {
			return err
		}
		if why := reportRefusal(number, p, today, old.SubmittedAt.Valid, v.l.IsAdmin); why != "" {
			return why
		}
		d := old.typed(r, number)
		submit := old.SubmittedAt.Valid || r.PostFormValue("submit") == "yes"
		s := reportOf(number, p.FromDay)
		marks, err := readDayMarks(ctx, tx, p.ID)
		if err != nil {
			return err
		}
		counts, _ := periodCounts(s, p, marks)
		if why := a.checkReport(d, number, submit, today, s, counts.Unmarked); why != "" {
			return why
		}
		if submit {
			saved = "submitted"
			if !d.SubmittedAt.Valid {
				d.SubmittedAt = sql.NullTime{Time: a.now(), Valid: true}
			}
		}
		if err := writeReport(ctx, tx, p.ID, number, d); err != nil {
			return err
		}
		if !old.Saved {
			return recordChange(ctx, tx, actor, actionCreate, kindPupilReport, p.ID, nil, d.record(number))
		}
		return recordChange(ctx, tx, actor, actionUpdate, kindPupilReport, p.ID, old.record(number), d.record(number))
	})
	var why refused
	switch {
	case errors.As(err, &why):
		a.renderReport(w, r, http.StatusUnprocessableEntity, v, pu, number, why)
	case errors.Is(err, sql.ErrNoRows): // erased meanwhile
		a.notFound(w, r)
	case err != nil:
		a.serverError(w, r, err)
	default:
		http.Redirect(w, r, "/my-cohorts/"+strconv.FormatInt(v.c.ID, 10)+"/pupils/"+strconv.FormatInt(pu.ID, 10)+
			"/reports/"+strconv.Itoa(number)+"?saved="+saved, http.StatusSeeOther)
	}
}
