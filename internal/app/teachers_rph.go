package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/H4fizWasabie/cave-lms/internal/aiwriter"
	"github.com/H4fizWasabie/cave-lms/internal/takwim"
	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// An RPH (ADR 0035) is written by CAVELMS's AI for one Slot on one date, from the Standard Pembelajaran the Teacher picked, which
// by default is the next one after the furthest this class and subject reached. It is kept with a copy of the Slot's details
// and of the DSKP's words, so what My schedule or the DSKP does later never changes it. The Teacher then edits its
// headings and types its reflection (saveRPH), rewrites it (rewriteRPH), copies it to another Slot (teacherCopy) or deletes it
// (deleteRPH); the week lists it under its day even when its Slot is gone from My schedule (showRPHs).

// maxRPHStandards is the most Standard Pembelajaran one RPH may be written from.
const maxRPHStandards = 10

// nextStandard is the index in sps, a DSKP's Standard Pembelajaran in its order, of the one to suggest after the codes in used
// were taught: the one following the furthest of them in the DSKP's order, whatever order they were taught in; the first when
// none was; the last again when the last was reached, as there is none after it. -1 when sps is empty.
func nextStandard(sps []rphSP, used []string) int {
	if len(sps) == 0 {
		return -1
	}
	furthest := -1
	for i, sp := range sps {
		if slices.Contains(used, sp.Code) {
			furthest = i
		}
	}
	return min(furthest+1, len(sps)-1)
}

// classKey names a Slot's class group: its classes lower-cased and sorted, so classes taught together are one group whatever
// order they were typed in, and one of them alone is another.
func classKey(classes string) string {
	parts := strings.Split(strings.ToLower(classes), ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	slices.Sort(parts)
	return strings.Join(parts, "|")
}

// usedStandards is the codes of the Standard Pembelajaran the Teacher's RPHs for the Slot's class group and subject were
// written from.
func (a *App) usedStandards(ctx context.Context, learnerID int64, s slot) ([]string, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT classes, sp_codes FROM rphs WHERE learner_id = $1 AND lower(subject) = lower($2) AND year = $3`, learnerID, s.Subject, s.Year)
	if err != nil {
		return nil, fmt.Errorf("look up the standards used: %w", err)
	}
	defer rows.Close()
	var used []string
	for rows.Next() {
		var classes, codes string
		if err := rows.Scan(&classes, &codes); err != nil {
			return nil, fmt.Errorf("read the standards used: %w", err)
		}
		if classKey(classes) == classKey(s.Classes) {
			used = append(used, strings.Split(codes, ",")...)
		}
	}
	return used, rows.Err()
}

// dskpForSlot is the DSKP an RPH for the subject and year is written from, ignoring case in the subject: the library's published
// one, else the Teacher's own upload once read. ok is false when there is none.
func (a *App) dskpForSlot(ctx context.Context, learnerID int64, subject, year string) (id int64, ok bool, err error) {
	err = a.db.QueryRowContext(ctx, `
		SELECT id FROM dskps
		WHERE lower(subject) = lower($2) AND year = $3 AND ((owner_id IS NULL AND state = 'published') OR (owner_id = $1 AND state = 'draft'))
		ORDER BY owner_id IS NULL DESC, id DESC LIMIT 1`, learnerID, subject, year).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil, err
}

// slotOn is the Slot with ref the Teacher has on date and the first school day of its School week. ok is false unless date is
// a day with school for the Teacher's state, in a week whose Slots include one with that ref on that weekday.
func (a *App) slotOn(ctx context.Context, acc teacherAccess, learnerID int64, date time.Time, ref int64) (s slot, start time.Time, ok bool, err error) {
	st, ok := stateOfTeacher(acc)
	if !ok {
		return s, start, false, nil
	}
	start = st.Group.WeekStart(date)
	t, _, err := a.loadTakwim(ctx, weekYear(st.Group, start), st.Group)
	if err != nil {
		return s, start, false, err
	}
	if !slices.ContainsFunc(t.WeekDays(st.Key, start), func(d takwim.Day) bool { return d.Date.Equal(date) && d.School() }) {
		return s, start, false, nil
	}
	off, err := a.daysOffOfWeek(ctx, learnerID, start)
	if err != nil || off[date.Format(time.DateOnly)] {
		return s, start, false, err // a Day off's Slots need no RPH
	}
	slots, err := a.slotsOfWeek(ctx, a.db, learnerID, start)
	if err != nil {
		return s, start, false, err
	}
	i := slices.IndexFunc(slots, func(x slot) bool { return x.Ref == ref && x.Day == date.Weekday() })
	if i < 0 {
		return s, start, false, nil
	}
	return slots[i], start, true, nil
}

// rphsOfWeek is how many of the Slots on the week's days, as weekOfTeacher gave them, have an RPH, which showRPHs also marks on
// the days. Counting what the week shows keeps a Slot that has no day (a holiday, a removed Slot) out of it, so it never
// counts more than the week's Slots.
func (a *App) rphsOfWeek(ctx context.Context, learnerID int64, start time.Time, days []weekDay) (int, error) {
	if err := a.showRPHs(ctx, learnerID, start, days); err != nil {
		return 0, err
	}
	n := 0
	for _, d := range days {
		if d.DayOff {
			continue // its Slots are out of the week's count, so their RPHs are too
		}
		for _, s := range d.Slots {
			if d.Written[s.Ref] {
				n++
			}
		}
	}
	return n, nil
}

// slotsWithoutDSKP is the refs of the Slots on the week's days whose subject and year no DSKP the Teacher may write from covers
// (the library's published ones and their own once read), which the week says No DSKP yet of.
func (a *App) slotsWithoutDSKP(ctx context.Context, learnerID int64, days []weekDay) (map[int64]bool, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT DISTINCT subject, year FROM dskps WHERE (owner_id IS NULL AND state = 'published') OR (owner_id = $1 AND state = 'draft')`, learnerID)
	if err != nil {
		return nil, fmt.Errorf("look up DSKPs of the week: %w", err)
	}
	defer rows.Close()
	have := map[string]bool{}
	for rows.Next() {
		var subject, year string
		if err := rows.Scan(&subject, &year); err != nil {
			return nil, fmt.Errorf("read DSKP of the week: %w", err)
		}
		have[strings.ToLower(subject)+"|"+year] = true
	}
	missing := map[int64]bool{}
	for _, d := range days {
		for _, s := range d.Slots {
			missing[s.Ref] = missing[s.Ref] || !have[strings.ToLower(s.Subject)+"|"+s.Year]
		}
	}
	return missing, rows.Err()
}

