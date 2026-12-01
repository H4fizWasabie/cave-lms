package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/H4fizWasabie/cave-lms/internal/lab"
	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// manualLine is one person of a Manual Certificates batch, with the number of the line or spreadsheet row they came from.
type manualLine struct {
	N        int
	Name, IC string // IC as stored: normalised
}

// manualRaw is one unchecked Name, IC line of a batch, with the number of the line or spreadsheet row it came from.
type manualRaw struct {
	N    int
	Text string
}

// manualCertificates are the Live Course's valid Manual Certificates, in the order they were issued.
func (a *App) manualCertificates(ctx context.Context, courseID int64) ([]certificate, error) {
	return a.queryCertificates(ctx, `SELECT `+certificateColumns+` FROM certificates
		WHERE course_id = $1 AND learner_id IS NULL AND revoked_at IS NULL ORDER BY issued_at, year, number`, courseID)
}

// splitManual splits a Name, IC line at its last tab, as copied from two Excel columns, or without a tab at its last comma.
func splitManual(line string) (name, ic string, ok bool) {
	sep := ","
	if strings.Contains(line, "\t") {
		sep = "\t"
	}
	at := strings.LastIndex(line, sep)
	if at < 0 {
		return "", "", false
	}
	return strings.TrimSpace(line[:at]), strings.TrimSpace(line[at+1:]), true
}

