package app

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"

	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// A Teacher's School logo (spec #662) is one picture kept with their Folder files, in the store under its own key, and served
// only to its owner at logoPath. It is the picture as uploaded, not cropped or re-encoded, and does not count toward the
// Storage allowance. It prints at the top of their RPH pages (teachers_print.go).

const (
	logoPath = portalPath + "/profile/logo"
	maxLogo  = 2 << 20 // the largest School logo upload
)

// logoOf is the store key and content type of the account's School logo; key is "" when it has none.
func (a *App) logoOf(ctx context.Context, learnerID int64) (key, contentType string, err error) {
	err = a.db.QueryRowContext(ctx, `SELECT storage_key, content_type FROM teacher_logos WHERE learner_id = $1`, learnerID).Scan(&key, &contentType)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	return key, contentType, err
}

// showLogo sets what the profile page and the print pages read of the account's School logo: whether it has one, and whether the
// profile page offers to change it, which is for the Admin until the release (#676), as the rest of the redesigned portal is.
func (a *App) showLogo(ctx context.Context, p *portalPage, learnerID int64) error {
	key, _, err := a.logoOf(ctx, learnerID)
	p.Logo, p.LogoOpen = key != "", p.Access.Admin() || a.previewOpen
	return err
}

// readLogo reads the form's "logo" file. A file that is missing, too large, not a JPEG, PNG or WebP by its first bytes, or whose
// picture header cannot be read is refused with the status and the catalog key of the reason, and nothing is stored.
func (a *App) readLogo(w http.ResponseWriter, r *http.Request) (status int, refusal string, data []byte, contentType string, err error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxLogo+64<<10) // room for the form around the file
	file, header, err := r.FormFile("logo")
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		return http.StatusRequestEntityTooLarge, "school-logo.err.too-large", nil, "", nil
	case errors.Is(err, http.ErrMissingFile), errors.Is(err, http.ErrNotMultipart):
		return http.StatusUnprocessableEntity, "picture.err.type", nil, "", nil
	case err != nil:
		return http.StatusBadRequest, "adm.gallery.unread", nil, "", nil
	}
	defer file.Close()
	if header.Size > maxLogo {
		return http.StatusRequestEntityTooLarge, "school-logo.err.too-large", nil, "", nil
	}
	if data, err = io.ReadAll(io.LimitReader(file, maxLogo+1)); err != nil {
		return 0, "", nil, "", err
	}
	if len(data) > maxLogo {
		return http.StatusRequestEntityTooLarge, "school-logo.err.too-large", nil, "", nil
	}
	_, contentType, err = sniffPicture(bytes.NewReader(data))
	if err != nil {
		return 0, "", nil, "", err
	}
	if contentType == "" {
		return http.StatusUnprocessableEntity, "picture.err.type", nil, "", nil
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil { // the file says it is a picture; its header must too
		return http.StatusUnprocessableEntity, "school-logo.err.unreadable", nil, "", nil
	}
	return 0, "", data, contentType, nil
}

// saveLogo is the Teacher uploading their School logo, replacing the one they had, whose file is then deleted from the store.
func (a *App) saveLogo(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
	l, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	status, refusal, data, contentType, err := a.readLogo(w, r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if refusal != "" {
		lang, err := a.language(r)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		a.showProfile(w, r, acc, status, text.T(lang, refusal))
		return
	}
	token, err := newToken()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	key := "logo-" + token[:22]
	if err := a.datasets.Put(r.Context(), key, data); err != nil {
		a.serverError(w, r, fmt.Errorf("put School logo %s: %w", key, err))
		return
	}
	if err := a.replaceLogo(r.Context(), l.ID, key, contentType); err != nil {
		a.dropDataset(r.Context(), r, key) // it was never kept
		a.serverError(w, r, err)
		return
	}
	a.dropDeletedFiles(r.Context(), r) // the one it replaced, queued as its record went
	http.Redirect(w, r, portalPath+"/profile", http.StatusSeeOther)
}

// replaceLogo makes key, of contentType, the account's School logo, or with key "" removes it. The record of the one it replaces
// goes with it, which queues that file for deletion.
func (a *App) replaceLogo(ctx context.Context, learnerID int64, key, contentType string) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM teacher_logos WHERE learner_id = $1`, learnerID); err != nil {
		return fmt.Errorf("remove School logo: %w", err)
	}
	if key != "" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO teacher_logos (learner_id, storage_key, content_type) VALUES ($1, $2, $3)`, learnerID, key, contentType); err != nil {
			return fmt.Errorf("save School logo: %w", err)
		}
	}
	return tx.Commit()
}

// deleteLogo is the Teacher removing their School logo; nothing to remove is not an error.
func (a *App) deleteLogo(w http.ResponseWriter, r *http.Request, _ teacherAccess) {
	l, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if err := a.replaceLogo(r.Context(), l.ID, "", ""); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.dropDeletedFiles(r.Context(), r)
	http.Redirect(w, r, portalPath+"/profile", http.StatusSeeOther)
}

// teacherLogo sends the account its own School logo, whether or not their access has ended; Not found without one. The address
// names no one, so no one else's can be asked for.
func (a *App) teacherLogo(w http.ResponseWriter, r *http.Request) {
	l, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	key, contentType, err := a.logoOf(r.Context(), l.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if key == "" {
		a.notFound(w, r)
		return
	}
	data, err := a.datasets.Get(r.Context(), key)
	if err != nil {
		a.serverError(w, r, fmt.Errorf("get School logo %s: %w", key, err))
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store") // a replaced logo shows at once
	_, _ = w.Write(data)
}
