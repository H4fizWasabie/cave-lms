package app

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"slices"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// A Teacher's own DSKPs (ADR 0029): a Teacher with Teachers Portal Pro uploads a DSKP the library lacks, the AI reads it as
// it reads the Admin's, and only that Teacher sees it, unchecked. It is never published to the library: every library
// query asks for owner_id IS NULL, and the Teacher's own is always asked for by its owner.

// maxTeacherDSKPUploads is how many DSKPs a Teacher may start uploading in a calendar month, Malaysia time.
const maxTeacherDSKPUploads = 5

var errUploadLimit = errors.New("DSKP upload limit reached")

// teacherDSKPUploadsLeft is how many uploads the account has left this calendar month, Malaysia time, and when the month
// ends and the count starts again.
func teacherDSKPUploadsLeft(ctx context.Context, q queryer, learnerID int64) (left int, resets time.Time, err error) {
	const monthKL = `date_trunc('month', now() AT TIME ZONE 'Asia/Kuala_Lumpur')`
	var used int
	err = q.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM teacher_dskp_uploads WHERE learner_id = $1 AND started_at >= `+monthKL+` AT TIME ZONE 'Asia/Kuala_Lumpur'),
		(`+monthKL+` + interval '1 month') AT TIME ZONE 'Asia/Kuala_Lumpur'`, learnerID).Scan(&used, &resets)
	return max(maxTeacherDSKPUploads-used, 0), resets.In(malaysia), err
}

// needsPro is what a Teacher who has no running Teachers Portal Pro is told uploading needs: when their Pro starts, if a
// period is queued after the trial, Malaysia time.
func needsPro(lang string, acc teacherAccess) string {
	if acc.ProStarts.IsZero() {
		return text.T(lang, "teachers.dskps.needs-pro")
	}
	return text.T(lang, "teachers.dskps.pro-starts", text.Date(lang, acc.ProStarts.In(malaysia)))
}

// dskpsSection is the Your DSKPs section of the RPH prompt page: the Teacher's own DSKPs and the form to upload another.
type dskpsSection struct {
	dskpForm
	Own       []dskp
	Off       bool // DSKP reading is off: its model is not set
	CanUpload bool
	NeedsPro  string // what a Teacher who cannot upload is told, in the page's language
	Years     []string
	Reading   bool      // one of the Teacher's uploads is still being read
	Left, Max int       // uploads left this month, of Max
	Resets    time.Time // when the month ends
}

// UploadTarget is where the "Upload it" link goes: the form's first field, which the browser focuses, when the section
// shows the form, else the section, which says why it does not (#656).
func (s dskpsSection) UploadTarget() string {
	if s.CanUpload && !s.Off && s.Left > 0 {
		return "#dskp-subject"
	}
	return "#dskps"
}

// dskpForm is an upload as the section shows it again after a refusal: the form as posted, and why it was refused.
type dskpForm struct {
	Subject, Year, Language string
	Error                   string // why this upload was refused
	LimitHit                bool   // this upload was refused for the limit
}

// ResetsOn is the day the Teacher can upload again, when they have no uploads left.
func (s dskpsSection) ResetsOn(lang string) string { return text.Date(lang, s.Resets) }

// dskpsSectionFor is the Your DSKPs section for a Teacher: their uploads, and whether they may upload another. The form as
// posted and the refusal an upload came back with are left for the caller to set.
func (a *App) dskpsSectionFor(ctx context.Context, acc teacherAccess, learnerID int64, lang string) (s dskpsSection, err error) {
	if s.Own, err = a.ownDSKPs(ctx, learnerID); err != nil {
		return s, err
	}
	s.Reading = slices.ContainsFunc(s.Own, dskp.Reading)
	if s.Left, s.Resets, err = teacherDSKPUploadsLeft(ctx, a.db, learnerID); err != nil {
		return s, fmt.Errorf("count DSKP uploads: %w", err)
	}
	s.Max, s.Off, s.Years = maxTeacherDSKPUploads, !a.writer.ReadsDSKP(), teacherYears
	s.CanUpload, s.NeedsPro = acc.Pro() || acc.Admin(), needsPro(lang, acc)
	return s, nil
}

// ownDSKPs lists the DSKPs the account uploaded for themselves, newest first.
func (a *App) ownDSKPs(ctx context.Context, owner int64) ([]dskp, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT `+dskpColumns+` FROM dskps d WHERE d.owner_id = $1 ORDER BY d.id DESC`, owner)
	if err != nil {
		return nil, fmt.Errorf("list own DSKPs: %w", err)
	}
	defer rows.Close()
	var list []dskp
	for rows.Next() {
		d, err := scanDSKP(rows)
		if err != nil {
			return nil, fmt.Errorf("list own DSKPs: %w", err)
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

// teacherUploadDSKP takes a DSKP a Teacher with Teachers Portal Pro uploads for themselves, and keeps its PDF in their
// Folder: the Admin's own are not kept. A refused upload comes back as the RPH prompt page, its Your DSKPs section saying why.
func (a *App) teacherUploadDSKP(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	l, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	var form dskpForm // what the section shows again: the form as posted, and why it was refused
	refuse := func(status int) {
		p, err := a.rphHomePage(r, acc)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		p.DSKPs.dskpForm = form
		a.renderRPH(w, r, status, p)
	}
	switch {
	case !acc.Pro() && !acc.Admin():
		form.Error = needsPro(lang, acc)
		refuse(http.StatusForbidden)
		return
	case !a.writer.ReadsDSKP():
		refuse(http.StatusServiceUnavailable) // the section says reading is off
		return
	}
	u, status, key, err := readDSKPUpload(w, r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	form.Subject, form.Year, form.Language = u.Subject, u.Year, u.Language
	if key != "" {
		form.Error = text.T(lang, key)
		refuse(status)
		return
	}
	id, err := a.takeOwnDSKP(r.Context(), r, l.ID, acc.Admin(), u)
	if errors.Is(err, errUploadLimit) {
		form.LimitHit = true // the page says so, and names the day
		refuse(http.StatusTooManyRequests)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.startReadingDSKP(id, u)
	http.Redirect(w, r, portalPath+"#dskps", http.StatusSeeOther)
}

// takeOwnDSKP saves the DSKP an account uploaded for themselves and, unless it is the Admin's, keeps its PDF. An account with
// no uploads left is refused before the PDF goes to the store, so it costs no write; saveOwnDSKP asks again under the lock,
// which is the real limit. A PDF whose DSKP could not be saved is queued for deletion, so a failed delete leaves no orphan.
func (a *App) takeOwnDSKP(ctx context.Context, r *http.Request, owner int64, admin bool, u dskpUpload) (id int64, err error) {
	left, _, err := teacherDSKPUploadsLeft(ctx, a.db, owner)
	if err != nil {
		return 0, fmt.Errorf("count DSKP uploads: %w", err)
	}
	if left == 0 {
		return 0, errUploadLimit
	}
	var stored string // the key of the kept PDF; none for the Admin's
	if !admin {
		if stored, err = a.keepDSKPPDF(ctx, u.PDF); err != nil {
			return 0, err
		}
	}
	if id, err = a.saveOwnDSKP(ctx, owner, u, stored); err != nil && stored != "" {
		ctx = context.WithoutCancel(ctx)
		if _, qerr := a.db.ExecContext(ctx, `INSERT INTO stored_file_deletions (storage_key) VALUES ($1) ON CONFLICT DO NOTHING`, stored); qerr != nil {
			a.logError(r, fmt.Errorf("queue refused DSKP PDF %s for deletion: %w", stored, qerr))
			a.dropDataset(ctx, r, stored) // the queue is out of reach: delete it here
		} else {
			a.dropDeletedFiles(ctx, r)
		}
	}
	return id, err
}

// keepDSKPPDF puts a Teacher's uploaded DSKP PDF in the store and returns its key. It is not counted toward the Storage
// allowance.
func (a *App) keepDSKPPDF(ctx context.Context, pdf []byte) (string, error) {
	token, err := newToken()
	if err != nil {
		return "", err
	}
	key := "dskp-" + token[:22]
	if err := a.datasets.Put(ctx, key, pdf); err != nil {
		return "", fmt.Errorf("put DSKP PDF %s: %w", key, err)
	}
	return key, nil
}

// saveOwnDSKP records an upload started by the account and saves its DSKP, with the kept PDF's storage key unless it is "",
// unless the account has started its 5 this month. The account's row is locked meanwhile, so two uploads at once cannot both
// be the fifth.
func (a *App) saveOwnDSKP(ctx context.Context, owner int64, u dskpUpload, storageKey string) (id int64, err error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM learners WHERE id = $1 FOR UPDATE`, owner); err != nil {
		return 0, fmt.Errorf("lock account: %w", err)
	}
	left, _, err := teacherDSKPUploadsLeft(ctx, tx, owner)
	if err != nil {
		return 0, fmt.Errorf("count DSKP uploads: %w", err)
	}
	if left == 0 {
		return 0, errUploadLimit
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO teacher_dskp_uploads (learner_id) VALUES ($1)`, owner); err != nil {
		return 0, fmt.Errorf("record DSKP upload: %w", err)
	}
	if err := tx.QueryRowContext(ctx, `INSERT INTO dskps (subject, year, language, owner_id, storage_key) VALUES ($1, $2, $3, $4, NULLIF($5, '')) RETURNING id`,
		u.Subject, u.Year, u.Language, owner, storageKey).Scan(&id); err != nil {
		return 0, fmt.Errorf("save own DSKP: %w", err)
	}
	return id, tx.Commit()
}

// downloadDSKPPDF sends the kept PDF of a Teacher's DSKP to its owner, whether or not their access has ended, or to the Admin.
// Anyone else, and a DSKP with no kept PDF, gets Not found, so another Teacher's DSKPs are not revealed.
func (a *App) downloadDSKPPDF(w http.ResponseWriter, r *http.Request) {
	l, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	id, ok := dskpID(r)
	if !ok {
		a.notFound(w, r)
		return
	}
	var owner sql.NullInt64
	var subject, year, key string
	err = a.db.QueryRowContext(r.Context(), `SELECT owner_id, subject, year, storage_key FROM dskps WHERE id = $1 AND storage_key IS NOT NULL`, id).
		Scan(&owner, &subject, &year, &key)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && owner.Int64 != l.ID && !l.IsAdmin) {
		a.notFound(w, r)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	data, err := a.datasets.Get(r.Context(), key)
	if err != nil {
		a.serverError(w, r, fmt.Errorf("get DSKP PDF %s: %w", key, err))
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "DSKP " + subject + " " + year + ".pdf"}))
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(data)
}

// deleteOwnDSKP deletes a DSKP the Teacher uploaded, in whatever state it is, with its kept PDF, and returns to the local
// address in "next" (My folder, where its Delete button is), else to the Your DSKPs section. It gives no upload back: the
// month's count is of uploads started. A read still running for it finds it gone and changes nothing. It needs no running
// trial or Pro, so a Teacher whose access ended can still tidy up from their Folder.
func (a *App) deleteOwnDSKP(w http.ResponseWriter, r *http.Request) {
	id, ok := dskpID(r)
	l, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if !ok {
		a.notFound(w, r)
		return
	}
	res, err := a.db.ExecContext(r.Context(), `DELETE FROM dskps WHERE id = $1 AND owner_id = $2`, id, l.ID)
	if err != nil {
		a.serverError(w, r, fmt.Errorf("delete own DSKP: %w", err))
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		a.notFound(w, r)
		return
	}
	a.dropDeletedFiles(r.Context(), r) // its kept PDF, queued as its record went
	http.Redirect(w, r, cmp.Or(localPath(r.PostFormValue("next")), portalPath+"#dskps"), http.StatusSeeOther)
}

// teacherUploadRow is a subject and year Teachers uploaded a DSKP of for themselves, and how many Teachers did.
type teacherUploadRow struct {
	Subject, Year string
	Teachers      int
}

// teacherUploadsPage is the Admin's list of what Teachers uploaded for themselves, to see which DSKPs to add to the library.
type teacherUploadsPage struct {
	pageBase
	Rows []teacherUploadRow
}

// adminTeacherUploads lists, by subject (ignoring case) and year, the DSKPs Teachers uploaded for themselves and the AI read,
// and the subjects and years of the Slots in Teachers' My schedule that no published DSKP of the library covers (an RPH cannot be
// written for them, #669), most wanted first. A Teacher counts once for each. It shows no Teacher and links to no DSKP: the Admin
// loads their own copy through the library.
func (a *App) adminTeacherUploads(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.QueryContext(r.Context(), `
		SELECT (array_agg(subject ORDER BY src, id))[1], year, count(DISTINCT learner_id)
		FROM (
			SELECT d.subject, d.year, d.owner_id AS learner_id, 0 AS src, d.id
			FROM dskps d JOIN learners l ON l.id = d.owner_id
			WHERE d.state = 'draft' AND NOT l.is_admin
			UNION ALL
			SELECT s.subject, s.year, s.learner_id, 1, 0
			FROM teacher_slots s JOIN learners l ON l.id = s.learner_id
			WHERE NOT l.is_admin
				AND s.from_date = (SELECT max(from_date) FROM teacher_schedules WHERE learner_id = s.learner_id)
				AND NOT EXISTS (SELECT 1 FROM dskps p WHERE p.owner_id IS NULL AND p.state = 'published' AND lower(p.subject) = lower(s.subject) AND p.year = s.year)
		) m
		GROUP BY lower(subject), year
		ORDER BY 3 DESC, lower(subject), year`)
	if err != nil {
		a.serverError(w, r, fmt.Errorf("list Teacher uploads: %w", err))
		return
	}
	defer rows.Close()
	p := &teacherUploadsPage{}
	for rows.Next() {
		var row teacherUploadRow
		if err := rows.Scan(&row.Subject, &row.Year, &row.Teachers); err != nil {
			a.serverError(w, r, fmt.Errorf("list Teacher uploads: %w", err))
			return
		}
		p.Rows = append(p.Rows, row)
	}
	if err := rows.Err(); err != nil {
		a.serverError(w, r, fmt.Errorf("list Teacher uploads: %w", err))
		return
	}
	a.render(w, r, http.StatusOK, "admin_dskps_teachers", p)
}
