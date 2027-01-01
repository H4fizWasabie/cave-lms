package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/H4fizWasabie/cave-lms/internal/mailer"
	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// inviteLinkLifetime is how long an invited account's link to set its password lives.
const inviteLinkLifetime = 7 * 24 * time.Hour

// invitation is a role the Admin gives by email.
type invitation struct {
	Name, Email, Role                  string
	CohortID, SchoolID, OrganisationID int64 // 0 for those the role does not have
}

// grantRow is a role as the Admin's pages list it.
type grantRow struct {
	ID                        int64
	Role, Name, Email, School string
	Verified                  bool // the account has set a password
}

// peopleSection is the list of people with a role and the form to invite one, on a Cohort's page and an Organisation's.
type peopleSection struct {
	People      []grantRow
	Action      string   // where the invite form posts
	Roles       []string // the roles the form offers; none when the page gives only one and does not ask
	NeedsSchool bool
	Schools     []school
	Typed       invitation
	Error       string
	Sent        bool // a link or notice has just been sent
}

// peopleSection lists the grants matching where, which takes arg as $1.
func (a *App) peopleSection(r *http.Request, lang, where string, arg int64, typed invitation, errKey string) (peopleSection, error) {
	p := peopleSection{Typed: typed, Sent: r.Method == http.MethodGet && r.URL.Query().Get("sent") == "1"}
	if errKey != "" {
		p.Error = text.T(lang, errKey)
	}
	rows, err := a.db.QueryContext(r.Context(), `SELECT g.id, g.role, l.name, l.email, coalesce(s.name, ''), l.verified_at IS NOT NULL
		FROM cohort_roles g JOIN learners l ON l.id = g.learner_id LEFT JOIN schools s ON s.id = g.school_id
		WHERE `+where+` ORDER BY g.role, lower(s.name), lower(l.name), g.id`, arg)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var g grantRow
		if err := rows.Scan(&g.ID, &g.Role, &g.Name, &g.Email, &g.School, &g.Verified); err != nil {
			return p, err
		}
		p.People = append(p.People, g)
	}
	return p, rows.Err()
}

// invitePerson gives a role on a Cohort.
func (a *App) invitePerson(w http.ResponseWriter, r *http.Request) {
	c, ok := a.adminCohortFor(w, r)
	if !ok {
		return
	}
	inv := invitation{Name: r.PostFormValue("name"), Email: r.PostFormValue("email"), Role: r.PostFormValue("role"), CohortID: c.ID}
	var errKey string
	if inv.Role != trackRole[c.Track] {
		errKey = "invite.err.role"
	} else if inv.Role == roleMonitoringTeacher {
		inv.SchoolID, _ = strconv.ParseInt(r.PostFormValue("school_id"), 10, 64)
		if inv.SchoolID <= 0 {
			errKey = "invite.err.school"
		}
	}
	if errKey == "" {
		var err error
		if errKey, err = a.invite(r, &inv); err != nil {
			a.serverError(w, r, err)
			return
		}
	}
	if errKey != "" {
		a.renderCohort(w, r, http.StatusUnprocessableEntity, c, inv, errKey)
		return
	}
	http.Redirect(w, r, "/admin/cohorts/"+strconv.FormatInt(c.ID, 10)+"?sent=1", http.StatusSeeOther)
}

// inviteRepresentative makes someone a representative of an Organisation.
func (a *App) inviteRepresentative(w http.ResponseWriter, r *http.Request) {
	o, ok := a.organisationFor(w, r)
	if !ok {
		return
	}
	inv := invitation{Name: r.PostFormValue("name"), Email: r.PostFormValue("email"), Role: roleOrganisationRep, OrganisationID: o.ID}
	errKey, err := a.invite(r, &inv)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if errKey != "" {
		lang, err := a.language(r)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		p, err := a.organisationPage(r, o, newDesignForm(lang, nil), "")
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		p.People.Typed, p.People.Error = inv, text.T(lang, errKey)
		a.render(w, r, http.StatusUnprocessableEntity, "organisation_form", p)
		return
	}
	http.Redirect(w, r, "/admin/organisations/"+strconv.FormatInt(o.ID, 10)+"/edit?sent=1", http.StatusSeeOther)
}

