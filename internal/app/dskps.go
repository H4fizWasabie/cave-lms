package app

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/H4fizWasabie/cave-lms/internal/aiwriter"
	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// The DSKP library (ADR 0029): the Admin uploads a DSKP's PDF, the AI reads its standards in the background, the Admin
// publishes it, and Teachers browse the published ones. The Admin's PDF lives in memory only until the read ends: nothing of
// the file is stored. A Teacher's own upload is also kept in their Folder, as a backup, until they delete it.
const (
	maxDSKPBytes   = 30 << 20 // about 30 MB
	maxDSKPSubject = 100
)

// DSKP states: a DSKP is being read, the read failed, or it is read and a draft, then published.
const (
	dskpReading   = "reading"
	dskpFailed    = "failed"
	dskpDraft     = "draft"
	dskpPublished = "published"
)

// dskp is one DSKP of the library.
type dskp struct {
	ID                      int64
	Subject, Year, Language string
	State, Failure          string
	SKs, SPs                int  // how many standards were read
	Kept                    bool // its uploaded PDF is kept, for its owner to download
}

func (d dskp) Reading() bool   { return d.State == dskpReading }
func (d dskp) Failed() bool    { return d.State == dskpFailed }
func (d dskp) Draft() bool     { return d.State == dskpDraft }
func (d dskp) Published() bool { return d.State == dskpPublished }

// dskpSK is a Standard Kandungan with its Standard Pembelajaran; dskpGroup and dskpTopic are the grouping (tema or
// bidang) and tajuk the DSKP puts it under, in the DSKP's order.
type dskpSK struct {
	Code, Text string
	SPs        []dskpSP
}

// dskpSP is a Standard Pembelajaran with its id, which the RPH prompt form posts for each one ticked.
type dskpSP struct {
	ID         int64
	Code, Text string
}

type dskpTopic struct {
	Title string
	SKs   []dskpSK
}

type dskpGroup struct {
	Name   string
	Topics []dskpTopic
}

const dskpColumns = `d.id, d.subject, d.year, d.language, d.state, d.failure,
	(SELECT count(*) FROM dskp_sks WHERE dskp_id = d.id),
	(SELECT count(*) FROM dskp_sps p JOIN dskp_sks k ON k.id = p.sk_id WHERE k.dskp_id = d.id),
	d.storage_key IS NOT NULL`

func scanDSKP(row interface{ Scan(...any) error }) (dskp, error) {
	var d dskp
	err := row.Scan(&d.ID, &d.Subject, &d.Year, &d.Language, &d.State, &d.Failure, &d.SKs, &d.SPs, &d.Kept)
	return d, err
}

