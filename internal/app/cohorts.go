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

// cohortRow is a Cohort as the Admin's list shows it.
type cohortRow struct {
	cohort
	Progress        string
	Schools, People int // Schools with a monitoring teacher in it, and the people with a role on it
}

type cohortsPage struct {
	pageBase
	Cohorts []cohortRow
}

type cohortFormPage struct {
	pageBase
	Cohort        cohort
	Tracks        []string
	Organisations []organisation
	Started       bool // its start date has passed or is today, so changing it moves every phase date
}

type cohortPage struct {
	pageBase
	Cohort   cohort
	Progress string
	People   peopleSection
}

func (a *App) adminCohorts(w http.ResponseWriter, r *http.Request) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	rows, err := a.db.QueryContext(r.Context(), `SELECT `+cohortColumns+`, count(DISTINCT g.school_id), count(DISTINCT g.learner_id)
		FROM cohorts c LEFT JOIN organisations o ON o.id = c.organisation_id LEFT JOIN cohort_roles g ON g.cohort_id = c.id
		GROUP BY c.id, o.name ORDER BY c.starts_on DESC, lower(c.name), c.id`)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	defer rows.Close()
	p := &cohortsPage{}
	for rows.Next() {
		var c cohortRow
		if err := rows.Scan(&c.ID, &c.Track, &c.Name, &c.StartsOn, &c.OrganisationID, &c.OrganisationName, &c.Schools, &c.People); err != nil {
			a.serverError(w, r, err)
			return
		}
		c.Progress = a.progressText(lang, c.StartsOn)
		p.Cohorts = append(p.Cohorts, c)
	}
	if err := rows.Err(); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "admin_cohorts", p)
}

// cohortForm renders the Cohort form for c, with the catalog key errKey when not "".
func (a *App) cohortForm(w http.ResponseWriter, r *http.Request, status int, c cohort, errKey string) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	p := &cohortFormPage{Cohort: c, Tracks: tracks}
	if errKey != "" {
		p.Error = text.T(lang, errKey)
	}
	if p.Organisations, err = a.organisations(r.Context()); err != nil {
		a.serverError(w, r, err)
		return
	}
	if c.ID != 0 {
		var startsOn time.Time
		if err := a.db.QueryRowContext(r.Context(), `SELECT starts_on FROM cohorts WHERE id = $1`, c.ID).Scan(&startsOn); err != nil {
			a.serverError(w, r, err)
			return
		}
		day, _ := cohortDay(startsOn, a.now())
		p.Started = day > 0
	}
	a.render(w, r, status, "cohort_form", p)
}

func (a *App) newCohortForm(w http.ResponseWriter, r *http.Request) {
	a.cohortForm(w, r, http.StatusOK, cohort{Track: trackAcademy}, "")
}

func (a *App) editCohortForm(w http.ResponseWriter, r *http.Request) {
	if c, ok := a.adminCohortFor(w, r); ok {
		a.cohortForm(w, r, http.StatusOK, c, "")
	}
}

func (a *App) createCohort(w http.ResponseWriter, r *http.Request) {
	a.saveCohort(w, r, cohort{})
}

func (a *App) updateCohort(w http.ResponseWriter, r *http.Request) {
	if c, ok := a.adminCohortFor(w, r); ok {
		a.saveCohort(w, r, c)
	}
}