// invite gives inv's role to the account with its email, making one when there is none, and mails them. It returns the
// catalog key of why it refused, or "". inv is trimmed as it is read.
//
// An account with a password of its own (verified) only gets the role: nothing of it changes. One that is unverified
// proves nothing about who made it, so someone else may have registered the address first: whoever holds the inbox sets
// the password with the mailed link, and nothing the other chose keeps working.
func (a *App) invite(r *http.Request, inv *invitation) (errKey string, err error) {
	inv.Name, inv.Email = strings.TrimSpace(inv.Name), strings.TrimSpace(inv.Email)
	switch {
	case inv.Name == "" || utf8.RuneCountInString(inv.Name) > 200 || !storable(inv.Name):
		return "invite.err.name", nil
	case !validEmail(inv.Email):
		return "account.err.email", nil
	}
	ctx := r.Context()
	// Hashed before the transaction, so no row is held while bcrypt runs.
	unknownHash, err := unknownPasswordHash()
	if err != nil {
		return "", err
	}
	username, err := randomUsername()
	if err != nil {
		return "", fmt.Errorf("pick Username: %w", err)
	}
	var mail *roleMail
	err = a.changing(r, func(tx *sql.Tx, actor int64) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO learners (name, username, email, password_hash) VALUES ($1, $2, $3, $4) ON CONFLICT ((lower(email))) DO NOTHING`,
			inv.Name, username, inv.Email, unknownHash); err != nil {
			return err
		}
		mail = &roleMail{}
		// Locked, so an account that is being verified at this moment is not taken for unverified.
		if err := tx.QueryRowContext(ctx, `SELECT id, email, coalesce(language, ''), verified_at IS NOT NULL FROM learners WHERE lower(email) = lower($1) FOR UPDATE`,
			inv.Email).Scan(&mail.learnerID, &mail.to, &mail.language, &mail.verified); err != nil {
			return err
		}
		record := roleRecord{mail.learnerID, inv.Role, inv.CohortID, inv.SchoolID, inv.OrganisationID}
		var id int64
		err := tx.QueryRowContext(ctx, `INSERT INTO cohort_roles (learner_id, role, cohort_id, school_id, organisation_id)
			VALUES ($1, $2, NULLIF($3::bigint, 0), NULLIF($4::bigint, 0), NULLIF($5::bigint, 0)) ON CONFLICT DO NOTHING RETURNING id`,
			record.LearnerID, record.Role, record.CohortID, record.SchoolID, record.OrganisationID).Scan(&id)
		if err != nil {
			return err
		}
		if err := a.readRole(ctx, tx, id, mail); err != nil {
			return err
		}
		if err := recordChange(ctx, tx, actor, actionCreate, kindCohortRole, id, nil, record); err != nil {
			return err
		}
		if mail.verified {
			return nil
		}
		// The name and the address as the Admin typed them, and a Username of our own, not as whoever registered it chose.
		if _, err := tx.ExecContext(ctx, `UPDATE learners SET name = $2, email = $3, username = $4 WHERE id = $1`, mail.learnerID, inv.Name, inv.Email, username); err != nil {
			return err
		}
		mail.to = inv.Email
		mail.token, err = passwordSetupLink(ctx, tx, mail.learnerID, unknownHash)
		return err
	})
	switch {
	case errors.Is(err, sql.ErrNoRows): // the grant's insert did nothing
		return "invite.err.already", nil
	case isForeignKeyError(err): // the School, the Cohort or the Organisation is gone
		return "invite.err.gone", nil
	case err != nil:
		return "", err
	}
	return "", a.mailRole(r, mail)
}

// passwordSetupLink takes from an unverified account everything that could sign someone in to it, and returns the token
// of a new link to set its password, which also verifies the email.
func passwordSetupLink(ctx context.Context, tx *sql.Tx, learnerID int64, unknownHash string) (string, error) {
	for _, q := range []string{
		`DELETE FROM one_time_tokens WHERE learner_id = $1 AND purpose = '` + purposeVerifyEmail + `'`,
		`DELETE FROM sessions WHERE learner_id = $1`,
		`DELETE FROM cavetext_tokens WHERE learner_id = $1`,
	} {
		if _, err := tx.ExecContext(ctx, q, learnerID); err != nil {
			return "", err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE learners SET password_hash = $2 WHERE id = $1`, learnerID, unknownHash); err != nil {
		return "", err
	}
	return issueOneTimeToken(ctx, tx, learnerID, purposeResetPassword, inviteLinkLifetime)
}

// roleMail is the email that tells someone of a role.
type roleMail struct {
	learnerID    int64
	to, language string
	role, what   string // the role's code, and the name of the Cohort or Organisation it is on
	verified     bool
	token        string // of the link to set a password, when not verified
}

// readRole fills m with what the email says of grant id. It is read in the transaction, so nothing that can fail is left
// between saving a role and sending its email.
func (a *App) readRole(ctx context.Context, tx *sql.Tx, id int64, m *roleMail) error {
	var school string
	if err := tx.QueryRowContext(ctx, `SELECT g.role, coalesce(c.name, o.name), coalesce(s.name, '')
		FROM cohort_roles g LEFT JOIN cohorts c ON c.id = g.cohort_id LEFT JOIN organisations o ON o.id = g.organisation_id
		LEFT JOIN schools s ON s.id = g.school_id WHERE g.id = $1`, id).Scan(&m.role, &m.what, &school); err != nil {
		return err
	}
	if school != "" {
		m.what += " (" + school + ")"
	}
	return nil
}