// libraryDSKPs lists the library's DSKPs in the given states, newest first.
func (a *App) libraryDSKPs(ctx context.Context, states ...string) ([]dskp, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT `+dskpColumns+` FROM dskps d
		WHERE d.owner_id IS NULL AND d.state = ANY($1) ORDER BY d.id DESC`, states)
	if err != nil {
		return nil, fmt.Errorf("list DSKPs: %w", err)
	}
	defer rows.Close()
	var list []dskp
	for rows.Next() {
		d, err := scanDSKP(rows)
		if err != nil {
			return nil, fmt.Errorf("list DSKPs: %w", err)
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

// libraryDSKP reads one DSKP of the library with its standards grouped as the DSKP groups them; ok is false when there
// is none, or when it is not in one of states.
func (a *App) libraryDSKP(ctx context.Context, id int64, states ...string) (d dskp, groups []dskpGroup, ok bool, err error) {
	return a.dskpOf(ctx, sql.NullInt64{}, id, states...)
}

// dskpOf is libraryDSKP for the DSKP of the owner, who uploaded it for themselves; an owner that is not valid asks for the
// library's.
func (a *App) dskpOf(ctx context.Context, owner sql.NullInt64, id int64, states ...string) (d dskp, groups []dskpGroup, ok bool, err error) {
	d, err = scanDSKP(a.db.QueryRowContext(ctx, `SELECT `+dskpColumns+` FROM dskps d
		WHERE d.id = $1 AND d.owner_id IS NOT DISTINCT FROM $3 AND d.state = ANY($2)`, id, states, owner))
	if errors.Is(err, sql.ErrNoRows) {
		return d, nil, false, nil
	}
	if err != nil {
		return d, nil, false, fmt.Errorf("read DSKP: %w", err)
	}
	rows, err := a.db.QueryContext(ctx, `
		SELECT k.id, k.grouping, k.topic, k.code, k.text, COALESCE(p.id, 0), COALESCE(p.code, ''), COALESCE(p.text, '')
		FROM dskp_sks k LEFT JOIN dskp_sps p ON p.sk_id = k.id
		WHERE k.dskp_id = $1 ORDER BY k.position, p.position`, id)
	if err != nil {
		return d, nil, false, fmt.Errorf("read DSKP standards: %w", err)
	}
	defer rows.Close()
	var lastSK int64
	for rows.Next() {
		var skID int64
		var grouping, topic string
		var sk dskpSK
		var sp dskpSP
		if err := rows.Scan(&skID, &grouping, &topic, &sk.Code, &sk.Text, &sp.ID, &sp.Code, &sp.Text); err != nil {
			return d, nil, false, fmt.Errorf("read DSKP standards: %w", err)
		}
		if skID != lastSK { // the next SK: under the same grouping and tajuk as the last, or a new one
			lastSK = skID
			if len(groups) == 0 || groups[len(groups)-1].Name != grouping {
				groups = append(groups, dskpGroup{Name: grouping})
			}
			g := &groups[len(groups)-1]
			if len(g.Topics) == 0 || g.Topics[len(g.Topics)-1].Title != topic {
				g.Topics = append(g.Topics, dskpTopic{Title: topic})
			}
			t := &g.Topics[len(g.Topics)-1]
			t.SKs = append(t.SKs, sk)
		}
		if sp.ID != 0 {
			g := &groups[len(groups)-1]
			t := &g.Topics[len(g.Topics)-1]
			sk := &t.SKs[len(t.SKs)-1]
			sk.SPs = append(sk.SPs, sp)
		}
	}
	return d, groups, true, rows.Err()
}

// dskpsPage is the Admin's DSKP library: its list, and the upload form unless reading is off.
type dskpsPage struct {
	pageBase
	Off                     bool // DSKP reading is off: its model is not set
	DSKPs                   []dskp
	Years                   []string
	Subject, Year, Language string // the upload form as posted
	MaxBulk                 int    // PDFs a bulk upload may have
}

func (a *App) adminDSKPs(w http.ResponseWriter, r *http.Request) {
	a.renderDSKPs(w, r, http.StatusOK, &dskpsPage{})
}

func (a *App) renderDSKPs(w http.ResponseWriter, r *http.Request, status int, p *dskpsPage) {
	list, err := a.libraryDSKPs(r.Context(), dskpReading, dskpFailed, dskpDraft, dskpPublished)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	p.Off, p.DSKPs, p.Years, p.MaxBulk = !a.writer.ReadsDSKP(), list, teacherYears, maxBulkFiles
	a.render(w, r, status, "admin_dskps", p)
}

// dskpUpload is a DSKP upload form once checked: the fields as posted, and the PDF held in memory.
type dskpUpload struct {
	Subject, Year, Language string
	PDF                     []byte
}

// parseDSKPForm reads a posted upload form of up to body bytes, its files held in memory; when it cannot, status and
// key name the answer and the error text.
func parseDSKPForm(w http.ResponseWriter, r *http.Request, body int64) (status int, key string) {
	r.Body = http.MaxBytesReader(w, r.Body, body)
	if err := r.ParseMultipartForm(maxDSKPBytes + 1<<20); err != nil && !errors.Is(err, http.ErrNotMultipart) { // held in memory
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return http.StatusRequestEntityTooLarge, "dskps.err.too-large"
		}
		return http.StatusBadRequest, "dskps.err.unread"
	}
	return 0, ""
}

// checkDSKPFields tidies a DSKP's subject and checks it with its year and language, as the upload form and the bulk
// confirmation both need; key names the error text, empty when they are fine.
func checkDSKPFields(subject, year, language string) (tidy, key string) {
	subject = strings.Join(strings.Fields(subject), " ")
	switch {
	case subject == "" || utf8.RuneCountInString(subject) > maxDSKPSubject:
		return subject, "dskps.err.subject"
	case !slices.Contains(teacherYears, year):
		return subject, "dskps.err.year"
	case language != "ms" && language != "en":
		return subject, "dskps.err.language"
	}
	return subject, ""
}

// readDSKPUpload reads and checks a posted DSKP upload form, the Admin's and a Teacher's alike. When it is refused, key
// names the error text and status the answer; the fields read so far come back to fill the form again.
func readDSKPUpload(w http.ResponseWriter, r *http.Request) (u dskpUpload, status int, key string, err error) {
	if status, key := parseDSKPForm(w, r, maxDSKPBytes+64<<10); key != "" {
		return u, status, key, nil
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	u.Year, u.Language = r.FormValue("year"), r.FormValue("language")
	if u.Subject, key = checkDSKPFields(r.FormValue("subject"), u.Year, u.Language); key != "" {
		return u, http.StatusUnprocessableEntity, key, nil
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return u, http.StatusUnprocessableEntity, "dskps.err.pdf", nil
	}
	defer file.Close()
	if header.Size > maxDSKPBytes {
		return u, http.StatusRequestEntityTooLarge, "dskps.err.too-large", nil
	}
	if u.PDF, err = io.ReadAll(file); err != nil {
		return u, 0, "", err
	}
	if !bytes.HasPrefix(u.PDF, []byte("%PDF-")) {
		return u, http.StatusUnprocessableEntity, "dskps.err.pdf", nil
	}
	return u, 0, "", nil
}

// uploadDSKP takes the Admin's DSKP PDF, subject, year and language, and starts the read in the background. The PDF is held in
// memory only: nothing of it reaches the disk or the database.
func (a *App) uploadDSKP(w http.ResponseWriter, r *http.Request) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	replaces, ok := replacedDSKP(r) // the DSKP this upload is a new edition of, if any
	if !ok {
		a.notFound(w, r)
		return
	}
	p := &dskpsPage{}
	fail := func(status int, key string) {
		p.Error = text.T(lang, key)
		if replaces != 0 {
			a.renderAdminDSKP(w, r, status, replaces, p.Error) // the Admin stays on the DSKP's page
			return
		}
		a.renderDSKPs(w, r, status, p)
	}
	if !a.writer.ReadsDSKP() {
		fail(http.StatusServiceUnavailable, "dskps.off")
		return
	}
	u, status, key, err := readDSKPUpload(w, r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	p.Subject, p.Year, p.Language = u.Subject, u.Year, u.Language
	if key != "" {
		fail(status, key)
		return
	}
	id, err := a.insertDSKP(r.Context(), u.Subject, u.Year, u.Language, replaces)
	switch {
	case errors.Is(err, errNoStandard):
		a.notFound(w, r)
		return
	case errors.Is(err, errEditionPending):
		fail(http.StatusConflict, "dskps.err.edition")
		return
	case err != nil:
		a.serverError(w, r, fmt.Errorf("save DSKP: %w", err))
		return
	}
	a.startReadingDSKP(id, u)
	http.Redirect(w, r, "/admin/dskps/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

// startReadingDSKP reads the standards of the saved DSKP id from the upload's PDF in the background.
func (a *App) startReadingDSKP(id int64, u dskpUpload) {
	a.reading.Add(1)
	go a.readDSKP(id, aiwriter.DSKPRequest{PDF: u.PDF, Language: u.Language})
}

// readDSKP reads the standards from the PDF and saves them, which makes the DSKP a draft, or records why it failed. It
// is the one holder of the PDF once the upload answers, and lets go of its copy as the read ends. A read a restart or Close
// cut short is a failure too; saving after the DSKP was failed already, by a restart's sweep, changes nothing.
func (a *App) readDSKP(id int64, req aiwriter.DSKPRequest) {
	defer a.reading.Done()
	a.survive("DSKP reading", func() {
		sks, err := aiwriter.ReadDSKP(a.readCtx, a.writer, req)
		req.PDF = nil // a Teacher's PDF is kept by their upload, in the store; this copy is not
		if err == nil {
			err = a.saveDSKPStandards(id, sks)
		}
		if err != nil {
			failure := dskpFailure(err)
			if failure == "unavailable" {
				a.logError(nil, fmt.Errorf("read DSKP %d: %w", id, err))
			}
			if _, err := a.db.ExecContext(context.Background(), `UPDATE dskps SET state = 'failed', failure = $2 WHERE id = $1 AND state = 'reading'`, id, failure); err != nil {
				a.logError(nil, fmt.Errorf("record DSKP %d failed: %w", id, err))
			}
		}
	})
}

// dskpFailure is the reason a read failed, as dskps.failure.* names it.
func dskpFailure(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "restart"
	case errors.Is(err, aiwriter.ErrNotConfigured):
		return "not-configured"
	case errors.Is(err, aiwriter.ErrOverLimit):
		return "over-limit"
	case errors.Is(err, aiwriter.ErrBadShape):
		return "unreadable"
	}
	return "unavailable"
}

// saveDSKPStandards makes the DSKP a draft with the standards that were read, unless it is no longer being read.
func (a *App) saveDSKPStandards(id int64, sks []aiwriter.SK) error {
	ctx := context.Background()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE dskps SET state = 'draft' WHERE id = $1 AND state = 'reading'`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil // failed by a restart's sweep meanwhile
	}
	for i, sk := range sks {
		var skID int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO dskp_sks (dskp_id, position, grouping, topic, code, text) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			id, i, strings.TrimSpace(sk.Grouping), strings.TrimSpace(sk.Topic), strings.TrimSpace(sk.Code), strings.TrimSpace(sk.Text)).Scan(&skID); err != nil {
			return err
		}
		for j, sp := range sk.SPs {
			if _, err := tx.ExecContext(ctx, `INSERT INTO dskp_sps (sk_id, position, code, text) VALUES ($1, $2, $3, $4)`,
				skID, j, strings.TrimSpace(sp.Code), strings.TrimSpace(sp.Text)); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// failInterruptedDSKPReads marks every DSKP still being read as failed: a restart ended the read that was holding its PDF,
// and the Admin uploads it again.
func (a *App) failInterruptedDSKPReads(ctx context.Context) error {
	if _, err := a.db.ExecContext(ctx, `UPDATE dskps SET state = 'failed', failure = 'restart' WHERE state = 'reading'`); err != nil {
		return fmt.Errorf("fail interrupted DSKP reads: %w", err)
	}
	return nil
}

func dskpID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil
}

