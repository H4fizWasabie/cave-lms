package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// The actions and kinds of entry in the Change history; their words are the catalog keys "changes.action.<code>" and
// "changes.kind.<code>".
const (
	actionCreate = "create"
	actionUpdate = "update"
	actionDelete = "delete"

	kindCohort     = "cohort"
	kindSchool     = "school"
	kindCohortRole = "cohort_role"
	// The lines of a pupil kind have the pupil's id as entity_id, and are emptied when the pupil is erased (ADR 0037).
	kindPupil       = "pupil"
	kindPupilDay    = "pupil_day"
	kindPupilReport = "pupil_report"
)

var pupilKinds = []string{kindPupil, kindPupilDay, kindPupilReport}

var historyKinds = append([]string{kindCohort, kindSchool, kindCohortRole}, pupilKinds...)

// The records are what the Change history keeps of a row: ids and codes, never a person's name or email, and of a pupil
// never the name or class.
type (
	pupilRecord struct {
		CohortID     int64  `json:"cohort_id"`
		SchoolID     int64  `json:"school_id"`
		ConsentOn    string `json:"consent_on"`
		ConsentForm  string `json:"consent_form"`
		Research     bool   `json:"consent_research"`
		FromDay      int    `json:"from_day"`
		LeftDay      int    `json:"left_day,omitempty"`
		NameChanged  bool   `json:"name_changed,omitempty"`
		ClassChanged bool   `json:"class_changed,omitempty"`
	}
	dayRecord struct {
		Day  int    `json:"day"`
		Mark string `json:"mark"`
	}
	withdrawalRecord struct {
		WithdrawnOn string `json:"withdrawn_on"`
	}
	cohortRecord struct {
		Track          string `json:"track"`
		Name           string `json:"name"`
		StartsOn       string `json:"starts_on"`
		OrganisationID int64  `json:"organisation_id,omitempty"`
	}
	schoolRecord struct {
		Name  string `json:"name"`
		State string `json:"state"`
	}
	roleRecord struct {
		LearnerID      int64  `json:"learner_id"`
		Role           string `json:"role"`
		CohortID       int64  `json:"cohort_id,omitempty"`
		SchoolID       int64  `json:"school_id,omitempty"`
		OrganisationID int64  `json:"organisation_id,omitempty"`
	}
)

