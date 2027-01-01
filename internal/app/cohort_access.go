package app

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// The tracks a Cohort follows, and the roles an Account holder may be given (ADR 0036). Their words are the catalog
// keys "cohorts.track.<code>" and "roles.<code>".
const (
	trackAcademy = "academy"
	trackADAM6M  = "adam6m"

	roleTrainer           = "trainer"
	roleMonitoringTeacher = "monitoring_teacher"
	roleOrganisationRep   = "organisation_rep"
)

var tracks = []string{trackAcademy, trackADAM6M}

// trackRole is the role that is given on a Cohort of each track.
var trackRole = map[string]string{trackAcademy: roleTrainer, trackADAM6M: roleMonitoringTeacher}

type cohort struct {
	ID               int64
	Track, Name      string
	StartsOn         time.Time // a date, at midnight UTC as the database gives it
	OrganisationID   int64     // 0 for ADAM 6M
	OrganisationName string
}

// StartDate is the start date as a date input takes it, "" when none is set.
func (c cohort) StartDate() string {
	if c.StartsOn.IsZero() {
		return ""
	}
	return c.StartsOn.Format(time.DateOnly)
}

const cohortColumns = `c.id, c.track, c.name, c.starts_on, coalesce(c.organisation_id, 0), coalesce(o.name, '')`

const cohortDays, phaseDays = 90, 30

// cohortDay is the day of the track now falls on, by the date in Malaysia: 1 on startsOn, 0 before it. The phase is 1,
// 2 or 3 on Days 1 to cohortDays, and 0 outside them.
func cohortDay(startsOn, now time.Time) (day, phase int) {
	y, m, d := now.In(malaysia).Date()
	day = max(int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Sub(startsOn)/(24*time.Hour))+1, 0)
	if day >= 1 && day <= cohortDays {
		phase = (day-1)/phaseDays + 1
	}
	return day, phase
}

// progressText says where a Cohort starting on startsOn stands now, in lang.
func (a *App) progressText(lang string, startsOn time.Time) string {
	switch day, phase := cohortDay(startsOn, a.now()); {
	case day == 0:
		return text.T(lang, "cohorts.starts", text.Date(lang, startsOn))
	case phase == 0:
		return text.T(lang, "cohorts.ended")
	default:
		return text.T(lang, "cohorts.day", day, phase)
	}
}

// seenCohort is a Cohort as one Account holder may see it.
type seenCohort struct {
	cohort
	// Whole is every part of the Cohort; else only what belongs to Schools. It says which people, not how much of each:
	// an Organisation representative sees a group's figures, not one person's, so a page with those asks Roles too.
	Whole    bool
	Schools  []school // the Schools they monitor in it; an Admin may have both these and Whole
	Roles    []string // the codes of their own roles that reach it
	Progress string   // filled by the pages
}

// cohortFor is the Cohort as l may see it, and false when there is none or l may see nothing of it, which a page must
// answer alike. Ask again at every request: a removed role stops counting at once.
func (a *App) cohortFor(ctx context.Context, l *learner, id int64) (seenCohort, bool, error) {
	list, err := a.seenCohorts(ctx, l, &id)
	if err != nil || len(list) == 0 {
		return seenCohort{}, false, err
	}
	return list[0], true, nil
}

// ownCohorts are the Cohorts l holds a role on, newest first.
func (a *App) ownCohorts(ctx context.Context, l *learner) ([]seenCohort, error) {
	return a.seenCohorts(ctx, l, nil)
}

// seenCohorts is the one place that decides who sees what of a Cohort. The Admin sees all of every Cohort; a trainer all
// of their own; a monitoring teacher their own School of their own Cohort; an Organisation representative all of their
// Organisation's; anyone else nothing. With no id it lists those l holds a role on, so not every Cohort for the Admin.
func (a *App) seenCohorts(ctx context.Context, l *learner, id *int64) ([]seenCohort, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT `+cohortColumns+`, g.role, coalesce(s.id, 0), coalesce(s.name, ''), coalesce(s.state, '')
		FROM cohorts c
		LEFT JOIN organisations o ON o.id = c.organisation_id
		LEFT JOIN cohort_roles g ON g.learner_id = $1 AND (
			(g.role IN ('trainer', 'monitoring_teacher') AND g.cohort_id = c.id)
			OR (g.role = 'organisation_rep' AND g.organisation_id = c.organisation_id))
		LEFT JOIN schools s ON s.id = g.school_id
		WHERE ($2::bigint IS NULL OR c.id = $2) AND (g.id IS NOT NULL OR ($3 AND $2::bigint IS NOT NULL))
		ORDER BY c.starts_on DESC, lower(c.name), c.id, lower(s.name)`, l.ID, id, l.IsAdmin)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []seenCohort
	for rows.Next() {
		var c seenCohort
		var role sql.NullString
		var s school
		if err := rows.Scan(&c.ID, &c.Track, &c.Name, &c.StartsOn, &c.OrganisationID, &c.OrganisationName, &role, &s.ID, &s.Name, &s.State); err != nil {
			return nil, err
		}
		if len(list) == 0 || list[len(list)-1].ID != c.ID {
			c.Whole = l.IsAdmin
			list = append(list, c)
		}
		seen := &list[len(list)-1]
		if !role.Valid {
			continue
		}
		if !slices.Contains(seen.Roles, role.String) {
			seen.Roles = append(seen.Roles, role.String)
		}
		switch role.String {
		case roleTrainer, roleOrganisationRep:
			seen.Whole = true
		case roleMonitoringTeacher:
			seen.Schools = append(seen.Schools, s)
		}
	}
	return list, rows.Err()
}

type myCohortsPage struct {
	pageBase
	Cohorts []seenCohort
	Cohort  seenCohort // the one /my-cohorts/{id} shows
}

// myCohorts lists the Cohorts the logged-in Account holder has a role on.
func (a *App) myCohorts(w http.ResponseWriter, r *http.Request) {
	l, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	list, err := a.ownCohorts(r.Context(), l)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	for i := range list {
		list[i].Progress = a.progressText(lang, list[i].StartsOn)
	}
	a.render(w, r, http.StatusOK, "my_cohorts", &myCohortsPage{Cohorts: list})
}

// myCohort shows one Cohort to who may see it. Anyone else gets what a missing one gets.
func (a *App) myCohort(w http.ResponseWriter, r *http.Request) {
	l, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		a.notFound(w, r)
		return
	}
	c, ok, err := a.cohortFor(r.Context(), l, id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if !ok {
		a.notFound(w, r)
		return
	}
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	c.Progress = a.progressText(lang, c.StartsOn)
	if v := (pupilViewer{l, c}); v.mayReachPupils() {
		w.Header().Set("Cache-Control", "no-store")
		a.pupilList(w, r, v)
		return
	}
	a.render(w, r, http.StatusOK, "my_cohort", &myCohortsPage{Cohort: c})
}