// mailRole sends m after the request has answered: a notice to an account with a password, else the link to set one.
// It is not counted against the emails an address may be sent, as only the Admin causes it and a stranger could have
// used those up.
func (a *App) mailRole(r *http.Request, m *roleMail) error {
	lang, err := a.recipientLanguage(r, m.language)
	if err != nil {
		return err
	}
	role := text.T(lang, "roles."+m.role)
	message := mailer.Message{To: m.to, Subject: text.T(lang, "email.role.subject"),
		Body: text.T(lang, "email.role.body", role, m.what, a.publicBaseURL+"/my-cohorts")}
	if !m.verified {
		message.Subject = text.T(lang, "email.invite.subject")
		message.Body = text.T(lang, "email.invite.body", role, m.what, a.publicBaseURL+"/reset-password?token="+m.token, a.publicBaseURL+"/forgot-password")
	}
	a.mailLater(r, "send role email", func(ctx context.Context) error { return a.mailer.Send(ctx, message) })
	return nil
}

// grantPage is where the Admin's page of a grant's Cohort or Organisation is.
func grantPage(rec roleRecord) string {
	if rec.CohortID != 0 {
		return "/admin/cohorts/" + strconv.FormatInt(rec.CohortID, 10)
	}
	return "/admin/organisations/" + strconv.FormatInt(rec.OrganisationID, 10) + "/edit"
}

const roleColumns = `g.learner_id, g.role, coalesce(g.cohort_id, 0), coalesce(g.school_id, 0), coalesce(g.organisation_id, 0)`

// grantFor loads the grant named by the {id} path value, with its holder's name. When there is none it writes the Not
// found page and returns false.
func (a *App) grantFor(w http.ResponseWriter, r *http.Request) (id int64, rec roleRecord, name string, ok bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err == nil {
		err = a.db.QueryRowContext(r.Context(), `SELECT `+roleColumns+`, l.name FROM cohort_roles g JOIN learners l ON l.id = g.learner_id WHERE g.id = $1`, id).
			Scan(&rec.LearnerID, &rec.Role, &rec.CohortID, &rec.SchoolID, &rec.OrganisationID, &name)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			a.serverError(w, r, err)
			return 0, rec, "", false
		}
	}
	if err != nil {
		a.adminNotFound(w, r, "invite.not-found.title", "invite.not-found")
		return 0, rec, "", false
	}
	return id, rec, name, true
}

// confirmRemoveGrant asks the Admin to confirm removing a role.
func (a *App) confirmRemoveGrant(w http.ResponseWriter, r *http.Request) {
	id, rec, name, ok := a.grantFor(w, r)
	if !ok {
		return
	}
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	side := "cohorts"
	if rec.CohortID == 0 {
		side = "organisations"
	}
	a.confirm(w, r, http.StatusOK, confirmation{Side: side, Heading: "invite.remove", Question: "invite.remove-ask",
		Cancel: grantPage(rec), Action: "/admin/grants/" + strconv.FormatInt(id, 10) + "/remove"}, text.T(lang, "roles."+rec.Role), name)
}

// removeGrant takes a role away, once its confirmation page is posted. The account stays.
func (a *App) removeGrant(w http.ResponseWriter, r *http.Request) {
	id, rec, _, ok := a.grantFor(w, r)
	if !ok || unconfirmed(w, r) {
		return
	}
	err := a.changing(r, func(tx *sql.Tx, actor int64) error {
		var before roleRecord
		if err := tx.QueryRowContext(r.Context(), `DELETE FROM cohort_roles g WHERE g.id = $1 RETURNING `+roleColumns, id).
			Scan(&before.LearnerID, &before.Role, &before.CohortID, &before.SchoolID, &before.OrganisationID); err != nil {
			return err
		}
		return recordChange(r.Context(), tx, actor, actionDelete, kindCohortRole, id, before, nil)
	})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		a.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, grantPage(rec), http.StatusSeeOther)
}

// sendGrantLink mails a new link to set a password to someone with a role who has none yet; for anyone else it does
// nothing.
func (a *App) sendGrantLink(w http.ResponseWriter, r *http.Request) {
	id, rec, _, ok := a.grantFor(w, r)
	if !ok {
		return
	}
	unknownHash, err := unknownPasswordHash()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	m := &roleMail{learnerID: rec.LearnerID}
	err = a.changing(r, func(tx *sql.Tx, _ int64) error {
		if err := tx.QueryRowContext(r.Context(), `SELECT email, coalesce(language, '') FROM learners WHERE id = $1 AND verified_at IS NULL FOR UPDATE`, m.learnerID).
			Scan(&m.to, &m.language); err != nil {
			return err
		}
		if err := a.readRole(r.Context(), tx, id, m); err != nil {
			return err
		}
		m.token, err = passwordSetupLink(r.Context(), tx, m.learnerID, unknownHash)
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		http.Redirect(w, r, grantPage(rec), http.StatusSeeOther)
		return
	}
	if err == nil {
		err = a.mailRole(r, m)
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, grantPage(rec)+"?sent=1", http.StatusSeeOther)
}