// recordChange writes a line of the Change history in tx, the transaction of the write it records, so neither is saved
// without the other. before is nil for a create and after for a delete. An update that changes nothing records nothing.
func recordChange(ctx context.Context, tx *sql.Tx, actorID int64, action, entity string, entityID int64, before, after any) error {
	var values [2]sql.NullString
	for i, v := range []any{before, after} {
		if v == nil {
			continue
		}
		data, err := json.Marshal(v)
		if err != nil {
			return err
		}
		values[i] = sql.NullString{String: string(data), Valid: true}
	}
	if action == actionUpdate && values[0] == values[1] {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO change_history (actor_id, action, entity, entity_id, before, after)
		VALUES ($1, $2, $3, $4, $5, $6)`, actorID, action, entity, entityID, values[0], values[1])
	return err
}

// changing runs write in a transaction, with the Account ID of who is making the change, for recordChange.
func (a *App) changing(r *http.Request, write func(tx *sql.Tx, actor int64) error) error {
	l, err := a.currentLearner(r)
	if err != nil {
		return err
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := write(tx, l.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// changeHistoryPage is how many lines /admin/changes shows at a time.
const changeHistoryPage = 100

type changeValue struct{ Label, Value string }

type changeLine struct {
	At            time.Time
	Who, What     string
	Before, After []changeValue
}

type changesPage struct {
	pageBase
	Lines        []changeLine
	Kinds        []string
	Kind         string // the kind shown, "" for all
	Newer, Older int    // the pages before and after, or 0
}

// adminChanges lists the Change history newest first, changeHistoryPage lines a page; ?kind shows one kind only.
func (a *App) adminChanges(w http.ResponseWriter, r *http.Request) {
	v := &changesPage{Kinds: historyKinds}
	if k := r.URL.Query().Get("kind"); slices.Contains(historyKinds, k) {
		v.Kind = k
	}
	page := 1
	if n, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && n > 1 && n <= 1_000_000 {
		page = n
	}
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if v.Lines, err = a.changeLines(r.Context(), lang, v.Kind, (page-1)*changeHistoryPage); err != nil {
		a.serverError(w, r, err)
		return
	}
	if len(v.Lines) > changeHistoryPage {
		v.Lines, v.Older = v.Lines[:changeHistoryPage], page+1
	}
	v.Newer = page - 1
	a.render(w, r, http.StatusOK, "admin_changes", v)
}

// historyEntry is a line as stored. The records of every kind decode into the one struct.
type historyEntry struct {
	at             time.Time
	actor, id      int64
	action, entity string
	before, after  map[string]any
}

// changeFields are the fields a record of each kind shows, in order.
var changeFields = map[string][]string{
	kindCohort:     {"name", "track", "starts_on", "organisation_id"},
	kindSchool:     {"name", "state"},
	kindCohortRole: {"learner_id", "role", "cohort_id", "school_id", "organisation_id"},
	kindPupil: {"cohort_id", "school_id", "consent_on", "consent_form", "consent_research", "from_day", "left_day",
		"name_changed", "class_changed", "withdrawn_on"},
	kindPupilDay: {"day", "mark"},
	kindPupilReport: {"number", "submitted", "observed_from", "assessed_on", "note", "action", "summary",
		"achievements", "improvements", "suggestions"}, // and each indicator's, by indicatorFields
}

// changeLines reads one page of the history, and one line more when there is a next, in words: names are the present
// ones, looked up by id.
func (a *App) changeLines(ctx context.Context, lang, kind string, offset int) ([]changeLine, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT at, actor_id, action, entity, entity_id, before, after FROM change_history
		WHERE $1 = '' OR entity = $1 ORDER BY id DESC LIMIT $2 OFFSET $3`, kind, changeHistoryPage+1, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []historyEntry
	var people []int64
	for rows.Next() {
		var e historyEntry
		var before, after []byte
		if err := rows.Scan(&e.at, &e.actor, &e.action, &e.entity, &e.id, &before, &after); err != nil {
			return nil, err
		}
		for _, side := range []struct {
			data []byte
			into *map[string]any
		}{{before, &e.before}, {after, &e.after}} {
			if side.data == nil {
				continue
			}
			if err := json.Unmarshal(side.data, side.into); err != nil {
				return nil, err
			}
			if id, ok := (*side.into)["learner_id"].(float64); ok {
				people = append(people, int64(id))
			}
		}
		people = append(people, e.actor)
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	names, err := a.historyNames(ctx, people)
	if err != nil {
		return nil, err
	}
	// name is the present name of the thing of this kind with this id.
	name := func(kind string, id int64) string {
		if n, ok := names[kind+" "+strconv.FormatInt(id, 10)]; ok {
			return n
		}
		if kind == "learner" && id == 0 { // what the trigger of migration 00186 writes
			return text.T(lang, "changes.with-account")
		}
		if kind == "learner" {
			return text.T(lang, "changes.no-account")
		}
		return text.T(lang, "changes.deleted")
	}
	words := func(field string, value any) string {
		s, _ := value.(string)
		n, _ := value.(float64)
		switch field {
		case "track":
			return text.T(lang, "cohorts.track."+s)
		case "role":
			return text.T(lang, "roles."+s)
		case "state":
			if st, ok := stateByKey(s); ok {
				return st.Name
			}
		case "starts_on", "consent_on", "withdrawn_on", "observed_from", "assessed_on":
			if d, err := time.Parse(time.DateOnly, s); err == nil {
				return text.Date(lang, d)
			}
		case "learner_id":
			return name("learner", int64(n))
		case "cohort_id":
			return name(kindCohort, int64(n))
		case "school_id":
			return name(kindSchool, int64(n))
		case "organisation_id":
			return name("organisation", int64(n))
		case "mark":
			return text.T(lang, "days.mark."+s)
		case "number":
			if n == 0 {
				return text.T(lang, "pupils.card.baseline")
			}
			if s := scheduledReport(int(n)); s.Week != 0 { // which Pupil workbook's week
				return text.T(lang, "changes.report-week", s.Book, s.Week)
			}
			return reportName(lang, scheduledReport(int(n)))
		}
		switch v := value.(type) {
		case bool:
			if v {
				return text.T(lang, "changes.yes")
			}
			return text.T(lang, "changes.no")
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		}
		return s
	}
	lines := make([]changeLine, len(entries))
	for i, e := range entries {
		l := changeLine{At: e.at, Who: name("learner", e.actor), What: text.T(lang, "changes.action."+e.action) + ": " + text.T(lang, "changes.kind."+e.entity)}
		switch {
		case slices.Contains(pupilKinds, e.entity) && e.id == 0: // emptied, or saying that a pupil was erased
			l.What += " (" + text.T(lang, "changes.erased") + ")"
		case slices.Contains(pupilKinds, e.entity):
			l.What += " “" + pupilCode(e.id) + "”" // by code, never by name
		case e.entity != kindCohortRole:
			l.What += " “" + name(e.entity, e.id) + "”"
		}
		fields := changeFields[e.entity]
		if e.entity == kindPupilReport {
			fields = append(slices.Clone(fields), indicatorFields(e.before, e.after)...)
		}
		for _, field := range fields {
			was, had := e.before[field]
			is, has := e.after[field]
			which := field == "day" || field == "number" // what the line is about is always said
			if e.action == actionUpdate && was == is && !which {
				continue // an update shows only what it changed
			}
			label := text.T(lang, "changes.field."+field)
			if part, id, ok := strings.Cut(field, "_"); ok && (part == "note" || part == "cannot") {
				n, _ := strconv.ParseInt(id, 10, 64)
				label = name("indicator_"+lang, n) + ": " + text.T(lang, "changes.field."+part+"_indicator")
			}
			// A report's record holds only what is filled in, so a side without the field had it empty.
			emptied := e.entity == kindPupilReport && e.action == actionUpdate
			for _, side := range []struct {
				into  *[]changeValue
				value any
				there bool
			}{{&l.Before, was, had}, {&l.After, is, has}} {
				switch {
				case side.there:
					*side.into = append(*side.into, changeValue{label, words(field, side.value)})
				case emptied:
					*side.into = append(*side.into, changeValue{label, text.T(lang, "changes.empty")})
				}
			}
		}
		lines[i] = l
	}
	return lines, nil
}

// historyNames are the present names, keyed "kind id", of the Accounts in people and of every Cohort, School and
// Organisation. A deleted Cohort or School keeps the name its delete line holds.
func (a *App) historyNames(ctx context.Context, people []int64) (map[string]string, error) {
	rows, err := a.db.QueryContext(ctx, `
		SELECT 'learner ' || id, name FROM learners WHERE id = ANY($1)
		UNION ALL SELECT 'cohort ' || id, name FROM cohorts
		UNION ALL SELECT 'school ' || id, name FROM schools
		UNION ALL SELECT 'organisation ' || id, name FROM organisations
		UNION ALL SELECT 'indicator_ms ' || id, name_ms FROM indicators
		UNION ALL SELECT 'indicator_en ' || id, name_en FROM indicators
		UNION ALL SELECT entity || ' ' || entity_id, before->>'name' FROM change_history WHERE action = 'delete' AND entity IN ('cohort', 'school')`, people)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := map[string]string{}
	for rows.Next() {
		var key, name string
		if err := rows.Scan(&key, &name); err != nil {
			return nil, err
		}
		names[key] = name
	}
	return names, rows.Err()
}
