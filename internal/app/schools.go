package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/H4fizWasabie/cave-lms/internal/takwim"
	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// school is a school taking part in ADAM 6M.
type school struct {
	ID          int64
	Name, State string // State is a key of the takwim states
}

// StateName is the state's name, as the Takwim writes it.
func (s school) StateName() string {
	st, _ := stateByKey(s.State)
	return st.Name
}

type schoolsPage struct {
	pageBase
	Schools []school
}

type schoolFormPage struct {
	pageBase
	School school
	States []takwim.State
}

// schools lists every School by name.
func (a *App) schools(ctx context.Context) ([]school, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT id, name, state FROM schools ORDER BY lower(name), state`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []school
	for rows.Next() {
		var s school
		if err := rows.Scan(&s.ID, &s.Name, &s.State); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

func (a *App) adminSchools(w http.ResponseWriter, r *http.Request) {
	list, err := a.schools(r.Context())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "admin_schools", &schoolsPage{Schools: list})
}

func (a *App) newSchoolForm(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, http.StatusOK, "school_form", &schoolFormPage{States: teacherStates()})
}

func (a *App) editSchoolForm(w http.ResponseWriter, r *http.Request) {
	if s, ok := a.schoolFor(w, r); ok {
		a.render(w, r, http.StatusOK, "school_form", &schoolFormPage{School: s, States: teacherStates()})
	}
}

func (a *App) createSchool(w http.ResponseWriter, r *http.Request) {
	a.saveSchool(w, r, school{})
}

func (a *App) updateSchool(w http.ResponseWriter, r *http.Request) {
	if s, ok := a.schoolFor(w, r); ok {
		a.saveSchool(w, r, s)
	}
}

// saveSchool reads the School form over existing (zero for a new one) and stores it with its line of history.
func (a *App) saveSchool(w http.ResponseWriter, r *http.Request, existing school) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	s := existing
	s.Name, s.State = strings.TrimSpace(r.PostFormValue("name")), r.PostFormValue("state")
	fail := func(status int, key string) {
		a.render(w, r, status, "school_form", &schoolFormPage{pageBase: pageBase{Error: text.T(lang, key)}, School: s, States: teacherStates()})
	}
	if s.Name == "" || utf8.RuneCountInString(s.Name) > 200 || !storable(s.Name) {
		fail(http.StatusUnprocessableEntity, "schools.err.name")
		return
	}
	if _, ok := stateByKey(s.State); !ok {
		fail(http.StatusUnprocessableEntity, "schools.err.state")
		return
	}
	err = a.changing(r, func(tx *sql.Tx, actor int64) error {
		ctx := r.Context()
		if s.ID == 0 {
			if err := tx.QueryRowContext(ctx, `INSERT INTO schools (name, state) VALUES ($1, $2) RETURNING id`, s.Name, s.State).Scan(&s.ID); err != nil {
				return err
			}
			return recordChange(ctx, tx, actor, actionCreate, kindSchool, s.ID, nil, schoolRecord{s.Name, s.State})
		}
		var before schoolRecord
		if err := tx.QueryRowContext(ctx, `SELECT name, state FROM schools WHERE id = $1 FOR UPDATE`, s.ID).Scan(&before.Name, &before.State); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE schools SET name = $2, state = $3 WHERE id = $1`, s.ID, s.Name, s.State); err != nil {
			return err
		}
		return recordChange(ctx, tx, actor, actionUpdate, kindSchool, s.ID, before, schoolRecord{s.Name, s.State})
	})
	if isUniqueViolation(err) {
		s.ID = existing.ID
		fail(http.StatusConflict, "schools.err.taken")
		return
	}
	if errors.Is(err, sql.ErrNoRows) { // deleted while this form was being saved
		a.adminNotFound(w, r, "schools.not-found.title", "schools.not-found")
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/schools", http.StatusSeeOther)
}

// deleteSchoolPage is the confirmation page for deleting s, refused with the catalog key errKey when not "".
func deleteSchoolPage(s school, errKey string) confirmation {
	id := strconv.FormatInt(s.ID, 10)
	return confirmation{pageBase: pageBase{Error: errKey}, Side: "schools", Heading: "schools.delete", Question: "adm.delete-ask",
		Cancel: "/admin/schools/" + id + "/edit", Action: "/admin/schools/" + id + "/delete"}
}

func (a *App) confirmDeleteSchool(w http.ResponseWriter, r *http.Request) {
	if s, ok := a.schoolFor(w, r); ok {
		a.confirm(w, r, http.StatusOK, deleteSchoolPage(s, ""), s.Name)
	}
}

// deleteSchool removes a School nothing refers to, once its confirmation page is posted.
func (a *App) deleteSchool(w http.ResponseWriter, r *http.Request) {
	s, ok := a.schoolFor(w, r)
	if !ok || unconfirmed(w, r) {
		return
	}
	err := a.changing(r, func(tx *sql.Tx, actor int64) error {
		var before schoolRecord
		if err := tx.QueryRowContext(r.Context(), `DELETE FROM schools WHERE id = $1 RETURNING name, state`, s.ID).Scan(&before.Name, &before.State); err != nil {
			return err
		}
		return recordChange(r.Context(), tx, actor, actionDelete, kindSchool, s.ID, before, nil)
	})
	if isForeignKeyError(err) {
		var key string
		if err := a.db.QueryRowContext(r.Context(), `SELECT CASE WHEN EXISTS (SELECT 1 FROM pupils WHERE school_id = $1)
			THEN 'schools.err.pupils' ELSE 'schools.err.in-use' END`, s.ID).Scan(&key); err != nil {
			a.serverError(w, r, err)
			return
		}
		a.confirm(w, r, http.StatusConflict, deleteSchoolPage(s, key), s.Name)
		return
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		a.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/schools", http.StatusSeeOther)
}

// schoolFor loads the School named by the {id} path value. When there is none it writes the Not found page and
// returns false.
func (a *App) schoolFor(w http.ResponseWriter, r *http.Request) (school, bool) {
	var s school
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err == nil {
		err = a.db.QueryRowContext(r.Context(), `SELECT id, name, state FROM schools WHERE id = $1`, id).Scan(&s.ID, &s.Name, &s.State)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			a.serverError(w, r, err)
			return s, false
		}
	}
	if err != nil {
		a.adminNotFound(w, r, "schools.not-found.title", "schools.not-found")
		return s, false
	}
	return s, true
}
