package app

import (
	"net/http"
	"strconv"

	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// issueDesign is the SQL for the Design a Certificate of the course aliased course is issued on, for every insert that
// records one: the Course's own pick, else its Organisation's default Design, else null, which is CAVELMS's own
// design. The Certificate keeps what this resolves to at issue (ADR 0034).
func issueDesign(course string) string {
	return `COALESCE(` + course + `.design_id, (SELECT d.id FROM certificate_designs d
		WHERE d.organisation_id = ` + course + `.organisation_id AND d.is_default AND NOT d.retired))`
}

func organisationEditPath(o organisation) string {
	return "/admin/organisations/" + strconv.FormatInt(o.ID, 10) + "/edit"
}

// designAction is the handler of a Design action on the Design named by {did} of Organisation {id}: it runs act, which
// returns the catalog key of why the action is refused ("" when done), then goes back to the Organisation's page, or
// shows that page with the reason.
func (a *App) designAction(act func(r *http.Request, o organisation, d certificateDesign) (refused string, err error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		o, ok := a.organisationFor(w, r)
		if !ok {
			return
		}
		d, ok := a.designFor(w, r, o)
		if !ok {
			return
		}
		refused, err := act(r, o, d)
		if err == nil && refused != "" {
			var lang string
			if lang, err = a.language(r); err == nil {
				var p *organisationFormPage
				if p, err = a.organisationPage(r, o, newDesignForm(lang, nil), text.T(lang, refused)); err == nil {
					a.render(w, r, http.StatusConflict, "organisation_form", p)
					return
				}
			}
		}
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		http.Redirect(w, r, organisationEditPath(o), http.StatusSeeOther)
	}
}

// makeDefaultDesign makes d its Organisation's default Design, moving the flag from the one that had it. A retired
// Design is not used as a default, so it is refused.
func (a *App) makeDefaultDesign(r *http.Request, o organisation, d certificateDesign) (string, error) {
	if d.Retired {
		return "design.err.default-retired", nil
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(r.Context(), `UPDATE certificate_designs SET is_default = false WHERE organisation_id = $1 AND is_default`, o.ID); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(r.Context(), `UPDATE certificate_designs SET is_default = true WHERE id = $1 AND NOT retired`, d.ID); err != nil {
		return "", err
	}
	return "", tx.Commit()
}

// retireDesign hides d from the Course form's picker and from being a default; retiring the default clears its flag.
// Its Certificates, and a Course that picked it, keep using it.
func (a *App) retireDesign(r *http.Request, _ organisation, d certificateDesign) (string, error) {
	_, err := a.db.ExecContext(r.Context(), `UPDATE certificate_designs SET retired = true, is_default = false WHERE id = $1`, d.ID)
	return "", err
}

func (a *App) unretireDesign(r *http.Request, _ organisation, d certificateDesign) (string, error) {
	_, err := a.db.ExecContext(r.Context(), `UPDATE certificate_designs SET retired = false WHERE id = $1`, d.ID)
	return "", err
}

// duplicateDesign copies d's artwork, placements and date language into a new Design of its Organisation that is not
// the default, not retired and used by nothing, then opens it to edit. The artwork file is shared, never copied or deleted.
func (a *App) duplicateDesign(w http.ResponseWriter, r *http.Request) {
	o, ok := a.organisationFor(w, r)
	if !ok {
		return
	}
	d, ok := a.designFor(w, r, o)
	if !ok {
		return
	}
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	var id int64
	err = a.db.QueryRowContext(r.Context(), `INSERT INTO certificate_designs (organisation_id, name, artwork_key, date_language, placements)
		SELECT organisation_id, $2, artwork_key, date_language, placements FROM certificate_designs WHERE id = $1 RETURNING id`,
		d.ID, text.T(lang, "design.copy", d.Name)).Scan(&id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/organisations/"+strconv.FormatInt(o.ID, 10)+"/designs/"+strconv.FormatInt(id, 10)+"/edit", http.StatusSeeOther)
}

// deleteDesignPage is the confirmation page for deleting d, refused with the catalog key errKey when not "".
func deleteDesignPage(o organisation, d certificateDesign, errKey string) confirmation {
	base := "/admin/organisations/" + strconv.FormatInt(o.ID, 10)
	return confirmation{pageBase: pageBase{Error: errKey}, Side: "organisations", Heading: "design.delete", Question: "adm.delete-ask",
		Cancel: base + "/edit", Action: base + "/designs/" + strconv.FormatInt(d.ID, 10) + "/delete"}
}

// confirmDeleteDesign asks the Admin to confirm deleting a Design.
func (a *App) confirmDeleteDesign(w http.ResponseWriter, r *http.Request) {
	o, ok := a.organisationFor(w, r)
	if !ok {
		return
	}
	if d, ok := a.designFor(w, r, o); ok {
		a.confirm(w, r, http.StatusOK, deleteDesignPage(o, d, ""), d.Name)
	}
}

// deleteDesign removes a Design no Certificate and no Course uses, once its confirmation page is posted. Its artwork file
// is kept, as a copy of the Design may share it.
func (a *App) deleteDesign(w http.ResponseWriter, r *http.Request) {
	o, ok := a.organisationFor(w, r)
	if !ok {
		return
	}
	d, ok := a.designFor(w, r, o)
	if !ok || unconfirmed(w, r) {
		return
	}
	_, err := a.db.ExecContext(r.Context(), `DELETE FROM certificate_designs WHERE id = $1`, d.ID)
	if isForeignKeyError(err) {
		a.confirm(w, r, http.StatusConflict, deleteDesignPage(o, d, "design.err.delete-in-use"), d.Name)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, organisationEditPath(o), http.StatusSeeOther)
}