// saveCohort reads the Cohort form over existing (zero for a new one) and stores it with its line of history. The track
// is chosen once, and only an Academy Cohort has an Organisation.
func (a *App) saveCohort(w http.ResponseWriter, r *http.Request, existing cohort) {
	c := existing
	if c.ID == 0 {
		c.Track = r.PostFormValue("track")
	}
	c.Name = strings.TrimSpace(r.PostFormValue("name"))
	c.OrganisationID = 0
	if c.Track == trackAcademy {
		c.OrganisationID, _ = strconv.ParseInt(r.PostFormValue("organisation_id"), 10, 64)
	}
	startsOn, dateErr := time.Parse(time.DateOnly, r.PostFormValue("starts_on"))
	c.StartsOn = startsOn
	fail := func(key string) { a.cohortForm(w, r, http.StatusUnprocessableEntity, c, key) }
	switch {
	case !slices.Contains(tracks, c.Track):
		c.Track = trackAcademy
		fail("cohorts.err.track")
		return
	case c.Name == "" || utf8.RuneCountInString(c.Name) > 200 || !storable(c.Name):
		fail("cohorts.err.name")
		return
	// A year far from now is a typing slip, and the database cannot hold year 0.
	case dateErr != nil || startsOn.Year() < 2000 || startsOn.Year() > 2100:
		fail("cohorts.err.date")
		return
	case c.Track == trackAcademy && c.OrganisationID <= 0:
		fail("cohorts.err.organisation")
		return
	}
	org := sql.NullInt64{Int64: c.OrganisationID, Valid: c.OrganisationID != 0}
	after := cohortRecord{c.Track, c.Name, c.StartDate(), c.OrganisationID}
	err := a.changing(r, func(tx *sql.Tx, actor int64) error {
		ctx := r.Context()
		if c.ID == 0 {
			if err := tx.QueryRowContext(ctx, `INSERT INTO cohorts (track, name, starts_on, organisation_id) VALUES ($1, $2, $3, $4) RETURNING id`,
				c.Track, c.Name, c.StartsOn, org).Scan(&c.ID); err != nil {
				return err
			}
			return recordChange(ctx, tx, actor, actionCreate, kindCohort, c.ID, nil, after)
		}
		before, err := scanCohortRecord(tx.QueryRowContext(ctx, `SELECT track, name, starts_on, coalesce(organisation_id, 0) FROM cohorts WHERE id = $1 FOR UPDATE`, c.ID))
		if err != nil {
			return err
		}
		if before.StartsOn != after.StartsOn {
			if err := startDateFree(ctx, tx, c.ID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE cohorts SET name = $2, starts_on = $3, organisation_id = $4 WHERE id = $1`, c.ID, c.Name, c.StartsOn, org); err != nil {
			return err
		}
		return recordChange(ctx, tx, actor, actionUpdate, kindCohort, c.ID, before, after)
	})
	if isForeignKeyError(err) { // the Organisation is gone
		c.ID = existing.ID
		fail("cohorts.err.organisation")
		return
	}
	if errors.Is(err, sql.ErrNoRows) { // deleted while this form was being saved
		a.adminNotFound(w, r, "cohorts.not-found.title", "cohorts.not-found")
		return
	}
	if errors.Is(err, errStartDateInUse) {
		fail("cohorts.err.locked")
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/cohorts/"+strconv.FormatInt(c.ID, 10), http.StatusSeeOther)
}

var errStartDateInUse = errors.New("the Cohort's pupils have day marks or reports")

// startDateFree returns errStartDateInUse when a pupil of the Cohort has a day mark or a report numbered 1 or more: a
// new start date would move the dates they were written for. The baseline comes before Day 1 and does not count.
// tx already holds the Cohort's row FOR UPDATE, so no pupil can be added; their rows are locked here, which waits for
// whoever is writing a mark or a report and holds off the next one.
func startDateFree(ctx context.Context, tx *sql.Tx, cohortID int64) error {
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM pupils WHERE cohort_id = $1 ORDER BY id FOR UPDATE`, cohortID); err != nil {
		return err
	}
	var used bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pupils p WHERE p.cohort_id = $1 AND (
		EXISTS (SELECT 1 FROM pupil_days d WHERE d.pupil_id = p.id)
		OR EXISTS (SELECT 1 FROM pupil_reports t WHERE t.pupil_id = p.id AND t.number > 0)))`, cohortID).Scan(&used); err != nil {
		return err
	}
	if used {
		return errStartDateInUse
	}
	return nil
}

func scanCohortRecord(row *sql.Row) (cohortRecord, error) {
	var rec cohortRecord
	var startsOn time.Time
	err := row.Scan(&rec.Track, &rec.Name, &startsOn, &rec.OrganisationID)
	rec.StartsOn = startsOn.Format(time.DateOnly)
	return rec, err
}

// adminCohort shows a Cohort, its people and the form to invite one.
func (a *App) adminCohort(w http.ResponseWriter, r *http.Request) {
	if c, ok := a.adminCohortFor(w, r); ok {
		a.renderCohort(w, r, http.StatusOK, c, invitation{}, "")
	}
}

// renderCohort is the Admin's page of c, its invite form filled with typed and shown with the catalog key errKey.
func (a *App) renderCohort(w http.ResponseWriter, r *http.Request, status int, c cohort, typed invitation, errKey string) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	people, err := a.peopleSection(r, lang, `g.cohort_id = $1`, c.ID, typed, errKey)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	people.Action = "/admin/cohorts/" + strconv.FormatInt(c.ID, 10) + "/people"
	people.Roles = []string{trackRole[c.Track]}
	if c.Track == trackADAM6M {
		people.NeedsSchool = true
		if people.Schools, err = a.schools(r.Context()); err != nil {
			a.serverError(w, r, err)
			return
		}
	}
	a.render(w, r, status, "admin_cohort", &cohortPage{Cohort: c, Progress: a.progressText(lang, c.StartsOn), People: people})
}

// deleteCohortPage is the confirmation page for deleting c, refused with the catalog key errKey when not "".
func deleteCohortPage(c cohort, errKey string) confirmation {
	id := strconv.FormatInt(c.ID, 10)
	return confirmation{pageBase: pageBase{Error: errKey}, Side: "cohorts", Heading: "cohorts.delete", Question: "adm.delete-ask",
		Cancel: "/admin/cohorts/" + id, Action: "/admin/cohorts/" + id + "/delete"}
}

func (a *App) confirmDeleteCohort(w http.ResponseWriter, r *http.Request) {
	if c, ok := a.adminCohortFor(w, r); ok {
		a.confirm(w, r, http.StatusOK, deleteCohortPage(c, ""), c.Name)
	}
}

// deleteCohort removes a Cohort nothing refers to, once its confirmation page is posted.
func (a *App) deleteCohort(w http.ResponseWriter, r *http.Request) {
	c, ok := a.adminCohortFor(w, r)
	if !ok || unconfirmed(w, r) {
		return
	}
	err := a.changing(r, func(tx *sql.Tx, actor int64) error {
		before, err := scanCohortRecord(tx.QueryRowContext(r.Context(), `DELETE FROM cohorts WHERE id = $1 RETURNING track, name, starts_on, coalesce(organisation_id, 0)`, c.ID))
		if err != nil {
			return err
		}
		return recordChange(r.Context(), tx, actor, actionDelete, kindCohort, c.ID, before, nil)
	})
	if isForeignKeyError(err) {
		var key string
		if err := a.db.QueryRowContext(r.Context(), `SELECT CASE WHEN EXISTS (SELECT 1 FROM pupils WHERE cohort_id = $1)
			THEN 'cohorts.err.pupils' ELSE 'cohorts.err.in-use' END`, c.ID).Scan(&key); err != nil {
			a.serverError(w, r, err)
			return
		}
		a.confirm(w, r, http.StatusConflict, deleteCohortPage(c, key), c.Name)
		return
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		a.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/cohorts", http.StatusSeeOther)
}

// adminCohortFor loads the Cohort named by the {id} path value for the Admin. When there is none it writes the Not
// found page and returns false.
func (a *App) adminCohortFor(w http.ResponseWriter, r *http.Request) (cohort, bool) {
	var c cohort
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err == nil {
		err = a.cohortByID(r.Context(), id, &c)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			a.serverError(w, r, err)
			return c, false
		}
	}
	if err != nil {
		a.adminNotFound(w, r, "cohorts.not-found.title", "cohorts.not-found")
		return c, false
	}
	return c, true
}

func (a *App) cohortByID(ctx context.Context, id int64, c *cohort) error {
	return a.db.QueryRowContext(ctx, `SELECT `+cohortColumns+` FROM cohorts c LEFT JOIN organisations o ON o.id = c.organisation_id WHERE c.id = $1`, id).
		Scan(&c.ID, &c.Track, &c.Name, &c.StartsOn, &c.OrganisationID, &c.OrganisationName)
}