// keptRPH is an RPH on a day whose Slot is no longer in My schedule on it (removed, moved to another day, or the day is now a
// holiday): it stays on its day, from its own copy of the Slot's details.
type keptRPH struct {
	Ref                    int64
	When, Subject, Classes string
	NoReflection           bool
	ISO, Day               string // its date as the RPH addresses have it, and as "Friday 13 Mar"; set by strayRPHs
}

// strayRPHs are the RPHs the Teacher wrote in the 7 days from start that the week's days, the first shown of them, leave out: a
// day its group has no school on, or all of them (shown is 0) in a week that is a school holiday. They are not counted in the
// week's RPHs.
func (a *App) strayRPHs(ctx context.Context, lang string, learnerID int64, start time.Time, shown int) ([]keptRPH, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT on_date, slot_ref, reflection = '', start_min, end_min, subject, classes FROM rphs
		WHERE learner_id = $1 AND on_date >= $2::date + $3::int AND on_date < $2::date + 7 ORDER BY on_date, start_min, end_min, slot_ref`, learnerID, start, shown)
	if err != nil {
		return nil, fmt.Errorf("look up RPHs outside the week's days: %w", err)
	}
	defer rows.Close()
	var out []keptRPH
	for rows.Next() {
		var date time.Time
		var k keptRPH
		var from, to int
		if err := rows.Scan(&date, &k.Ref, &k.NoReflection, &from, &to, &k.Subject, &k.Classes); err != nil {
			return nil, fmt.Errorf("read RPH outside the week's days: %w", err)
		}
		k.When, k.ISO, k.Day = slot{Start: from, End: to}.When(), date.Format(time.DateOnly), dayLabel(lang, date)
		out = append(out, k)
	}
	return out, rows.Err()
}

// showRPHs gives each of the week's days its address, the date, the Slots of it that have an RPH, which of those RPHs have
// no reflection yet, and the RPHs on it that have no Slot there.
func (a *App) showRPHs(ctx context.Context, learnerID int64, start time.Time, days []weekDay) error {
	for i := range days {
		days[i].ISO = start.AddDate(0, 0, i).Format(time.DateOnly)
	}
	rows, err := a.db.QueryContext(ctx, `SELECT on_date, slot_ref, reflection = '', start_min, end_min, subject, classes FROM rphs WHERE learner_id = $1 AND on_date >= $2::date AND on_date < $2::date + 7`, learnerID, start)
	if err != nil {
		return fmt.Errorf("look up RPHs of the week: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var date time.Time
		var ref int64
		var bare bool
		var kept keptRPH
		var from, to int
		if err := rows.Scan(&date, &ref, &bare, &from, &to, &kept.Subject, &kept.Classes); err != nil {
			return fmt.Errorf("read RPH of the week: %w", err)
		}
		if i := int(date.Sub(start).Hours() / 24); i >= 0 && i < len(days) {
			if days[i].Written == nil {
				days[i].Written, days[i].NoReflection = map[int64]bool{}, map[int64]bool{}
			}
			days[i].Written[ref], days[i].NoReflection[ref] = true, bare
			if !slices.ContainsFunc(days[i].Slots, func(s slotView) bool { return s.Ref == ref }) { // its Slot is gone from this day
				kept.Ref, kept.When, kept.NoReflection = ref, slot{Start: from, End: to}.When(), bare
				days[i].Kept = append(days[i].Kept, kept)
			}
		}
	}
	return rows.Err()
}

// rphRequest is what every RPH handler starts from: the Teacher's account, language, and the date and Slot ref in the address;
// it answers Not found for an address that is not a date and a number.
func (a *App) rphRequest(w http.ResponseWriter, r *http.Request) (l *learner, lang string, date time.Time, ref int64, ok bool) {
	l, err := a.currentLearner(r)
	if err == nil {
		lang, err = a.language(r)
	}
	if err != nil {
		a.serverError(w, r, err)
		return nil, "", date, 0, false
	}
	date, dateErr := time.Parse(time.DateOnly, r.PathValue("date"))
	ref, ok = refOf(r)
	if dateErr != nil || !ok {
		a.notFound(w, r)
		return nil, "", date, 0, false
	}
	return l, lang, date, ref, true
}

// maxRPHText is the longest any heading of an RPH may be, in characters.
const maxRPHText = 4000

// rphPhrases is how many one-click phrases (rph.phrase.1 and on) a Teacher may start their reflection from.
const rphPhrases = 4

// rphRow is an RPH as stored: its copy of the Slot's details, the DSKP it was written from and its headings' texts, in the order
// of rphFields.
type rphRow struct {
	Start, End, Murid                         int
	Subject, Year, Classes, Language, SPCodes string
	DSKPID                                    sql.NullInt64
	F                                         [12]string
	Written                                   time.Time
	Edited                                    sql.NullTime
}

// rphColumns are the columns of an RPH as rphRow.dest scans them.
const rphColumns = `start_min, end_min, subject, year, classes, COALESCE(murid, 0), language, sp_codes, dskp_id,
	topic, standard_kandungan, standard_pembelajaran, objectives, success_criteria, activity_start, activity_development,
	activity_closing, bbm, emk, assessment, reflection, written_at, edited_at`

// dest is what rphColumns scan into.
func (row *rphRow) dest() []any {
	f := &row.F
	return []any{&row.Start, &row.End, &row.Subject, &row.Year, &row.Classes, &row.Murid, &row.Language, &row.SPCodes, &row.DSKPID,
		&f[0], &f[1], &f[2], &f[3], &f[4], &f[5], &f[6], &f[7], &f[8], &f[9], &f[10], &f[11], &row.Written, &row.Edited}
}

// readRPH is the RPH of the Teacher on date for the Slot ref; ok is false when none was written.
func (a *App) readRPH(ctx context.Context, learnerID int64, date time.Time, ref int64) (row rphRow, ok bool, err error) {
	err = a.db.QueryRowContext(ctx, `SELECT `+rphColumns+` FROM rphs WHERE learner_id = $1 AND on_date = $2 AND slot_ref = $3`,
		learnerID, date, ref).Scan(row.dest()...)
	if errors.Is(err, sql.ErrNoRows) {
		return row, false, nil
	}
	if err != nil {
		return row, false, fmt.Errorf("read RPH: %w", err)
	}
	return row, true, nil
}

// rphField is one heading of an RPH on its editor, labelled in the RPH's language.
type rphField struct {
	Key, Label, Text string
	Rows             int
}

// rphEditPage is a written RPH as the Teacher edits it: each heading in a box of its own.
type rphEditPage struct {
	portalPage
	Day, When, Subject, Year, Classes string
	Murid                             int
	Hue                               int
	Language                          string // the RPH's, for the headings' lang attribute
	Fields                            []rphField
	Phrases                           []rphField // the reflection's one-click phrases: Key is the number, Text the phrase in the RPH's language
	Written, Edited                   string
	Max                               int
	Week                              string // the address of its School week
	Address                           string // the RPH's own address
}

// rphAddress is the address of the RPH of the Slot ref on date.
func rphAddress(date time.Time, ref int64) string {
	return fmt.Sprintf("%s/rph/%s/%d", portalPath, date.Format(time.DateOnly), ref)
}

// showRPH renders the editor with the headings in row, which a refused edit has set to what the Teacher typed.
func (a *App) showRPH(w http.ResponseWriter, r *http.Request, acc teacherAccess, status int, row rphRow, date time.Time, ref int64, problem string) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	p := &rphEditPage{portalPage: portalPage{Section: "rph", Access: acc}, Subject: row.Subject, Year: row.Year, Classes: row.Classes, Murid: row.Murid,
		Language: row.Language, Max: maxRPHText, Week: date.Format(time.DateOnly), Address: rphAddress(date, ref)}
	p.Error = problem
	for i, key := range rphFields {
		rows := 3
		if key == "reflection" || key == "objectives" || strings.HasPrefix(key, "activity") {
			rows = 5
		}
		p.Fields = append(p.Fields, rphField{Key: key, Label: text.T(row.Language, "rph.h."+key), Text: row.F[i], Rows: rows})
	}
	for n := 1; n <= rphPhrases; n++ {
		p.Phrases = append(p.Phrases, rphField{Key: strconv.Itoa(n), Text: text.T(row.Language, "rph.phrase."+strconv.Itoa(n))})
	}
	subjects := []string(nil)
	if acc.Profile != nil {
		subjects = strings.Split(acc.Profile.Subjects, ", ")
	}
	p.Day, p.When = text.T(lang, "teachers.day."+strconv.Itoa(int(date.Weekday())))+" "+text.ShortDate(lang, date), slot{Start: row.Start, End: row.End}.When()
	p.Hue = subjectHue(subjects, row.Subject)
	p.Written = dateTimeIn(lang, row.Written)
	if row.Edited.Valid {
		p.Edited = dateTimeIn(lang, row.Edited.Time)
	}
	a.render(w, r, status, "teachers_rph_view", p)
}

// teacherRPH shows the RPH written for a Slot on a date to edit, from its own copy of the Slot's details, so it is there when
// the Slot is gone; Not found when none was written.
func (a *App) teacherRPH(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
	l, _, date, ref, ok := a.rphRequest(w, r)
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
	a.showRPH(w, r, acc, http.StatusOK, row, date, ref, "")
}

// saveRPH saves the headings the Teacher edited, each as plain text of at most maxRPHText characters, and marks the RPH edited
// when a heading other than the reflection changed: typing the reflection after the lesson is not editing the plan. An edit is
// free: it never asks the AI. A refused one shows the page again with what was typed and keeps the RPH as it was.
func (a *App) saveRPH(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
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
	_ = r.ParseForm()
	problem := ""
	for i, key := range rphFields {
		v := strings.TrimSpace(strings.ReplaceAll(r.PostForm.Get(key), "\r\n", "\n"))
		row.F[i] = v
		if problem == "" && utf8.RuneCountInString(v) > maxRPHText {
			problem = text.T(lang, "rph.err.long", text.T(row.Language, "rph.h."+key), maxRPHText)
		}
	}
	// A phrase the Teacher clicked goes on a line of its own at the end of the reflection, in the RPH's language.
	n, err := strconv.Atoi(r.PostForm.Get("phrase"))
	phrase := err == nil && n >= 1 && n <= rphPhrases
	if phrase {
		row.F[11] = strings.TrimSpace(row.F[11] + "\n" + text.T(row.Language, "rph.phrase."+strconv.Itoa(n)))
	}
	if problem == "" && utf8.RuneCountInString(row.F[11]) > maxRPHText {
		problem = text.T(lang, "rph.err.long", text.T(row.Language, "rph.h.reflection"), maxRPHText)
	}
	if problem != "" {
		a.showRPH(w, r, acc, http.StatusUnprocessableEntity, row, date, ref, problem)
		return
	}
	// The columns are rphFields, a fixed list: the form only ever supplies values.
	set, same := "", ""
	args := []any{l.ID, date, ref}
	for i, key := range rphFields {
		args = append(args, row.F[i])
		set += fmt.Sprintf(", %s = $%d", key, len(args))
		if key != "reflection" {
			same += fmt.Sprintf(", $%d::text", len(args))
		}
	}
	_, err = a.db.ExecContext(r.Context(), `UPDATE rphs SET edited_at = CASE WHEN (`+strings.Join(rphFields[:11], ", ")+`) IS DISTINCT FROM (`+same[2:]+`) THEN now() ELSE edited_at END`+set+
		` WHERE learner_id = $1 AND on_date = $2 AND slot_ref = $3`, args...)
	if err != nil {
		a.serverError(w, r, fmt.Errorf("save RPH: %w", err))
		return
	}
	if phrase {
		http.Redirect(w, r, rphAddress(date, ref)+"#reflection", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, rphAddress(date, ref), http.StatusSeeOther)
}

// deleteRPH deletes the RPH, which empties its Slot on that date again, and returns to the week. It never touches the Slot's
// RPHs on other dates. Whether a deleted RPH gives back its place in the Weekly RPH limit is for #671's own record of writes.
func (a *App) deleteRPH(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
	l, _, date, ref, ok := a.rphRequest(w, r)
	if !ok {
		return
	}
	res, err := a.db.ExecContext(r.Context(), `DELETE FROM rphs WHERE learner_id = $1 AND on_date = $2 AND slot_ref = $3`, l.ID, date, ref)
	if err != nil {
		a.serverError(w, r, fmt.Errorf("delete RPH: %w", err))
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		a.notFound(w, r)
		return
	}
	http.Redirect(w, r, portalPath+"/week/"+date.Format(time.DateOnly), http.StatusSeeOther)
}

// appendNew appends line to lines unless it is blank or there already.
func appendNew(lines []string, line string) []string {
	if line == "" || slices.Contains(lines, line) {
		return lines
	}
	return append(lines, line)
}

// rphFields are the headings of an RPH in the order they are written on the page, each the key of its label (rph.h.*) and the
// column that holds it.
var rphFields = []string{"topic", "standard_kandungan", "standard_pembelajaran", "objectives", "success_criteria", "activity_start", "activity_development", "activity_closing", "bbm", "emk", "assessment", "reflection"}

// standardsOf lists the Standard Pembelajaran of a DSKP's standards in its order, with the index in sks of the SK each belongs to.
func standardsOf(sks []rphSK) (all []rphSP, owner []int) {
	for i, sk := range sks {
		for _, sp := range sk.SPs {
			all, owner = append(all, sp), append(owner, i)
		}
	}
	return all, owner
}

// rphPick is a Standard Pembelajaran an RPH is written from, with the Standard Kandungan it belongs to.
type rphPick struct {
	SK rphSK
	SP rphSP
}

// errRPHWrite is writeSlotRPH's failure when the AI could not write the RPH, with the AI's own error joined.
var errRPHWrite = errors.New("the AI could not write the RPH")

// writeSlotRPH is the one step Write and Write my week share: it reserves a place under the Weekly RPH limit (errRPHLimit when
// there is none, before any AI cost), has the AI write the RPH for the Slot s on date from the picked standards of the DSKP d, in
// the DSKP's language, and stores it with a copy of the Slot's details. A failed write (errRPHWrite) stores nothing and gives its
// place back. Another write that stored this Slot's RPH first leaves that one and counts nothing here.
func (a *App) writeSlotRPH(ctx context.Context, acc teacherAccess, learnerID int64, date time.Time, s slot, d dskp, picks []rphPick) error {
	req := aiwriter.RPHRequest{Language: d.Language, Subject: s.Subject, Year: s.Year, Minutes: s.End - s.Start}
	var topics, kandungan, pembelajaran, codes []string
	for _, pk := range picks {
		sk, sp := pk.SK, pk.SP
		req.Standards = append(req.Standards, aiwriter.RPHStandard{Theme: sk.Group, Topic: sk.Topic, SKCode: sk.Code, SKText: sk.Text, SPCode: sp.Code, SPText: sp.Text})
		topics = appendNew(topics, strings.Join(slices.DeleteFunc([]string{sk.Group, sk.Topic}, func(x string) bool { return x == "" }), " · "))
		kandungan = appendNew(kandungan, sk.Code+" "+sk.Text)
		pembelajaran, codes = append(pembelajaran, sp.Code+" "+sp.Text), append(codes, sp.Code)
	}
	release, err := a.mayWriteRPH(ctx, acc, learnerID)
	if err != nil {
		return err
	}
	kept := false
	defer func() { // a write that stores nothing gives its place back
		if !kept {
			release()
		}
	}()
	h, err := aiwriter.WriteRPH(ctx, a.writer, req)
	if err != nil {
		return fmt.Errorf("write RPH: %w: %w", errRPHWrite, err)
	}
	saved, err := a.db.ExecContext(ctx, `
		INSERT INTO rphs (learner_id, on_date, slot_ref, start_min, end_min, subject, year, classes, murid, dskp_id, language, sp_codes,
			topic, standard_kandungan, standard_pembelajaran, objectives, success_criteria, activity_start, activity_development,
			activity_closing, bbm, emk, assessment)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, 0), $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23)
		ON CONFLICT DO NOTHING`, learnerID, date, s.Ref, s.Start, s.End, s.Subject, s.Year, s.Classes, s.Murid, d.ID, d.Language, strings.Join(codes, ","),
		strings.Join(topics, "\n"), strings.Join(kandungan, "\n"), strings.Join(pembelajaran, "\n"),
		strings.TrimSpace(h.Objectives), strings.TrimSpace(h.SuccessCriteria), strings.TrimSpace(h.ActivityStart), strings.TrimSpace(h.ActivityDevelopment),
		strings.TrimSpace(h.ActivityClosing), strings.TrimSpace(h.BBM), strings.TrimSpace(h.EMK), strings.TrimSpace(h.Assessment))
	if err != nil {
		return fmt.Errorf("save RPH: %w", err)
	}
	n, _ := saved.RowsAffected()
	kept = n > 0
	return nil
}

// rphWritePage is the page where a Teacher presses Write: the Slot, the DSKP's standards with the suggestion ticked, or why
// there is no DSKP to write from.
type rphWritePage struct {
	portalPage
	Date, ISO string
	Slot      slotView
	DSKP      dskp
	SKs       []rphSK
	Suggested int64 // the id of the Standard Pembelajaran suggested
	Max       int
	NoDSKP    bool
	CanUpload bool   // the Teacher may upload the DSKP that is missing
	Notice    string // what a Teacher who cannot is told
	Left      string // how many RPHs the Teacher has left, "" when none is shown
	Spent     bool   // none is left: Error says why, and there is nothing to write
}

// teacherWrite is the page to Write one RPH, and what Write posts: a GET shows the Slot's DSKP with the next Standard
// Pembelajaran ticked, or says No DSKP yet; a POST has the AI write the RPH from the ones ticked, and stores it only when the
// AI has written it, so a failure costs nothing. A Slot that already has an RPH for the date leads to it.
func (a *App) teacherWrite(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
	l, lang, date, ref, ok := a.rphRequest(w, r)
	if !ok {
		return
	}
	address := fmt.Sprintf("%s/rph/%s/%d", portalPath, date.Format(time.DateOnly), ref)
	var written bool
	if err := a.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM rphs WHERE learner_id = $1 AND on_date = $2 AND slot_ref = $3)`, l.ID, date, ref).Scan(&written); err != nil {
		a.serverError(w, r, fmt.Errorf("look up RPH: %w", err))
		return
	}
	if written {
		http.Redirect(w, r, address, http.StatusSeeOther)
		return
	}
	s, _, ok, err := a.slotOn(r.Context(), acc, l.ID, date, ref)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if !ok {
		a.notFound(w, r)
		return
	}
	subjects := strings.Split(acc.Profile.Subjects, ", ")
	p := &rphWritePage{portalPage: portalPage{Section: "rph", Access: acc}, ISO: date.Format(time.DateOnly), Max: maxRPHStandards,
		Date: text.T(lang, "teachers.day."+strconv.Itoa(int(date.Weekday()))) + " " + text.ShortDate(lang, date), Slot: slotView{s, subjectHue(subjects, s.Subject)}}
	id, found, err := a.dskpForSlot(r.Context(), l.ID, s.Subject, s.Year)
	var (
		d   dskp
		sks []rphSK
	)
	if err == nil && found {
		d, sks, found, err = a.openableDSKP(r.Context(), l.ID, id)
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	post := r.Method == http.MethodPost
	if !found {
		p.NoDSKP, p.CanUpload = true, acc.Pro() || acc.Admin()
		if !p.CanUpload {
			p.Notice = needsPro(lang, acc)
		}
		a.render(w, r, map[bool]int{false: http.StatusOK, true: http.StatusUnprocessableEntity}[post], "teachers_rph_write", p)
		return
	}
	p.DSKP, p.SKs = d, sks
	left, err := a.rphLeftOf(r.Context(), acc, l.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	p.Left = left.leftText(lang)
	if left != nil && left.Left == 0 {
		p.Spent, p.Error = true, left.limitText(lang)
		a.render(w, r, map[bool]int{false: http.StatusOK, true: http.StatusUnprocessableEntity}[post], "teachers_rph_write", p)
		return
	}
	all, owner := standardsOf(sks) // the standards in the DSKP's order, with the SK each belongs to
	used, err := a.usedStandards(r.Context(), l.ID, s)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	suggested := nextStandard(all, used)
	if suggested >= 0 {
		p.Suggested = all[suggested].ID
	}
	tick := func(ids ...int64) { // ticks the standards with those ids, none of which need be there
		for i := range p.SKs {
			for j := range p.SKs[i].SPs {
				p.SKs[i].SPs[j].Checked = slices.Contains(ids, p.SKs[i].SPs[j].ID)
			}
		}
	}
	if !post {
		tick(p.Suggested)
		a.render(w, r, http.StatusOK, "teachers_rph_write", p)
		return
	}

	// The standards picked, in the DSKP's order, each of this Slot's DSKP.
	_ = r.ParseForm()
	var picked []int // indexes into all
	for _, v := range r.PostForm["sp"] {
		n, err := strconv.ParseInt(v, 10, 64)
		i := slices.IndexFunc(all, func(sp rphSP) bool { return sp.ID == n })
		if err != nil || i < 0 {
			picked = nil
			break
		}
		if !slices.Contains(picked, i) {
			picked = append(picked, i)
		}
	}
	slices.Sort(picked)
	if len(picked) == 0 || len(picked) > maxRPHStandards {
		p.Error = text.T(lang, "rph.err.pick", maxRPHStandards)
		tick(p.Suggested)
		a.render(w, r, http.StatusUnprocessableEntity, "teachers_rph_write", p)
		return
	}
	var ids []int64
	var picks []rphPick
	for _, i := range picked {
		ids, picks = append(ids, all[i].ID), append(picks, rphPick{p.SKs[owner[i]], all[i]})
	}
	err = a.writeSlotRPH(r.Context(), acc, l.ID, date, s, d, picks) // the Weekly RPH limit refuses in it, before any AI cost
	switch {
	case errors.Is(err, errRPHLimit): // used up since the page was read, or by a write still in progress
		left.Left = 0
		p.Spent, p.Error, p.Left = true, left.limitText(lang), left.leftText(lang)
		a.render(w, r, http.StatusUnprocessableEntity, "teachers_rph_write", p)
		return
	case errors.Is(err, errRPHWrite):
		if !errors.Is(err, context.Canceled) {
			a.logError(r, err)
		}
		p.Error = text.T(lang, "rph.err.write")
		tick(ids...)
		a.render(w, r, http.StatusServiceUnavailable, "teachers_rph_write", p)
		return
	case err != nil:
		a.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, address, http.StatusSeeOther)
}
