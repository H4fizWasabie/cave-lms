package app

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// manualLine is one person of a Manual Certificates paste, with the number of the line they were typed on.
type manualLine struct {
	N        int
	Name, IC string // IC as stored: normalised
}

// manualCertificates are the Live Course's valid Manual Certificates, in the order they were issued.
func (a *App) manualCertificates(ctx context.Context, courseID int64) ([]certificate, error) {
	return a.queryCertificates(ctx, `SELECT `+certificateColumns+` FROM certificates
		WHERE course_id = $1 AND learner_id IS NULL AND revoked_at IS NULL ORDER BY issued_at, year, number`, courseID)
}

// parseManual reads a paste of one person per line, as Name, IC: the IC follows the last comma. It returns the people,
// and in lang a problem for each line that cannot be issued: no name or IC, an IC that is not a valid IC or passport
// number, an IC typed twice, or an IC that already has a valid Certificate for the Course, Manual or a Learner's.
// The IC is not compared with Learners' accounts. With any problem nothing is to be issued.
func (a *App) parseManual(ctx context.Context, lang string, courseID int64, paste string) (people []manualLine, problems []string, err error) {
	seen := map[string]bool{}
	for i, line := range strings.Split(paste, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		n := i + 1
		at := strings.LastIndex(line, ",")
		if at < 0 {
			problems = append(problems, text.T(lang, "adm.manual.err.missing", n))
			continue
		}
		name, typed := strings.TrimSpace(line[:at]), strings.TrimSpace(line[at+1:])
		ic := normaliseIC(typed)
		var taken bool
		switch {
		case name == "" || utf8.RuneCountInString(name) > 200 || ic == "":
			problems = append(problems, text.T(lang, "adm.manual.err.missing", n))
		case !validIC.MatchString(ic):
			problems = append(problems, text.T(lang, "adm.manual.err.ic", n, typed))
		case seen[ic]:
			problems = append(problems, text.T(lang, "adm.manual.err.twice", n, typed))
		default:
			err = a.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM certificates
				WHERE course_id = $1 AND revoked_at IS NULL AND learner_ic = $2)`, courseID, ic).Scan(&taken)
			if err != nil {
				return nil, nil, err
			}
			if taken {
				problems = append(problems, text.T(lang, "adm.manual.err.has-valid", n, typed))
			}
			people = append(people, manualLine{n, name, ic})
		}
		seen[ic] = true
	}
	if len(people) == 0 && len(problems) == 0 {
		problems = append(problems, text.T(lang, "adm.manual.err.empty"))
	}
	return people, problems, nil
}

// issueManualCertificates issues a Manual Certificate for each person pasted into a Live Course's box, all or
// nothing: with any bad line it issues none and shows the paste again with every bad line listed. Each takes the next
// Certificate No. and is never emailed.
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
	paste := r.PostFormValue("people")
	people, problems, err := a.parseManual(r.Context(), lang, c.ID, paste)
	if err == nil && len(problems) == 0 {
		err = a.insertManual(r.Context(), c.ID, people)
		if isUniqueViolation(err) { // another paste of the same IC got in first
			if _, problems, err = a.parseManual(r.Context(), lang, c.ID, paste); err == nil && len(problems) == 0 {
				err = fmt.Errorf("issue Manual Certificates for course %d: an IC clashed but none is taken", c.ID)
			}
		}
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if len(problems) > 0 {
		a.showAdminCourse(w, r, http.StatusUnprocessableEntity, c, paste, problems)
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
			INSERT INTO certificates (id, course_id, learner_name, learner_ic, course_title, days, issued_at, year, number, logo_key)
			SELECT $1, c.id, $3, $4, c.title, c.days, $5, $6, $7, o.logo_key FROM courses c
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