// parseManual reads a batch of Name, IC lines, each named in its problems by where, the catalog key of "Line N" or
// "Row N". It returns the people, and in lang a problem for each line that cannot be issued: no name or IC, an IC that
// is not a MyKad IC or passport number (see manualIC), an IC given twice, or an IC that already has a valid Certificate
// for the Course, Manual or a Learner's. The IC is not compared with Learners' accounts. With any problem nothing is
// to be issued.
func (a *App) parseManual(ctx context.Context, lang string, courseID int64, lines []manualRaw, where string) (people []manualLine, problems []string, err error) {
	seen := map[string]bool{}
	for _, l := range lines {
		line := strings.TrimSpace(l.Text)
		if line == "" {
			continue
		}
		at := text.T(lang, where, l.N)
		name, typed, ok := splitManual(line)
		if strings.Contains(line, "\t") { // copied from Excel
			typed = excelIC(typed)
		}
		ic := normaliseIC(typed)
		var taken bool
		switch {
		case !ok || name == "" || utf8.RuneCountInString(name) > 200 || ic == "":
			problems = append(problems, text.T(lang, "adm.manual.err.missing", at))
			continue
		case !manualIC(ic):
			problems = append(problems, text.T(lang, "adm.manual.err.ic", at, typed))
		case seen[ic]:
			problems = append(problems, text.T(lang, "adm.manual.err.twice", at, typed))
		default:
			err = a.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM certificates
				WHERE course_id = $1 AND revoked_at IS NULL AND learner_ic = $2)`, courseID, ic).Scan(&taken)
			if err != nil {
				return nil, nil, err
			}
			if taken {
				problems = append(problems, text.T(lang, "adm.manual.err.has-valid", at, typed))
			}
			people = append(people, manualLine{l.N, name, ic})
		}
		seen[ic] = true
	}
	if len(people) == 0 && len(problems) == 0 {
		problems = append(problems, text.T(lang, "adm.manual.err.empty"))
	}
	return people, problems, nil
}

// maxManualFile caps the request around a Manual Certificates .xlsx: a few thousand people fit in far less.
const maxManualFile = 2 << 20

// manualInput reads the Manual Certificates form into the lines to check: the .xlsx file when one is given, else the
// pasted text. shown is the text to put back in the box and where the catalog key of how a problem names a line. When
// the file cannot be read, problem says why, in lang, and status is the response's.
func (a *App) manualInput(w http.ResponseWriter, r *http.Request, lang string) (lines []manualRaw, shown, where, problem string, status int) {
	r.Body = http.MaxBytesReader(w, r.Body, maxManualFile+64<<10) // room for the form around the file
	if err := r.ParseMultipartForm(1 << 20); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		var over *http.MaxBytesError
		if errors.As(err, &over) {
			return nil, "", "", text.T(lang, "adm.manual.err.too-big"), http.StatusRequestEntityTooLarge
		}
		return nil, "", "", text.T(lang, "adm.manual.err.file"), http.StatusBadRequest
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	paste := r.PostFormValue("people")
	file, header, err := r.FormFile("file")
	if err != nil { // no file chosen: the paste
		for i, line := range strings.Split(paste, "\n") {
			lines = append(lines, manualRaw{i + 1, line})
		}
		return lines, paste, "adm.manual.line", "", 0
	}
	defer file.Close()
	if !strings.EqualFold(filepath.Ext(header.Filename), ".xlsx") {
		return nil, paste, "", text.T(lang, "adm.manual.err.file"), http.StatusUnprocessableEntity
	}
	rows, err := lab.FirstSheetRows(file)
	if err != nil {
		return nil, paste, "", text.T(lang, "adm.manual.err.file"), http.StatusUnprocessableEntity
	}
	var kept []string
	headerRow := manualHeaderRow(rows)
	for i, row := range rows {
		row = append(row, "", "")
		name, ic := oneLine(row[0]), oneLine(row[1])
		if name == "" && ic == "" || i <= headerRow {
			continue
		}
		ic = excelIC(ic)
		lines = append(lines, manualRaw{i + 1, name + ", " + ic})
		kept = append(kept, name+", "+ic)
	}
	return lines, strings.Join(kept, "\n"), "adm.manual.row", "", 0
}

// excelIC puts back the leading zero Excel drops from a MyKad IC it stored as a number, leaving 11 digits; any other IC
// is as given. It is for ICs that came from Excel, an uploaded file or a tab-separated paste, never a typed comma line.
func excelIC(ic string) string {
	if n := normaliseIC(ic); len(n) == 11 && strings.Trim(n, "0123456789") == "" {
		return "0" + n
	}
	return ic
}

// oneLine is a cell's text on one line: its spaces trimmed, and each run of spaces, tabs and line breaks made one space.
func oneLine(cell string) string { return strings.Join(strings.Fields(cell), " ") }

// manualHeaderRow is the index of a spreadsheet's header row, or -1 with none. It is the first row that is a header, as
// manualHeader says, among the rows before anyone's IC: a title and blank rows may sit above it, as on the coach's own
// lists, but a person above a header keeps the rows as they are.
func manualHeaderRow(rows [][]string) int {
	for i, row := range rows {
		row = append(row, "", "")
		name, ic := oneLine(row[0]), oneLine(row[1])
		if manualHeader(name, ic) {
			return i
		}
		if ic != "" {
			return -1
		}
	}
	return -1
}

// manualHeader is whether a spreadsheet's row is a header: column A starts with Name or Nama, or column B names
// the IC, as IC No or No. KP do, with no digit in it, so a first person's mistyped IC is still a person.
func manualHeader(name, ic string) bool {
	first, _, _ := strings.Cut(strings.ToLower(name), " ")
	b := strings.ToLower(ic)
	return first == "name" || first == "nama" ||
		(strings.Contains(b, "ic") || strings.Contains(b, "kp")) && !strings.ContainsAny(b, "0123456789")
}

// issueManualCertificates issues a Manual Certificate for each person pasted into a Live Course's box or listed in the
// .xlsx file uploaded there (the file, when both are sent), all or nothing: with any bad line it issues none and shows
// the lines again with every bad one listed. Each takes the next Certificate No. and is never emailed.
func (a *App) issueManualCertificates(w http.ResponseWriter, r *http.Request) {
	c, ok := a.courseFor(w, r)
	if !ok {
		return
	}
	if !c.Live() {
		a.notFound(w, r)
		return
	}
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	lines, shown, where, problem, status := a.manualInput(w, r, lang)
	if problem != "" {
		a.showAdminCourse(w, r, status, c, shown, []string{problem})
		return
	}
	people, problems, err := a.parseManual(r.Context(), lang, c.ID, lines, where)
	if err == nil && len(problems) == 0 {
		err = a.insertManual(r.Context(), c.ID, people)
		if isUniqueViolation(err) { // another batch with the same IC got in first
			if _, problems, err = a.parseManual(r.Context(), lang, c.ID, lines, where); err == nil && len(problems) == 0 {
				err = fmt.Errorf("issue Manual Certificates for course %d: an IC clashed but none is taken", c.ID)
			}
		}
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if len(problems) > 0 {
		a.showAdminCourse(w, r, http.StatusUnprocessableEntity, c, shown, problems)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/admin/courses/%d", c.ID), http.StatusSeeOther)
}

// insertManual issues the Manual Certificates in one transaction, in the order typed, copying the Course's title and
// days and its Organisation's logo.
func (a *App) insertManual(ctx context.Context, courseID int64, people []manualLine) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, p := range people {
		id, err := newCertificateID()
		if err != nil {
			return err
		}
		at, year, number, err := a.numberCertificate(ctx, tx)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO certificates (id, course_id, learner_name, learner_ic, course_title, days, issued_at, year, number, logo_key, design_id, course_start, course_end, venue)
			SELECT $1, c.id, $3, $4, c.title, c.days, $5, $6, $7, o.logo_key, `+issueDesign("c")+`, c.start_date, c.end_date, c.venue FROM courses c
			LEFT JOIN organisations o ON o.id = c.organisation_id WHERE c.id = $2`,
			id, courseID, p.Name, p.IC, at, year, number); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// printManualCertificates is one PDF of the Live Course's valid Manual Certificates, a page each. A Course with none has
// nothing to print.
func (a *App) printManualCertificates(w http.ResponseWriter, r *http.Request) {
	c, ok := a.courseFor(w, r)
	if !ok {
		return
	}
	list, err := a.manualCertificates(r.Context(), c.ID)
	if err == nil && len(list) == 0 {
		a.notFound(w, r)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	pdf, err := a.certificatesPDF(r.Context(), list)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="manual-certificates-course-%d.pdf"`, c.ID))
	_, _ = w.Write(pdf)
}