func (a *App) adminDSKP(w http.ResponseWriter, r *http.Request) {
	id, ok := dskpID(r)
	if !ok {
		a.notFound(w, r)
		return
	}
	a.renderAdminDSKP(w, r, http.StatusOK, id, "")
}

// publishDSKP makes a draft visible to Teachers. Publishing a published DSKP changes nothing; a DSKP still being read or
// failed cannot be published.
func (a *App) publishDSKP(w http.ResponseWriter, r *http.Request) {
	id, ok := dskpID(r)
	if !ok {
		a.notFound(w, r)
		return
	}
	published, err := a.publishDraft(r.Context(), id)
	if err != nil {
		a.serverError(w, r, fmt.Errorf("publish DSKP: %w", err))
		return
	}
	if !published {
		if _, _, found, err := a.libraryDSKP(r.Context(), id, dskpPublished); err != nil || !found {
			if err != nil {
				a.serverError(w, r, err)
			} else {
				a.notFound(w, r)
			}
			return
		}
	}
	http.Redirect(w, r, "/admin/dskps/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

// dskpList is what the dskp-list partial shows: a Teacher's DSKPs, with Make an RPH prompt and Delete where the page has them.
// Delete returns to next, if given.
type dskpList struct {
	Lang         string
	DSKPs        []dskp
	Make, Delete bool
	Next         string
}

// newDSKPList is the template function dskpList.
func newDSKPList(lang string, dskps []dskp, withMake, del bool, next string) dskpList {
	return dskpList{Lang: lang, DSKPs: dskps, Make: withMake, Delete: del, Next: next}
}
