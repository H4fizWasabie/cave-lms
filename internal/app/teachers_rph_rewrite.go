package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/H4fizWasabie/cave-lms/internal/aiwriter"
	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// rewriteRPH has the AI write the RPH again for the same Slot from the same Standard Pembelajaran, found in the DSKP by their
// codes, and replaces the headings it writes (theme, standards, objectives, success criteria, activities, BBM, EMK, assessment),
// whatever the Teacher edited in them. The reflection, which is the Teacher's own, is kept. A rewrite is a write: it asks the
// Weekly RPH limit (#671) first, in the week of the RPH's date as a write does, and a failed one keeps the old RPH and costs
// nothing. The RPH's own copy of the Slot is enough, so one whose Slot was later removed from My schedule can be rewritten too;
// one whose DSKP, or all its standards, is gone cannot, as there is nothing to write it from.
func (a *App) rewriteRPH(w http.ResponseWriter, r *http.Request, acc teacherAccess) {
	l, lang, date, ref, ok := a.rphRequest(w, r)
	if !ok {
		return
	}
	row, ok, err := a.readRPH(r.Context(), l.ID, date, ref)
	_, hasState := stateOfTeacher(acc)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if !ok || !hasState {
		a.notFound(w, r)
		return
	}
	d, sks, err := a.dskpOfRPH(r.Context(), l.ID, row)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	codes := strings.Split(row.SPCodes, ",")
	req := aiwriter.RPHRequest{Language: d.Language, Subject: row.Subject, Year: row.Year, Minutes: row.End - row.Start}
	var topics, kandungan, pembelajaran, picked []string
	for _, sk := range sks {
		for _, sp := range sk.SPs {
			if !slices.Contains(codes, sp.Code) {
				continue
			}
			req.Standards = append(req.Standards, aiwriter.RPHStandard{Theme: sk.Group, Topic: sk.Topic, SKCode: sk.Code, SKText: sk.Text, SPCode: sp.Code, SPText: sp.Text})
			topics = appendNew(topics, strings.Join(slices.DeleteFunc([]string{sk.Group, sk.Topic}, func(x string) bool { return x == "" }), " · "))
			kandungan = appendNew(kandungan, sk.Code+" "+sk.Text)
			pembelajaran, picked = append(pembelajaran, sp.Code+" "+sp.Text), append(picked, sp.Code)
		}
	}
	if len(picked) == 0 {
		a.showRPH(w, r, acc, http.StatusUnprocessableEntity, row, date, ref, text.T(lang, "rph.err.rewrite-dskp"))
		return
	}
	release, err := a.mayWriteRPH(r.Context(), acc, l.ID) // a rewrite counts against the Weekly RPH limit, as a write does
	if errors.Is(err, errRPHLimit) {
		left, lerr := a.rphLeftOf(r.Context(), acc, l.ID)
		if lerr != nil || left == nil {
			a.serverError(w, r, errors.Join(err, lerr))
			return
		}
		a.showRPH(w, r, acc, http.StatusUnprocessableEntity, row, date, ref, left.limitText(lang))
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	kept := false
	defer func() { // a rewrite that stores nothing gives its place back
		if !kept {
			release()
		}
	}()
	h, err := aiwriter.WriteRPH(r.Context(), a.writer, req)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			a.logError(r, fmt.Errorf("rewrite RPH: %w", err))
		}
		a.showRPH(w, r, acc, http.StatusServiceUnavailable, row, date, ref, text.T(lang, "rph.err.rewrite"))
		return
	}
	res, err := a.db.ExecContext(r.Context(), `
		UPDATE rphs SET dskp_id = $4, language = $5, sp_codes = $6, topic = $7, standard_kandungan = $8, standard_pembelajaran = $9,
			objectives = $10, success_criteria = $11, activity_start = $12, activity_development = $13, activity_closing = $14,
			bbm = $15, emk = $16, assessment = $17, written_at = now(), edited_at = NULL
		WHERE learner_id = $1 AND on_date = $2 AND slot_ref = $3`, l.ID, date, ref, d.ID, d.Language, strings.Join(picked, ","),
		strings.Join(topics, "\n"), strings.Join(kandungan, "\n"), strings.Join(pembelajaran, "\n"),
		strings.TrimSpace(h.Objectives), strings.TrimSpace(h.SuccessCriteria), strings.TrimSpace(h.ActivityStart), strings.TrimSpace(h.ActivityDevelopment),
		strings.TrimSpace(h.ActivityClosing), strings.TrimSpace(h.BBM), strings.TrimSpace(h.EMK), strings.TrimSpace(h.Assessment))
	if err != nil {
		a.serverError(w, r, fmt.Errorf("save rewritten RPH: %w", err))
		return
	}
	if n, _ := res.RowsAffected(); n == 0 { // deleted while the AI wrote
		a.notFound(w, r)
		return
	}
	kept = true
	http.Redirect(w, r, rphAddress(date, ref), http.StatusSeeOther)
}

// dskpOfRPH is the DSKP the Teacher may write an RPH from now for the subject and year of row, with its standards: the same one a
// write would use, so a newer edition of the DSKP is taken up. It has no standards when there is none.
func (a *App) dskpOfRPH(ctx context.Context, learnerID int64, row rphRow) (d dskp, sks []rphSK, err error) {
	id, found, err := a.dskpForSlot(ctx, learnerID, row.Subject, row.Year)
	if err != nil || !found {
		return d, nil, err
	}
	d, sks, _, err = a.openableDSKP(ctx, learnerID, id)
	return d, sks, err
}
