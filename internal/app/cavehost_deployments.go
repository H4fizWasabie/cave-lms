package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/lab"
	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// A CaveHost Deployment (spec #536) is a row of deployments with no Dashboard, so it shares the Lab's names, Link keys and
// Username redirect (ADR 0023, ADR 0027), plus its cavehost_deployments row for the Spreadsheet, its cavehost_sheets rows and
// the page Cave builds from its picked sheet. Its data lives in the local Disk store (ADR 0025), under keys that start with caveHostKeyPrefix.
// Ticking sheets is in cavehost_sheets.go, Sync in cavehost_sync.go, and deleting one, by its Learner or 90 days after their last
// period, in cavehost_end.go.
const caveHostKeyPrefix = "cavehost-"

// caveHostAwakeSQL is an SQL condition, true for an awake CaveHost Deployment aliased dep: it is not taken down, and its Learner
// is the Admin or has an active CaveHost Plan period.
const caveHostAwakeSQL = `(dep.taken_down_at IS NULL AND EXISTS (SELECT 1 FROM learners owner WHERE owner.id = dep.learner_id AND
	(owner.is_admin OR EXISTS (SELECT 1 FROM cavehost_plan_periods pp WHERE pp.learner_id = owner.id AND ` + activePeriodSQL + `))))`

// newCaveHostKey is a new key in the Disk store for a file of kind (xlsx or rows) of a CaveHost Deployment.
func newCaveHostKey(kind string) (string, error) {
	token, err := newToken()
	if err != nil {
		return "", err
	}
	return caveHostKeyPrefix + kind + "-" + token[:22], nil
}

// deleteCaveHostPageFiles deletes the uploaded CaveHost pages from the Disk store in dir at start-up (ADR 0031): every file whose key
// starts with caveHostKeyPrefix+"page-". The uploaded-pages table is dropped by a migration that runs first, so the files are found by
// that prefix, not by the table. A file that will not go is logged, and goes at the next start-up.
func (a *App) deleteCaveHostPageFiles(dir string) {
	files, err := filepath.Glob(filepath.Join(dir, caveHostKeyPrefix+"page-*"))
	if err != nil {
		a.logError(nil, err)
	}
	for _, f := range files {
		if err := os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			a.logError(nil, err)
		}
	}
}

// caveHostIDs is the ids a query of deployments returns, one column and no other rows; the rows are read before the first id is
// worked on, so the connection is free for that.
func (a *App) caveHostIDs(ctx context.Context, query string, args ...any) ([]int64, error) {
	rows, err := a.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// caveHostDeployments lists the Learner's CaveHost Deployments, oldest first, with their times in lang.
func (a *App) caveHostDeployments(ctx context.Context, lang string, learnerID int64) ([]deployment, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT `+caveHostColumns+` FROM deployments dep
		JOIN cavehost_deployments ch ON ch.deployment_id = dep.id WHERE dep.learner_id = $1 ORDER BY dep.id`, learnerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []deployment
	for rows.Next() {
		dep, err := a.scanDeployment(lang, rows)
		if err != nil {
			return nil, err
		}
		list = append(list, dep)
	}
	return list, rows.Err()
}

// caveHostHome is /cavehost: the Learner's CaveHost Deployments and the form to link a Spreadsheet.
func (a *App) caveHostHome(w http.ResponseWriter, r *http.Request) {
	a.renderCaveHostHome(w, r, http.StatusOK, &caveHostPage{})
}

// renderCaveHostHome renders p, the form's values and error if it was refused, with the Learner's Deployments.
func (a *App) renderCaveHostHome(w http.ResponseWriter, r *http.Request, status int, p *caveHostPage) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	learner, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if p.Deployments, err = a.caveHostDeployments(r.Context(), lang, learner.ID); err != nil {
		a.serverError(w, r, err)
		return
	}
	p.Prefix = a.pagesBaseURL + "/" + learner.Username + "/"
	a.render(w, r, status, "cavehost", p)
}

// sheetNamesOf is the names of the sheets of the xlsx file data, in order.
func (a *App) sheetNamesOf(ctx context.Context, data []byte) ([]string, error) {
	release, err := a.waitForCleanUp(ctx) // opening a workbook takes as much memory as reading it
	if err != nil {
		return nil, err
	}
	defer release()
	return lab.SheetNames(bytes.NewReader(data))
}

// createCaveHostDeployment links a Spreadsheet: it takes the pasted link and the name picked, and with the Learner's word that
// they may show its data to anyone with the Deployment's link, fetches the Spreadsheet and keeps it with all its sheets, the one
// in the link ticked (the first, when Cave cannot tell which). The Deployment takes its name only once all that works; the Learner then checks how Clean-up reads it, on
// the Deployment's page, and confirms it. Anything refused saves nothing.
func (a *App) createCaveHostDeployment(w http.ResponseWriter, r *http.Request) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	learner, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	link, name := strings.TrimSpace(r.PostFormValue("link")), strings.TrimSpace(r.PostFormValue("name"))
	refuse := func(status int, msg string) {
		a.renderCaveHostHome(w, r, status, &caveHostPage{pageBase: pageBase{Error: msg}, Link: link, Name: name})
	}
	spreadsheet, gid, ok := spreadsheetOf(link)
	if !ok {
		refuse(http.StatusUnprocessableEntity, text.T(lang, "cavehost.err.link"))
		return
	}
	if key := nameError(name); key != "" {
		refuse(http.StatusUnprocessableEntity, text.T(lang, key))
		return
	}
	if r.PostFormValue("right") != "yes" {
		refuse(http.StatusUnprocessableEntity, text.T(lang, "lab.dep.err.right"))
		return
	}
	// ponytail: two links sent at once could both pass and make a 4th; fine at one Learner's pace.
	var have int
	if !learner.IsAdmin {
		if err := a.db.QueryRowContext(r.Context(), `SELECT count(*) FROM deployments dep JOIN cavehost_deployments ch
			ON ch.deployment_id = dep.id WHERE dep.learner_id = $1`, learner.ID).Scan(&have); err != nil {
			a.serverError(w, r, err)
			return
		}
	}
	if have >= maxCaveHostDeployments {
		refuse(http.StatusUnprocessableEntity, text.T(lang, "cavehost.err.cap", maxCaveHostDeployments))
		return
	}
	var taken bool
	if err := a.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM deployments WHERE name = $1)`, name).Scan(&taken); err != nil {
		a.serverError(w, r, err)
		return
	}
	if taken {
		refuse(http.StatusUnprocessableEntity, text.T(lang, "lab.dep.err.name-taken"))
		return
	}

	data, err := a.fetchSpreadsheet(r.Context(), spreadsheet)
	if problem, ok := spreadsheetProblem(err); ok {
		refuse(http.StatusUnprocessableEntity, problem.In(lang))
		return
	}
	if err != nil {
		a.logError(r, err)
		refuse(http.StatusBadGateway, text.T(lang, "cavehost.err.unreachable"))
		return
	}
	sheets, err := a.sheetNamesOf(r.Context(), data)
	var problem lab.Problem
	if errors.As(err, &problem) {
		refuse(http.StatusUnprocessableEntity, problem.In(lang))
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}

	// The sheet in the link starts ticked. The xlsx has no gids, so Google's sheet list names it; any failure leaves the first.
	first := 0
	if gid != "" {
		if name, err := a.sheetNameOfGid(r.Context(), spreadsheet, gid); err == nil {
			if i := slices.Index(sheets, name); i >= 0 {
				first = i
			}
		}
	}

	key, err := newCaveHostKey("xlsx")
	if err == nil {
		err = a.store.Put(r.Context(), key, data)
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	err = a.inTx(r.Context(), func(tx *sql.Tx) error {
		var id int64
		// The row outlives the Learner's use of it, so the unique name is never given to another Deployment.
		if err := tx.QueryRowContext(r.Context(), `INSERT INTO deployments (learner_id, name, link_key) VALUES ($1, $2, $3) RETURNING id`,
			learner.ID, name, newLinkKey()).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO cavehost_deployments (deployment_id, spreadsheet_id, gid, xlsx_key)
			VALUES ($1, $2, $3, $4)`, id, spreadsheet, gid, key); err != nil {
			return err
		}
		for i, sheet := range sheets { // only one sheet starts ticked
			if _, err := tx.ExecContext(r.Context(), `INSERT INTO cavehost_sheets (deployment_id, name, position, ticked) VALUES ($1, $2, $3, $4)`,
				id, sheet, i, i == first); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		_ = a.store.Delete(context.WithoutCancel(r.Context()), key)
	}
	if isUniqueViolation(err) { // another Deployment took the name since it was checked
		refuse(http.StatusUnprocessableEntity, text.T(lang, "lab.dep.err.name-taken"))
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/cavehost/"+name, http.StatusSeeOther)
}

// caveHostSheetView is one sheet of a CaveHost Deployment's Spreadsheet.
type caveHostSheetView struct {
	ID         int64
	Name       string
	Picked     bool // the page is built from it: the one picked sheet
	Confirmed  bool // its first Clean-up is confirmed
	Reset      bool // Reset columns was pressed: its rows stay online until a new Clean-up is confirmed
	Columns    []lab.Column
	SyncFailed bool // the last Sync could not read it
}

// ColumnList is the sheet's confirmed columns, by name.
func (s caveHostSheetView) ColumnList() string { return columnList(s.Columns) }

// caveHostView is a CaveHost Deployment of the Learner asking, with its sheets.
type caveHostView struct {
	deployment
	ID          int64
	Spreadsheet string
	XlsxKey     string // the fetched xlsx, kept while the picked sheet waits for the Learner to confirm it
	Theme       string // the key of the Theme the built page draws in
	Sheets      []caveHostSheetView
	Pending     *caveHostSheetView // the first shown sheet whose Clean-up waits for the Learner to confirm, first or after Reset columns
	Confirmed   bool               // a shown sheet is confirmed, so there is data for the page to read
	Sync        caveHostSync       // the last Sync
}

// caveHostViewOf loads the CaveHost Deployment called {name} that belongs to the Learner asking; when there is none it writes the
// Not found page and returns false.
func (a *App) caveHostViewOf(w http.ResponseWriter, r *http.Request) (*caveHostView, bool) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return nil, false
	}
	learner, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return nil, false
	}
	v := &caveHostView{}
	var reason, changes, failedSheets []byte
	var syncedAt sql.NullTime
	var status sql.NullString
	dep, err := a.scanDeployment(lang, a.db.QueryRowContext(r.Context(), `SELECT dep.id, ch.spreadsheet_id, COALESCE(ch.xlsx_key, ''),
			ch.theme, ch.synced_at, ch.sync_status, ch.sync_reason, ch.sync_changes, ch.sync_failed_sheets, `+caveHostColumns+`
		FROM deployments dep
		JOIN cavehost_deployments ch ON ch.deployment_id = dep.id
		WHERE dep.name = $1 AND dep.learner_id = $2`, r.PathValue("name"), learner.ID),
		&v.ID, &v.Spreadsheet, &v.XlsxKey, &v.Theme, &syncedAt, &status, &reason, &changes, &failedSheets)
	if errors.Is(err, sql.ErrNoRows) {
		a.notFound(w, r)
		return nil, false
	}
	if err == nil {
		err = a.loadCaveHostSheets(r.Context(), v)
	}
	if err == nil {
		v.Sync, err = caveHostSyncOf(lang, syncedAt, status, reason, changes)
	}
	if err == nil {
		var failed []string
		if err = json.Unmarshal(failedSheets, &failed); err == nil {
			for i := range v.Sheets {
				v.Sheets[i].SyncFailed = v.Sync.Failed && slices.Contains(failed, v.Sheets[i].Name)
			}
		}
	}
	if err != nil {
		a.serverError(w, r, err)
		return nil, false
	}
	v.deployment = dep
	return v, true
}

// loadCaveHostSheets fills in the sheets of v, in order, and what follows from them: the first shown sheet waiting to be confirmed,
// and whether any shown sheet is confirmed.
func (a *App) loadCaveHostSheets(ctx context.Context, v *caveHostView) error {
	rows, err := a.db.QueryContext(ctx, `SELECT id, name, ticked, rows_key IS NOT NULL, reset, COALESCE(columns, '[]'::jsonb) FROM cavehost_sheets
		WHERE deployment_id = $1 ORDER BY position, id`, v.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var sh caveHostSheetView
		var columns []byte
		if err := rows.Scan(&sh.ID, &sh.Name, &sh.Picked, &sh.Confirmed, &sh.Reset, &columns); err != nil {
			return err
		}
		if err := json.Unmarshal(columns, &sh.Columns); err != nil {
			return err
		}
		v.Sheets = append(v.Sheets, sh)
	}
	for i, sh := range v.Sheets {
		v.Confirmed = v.Confirmed || sh.Picked && sh.Confirmed
		if sh.Picked && (!sh.Confirmed || sh.Reset) && v.Pending == nil {
			v.Pending = &v.Sheets[i]
		}
	}
	return rows.Err()
}

// caveHostDeploymentPage is a CaveHost Deployment's page: the preview of the Clean-up of the sheet waiting to be confirmed, the list
// of its sheets to pick from, then its link and the Preview of the page Cave built. Reading again with a header row or two-row
// header is a GET with the choices in the query.
type caveHostDeploymentPage struct {
	pageBase
	*caveHostView
	Preview *lab.CleanUp // the Clean-up of the sheet waiting to be confirmed
	Rows    [][]string   // the first of its cleaned rows
	Header  int          // the header row the Learner typed; 0 lets Cave find it
	TwoRow  bool
	Themes  []lab.Theme // the Themes the built page may draw in, for the Preview's picker
	Phone   bool        // the Preview at phone width
}

// ColumnList is the columns of the sheet waiting to be confirmed, as the preview reads them.
func (p *caveHostDeploymentPage) ColumnList() string { return columnList(p.Preview.Dataset.Columns) }

// caveHostSettings is how Clean-up reads the sheet called sheet: alone, with the header choices on the form.
func caveHostSettings(r *http.Request, sheet string) lab.Settings {
	header, _ := strconv.Atoi(r.FormValue("header"))
	return lab.Settings{Sheet: sheet, Alone: true, HeaderRow: max(header, 0), TwoRowHeader: r.FormValue("two-row") == "on"}
}

// spreadsheetProblem is the Problem for the Learner to read when fetchSpreadsheet failed with err because of the Spreadsheet
// (closed or too big); ok is false for Google or the network failing, which they cannot fix.
func spreadsheetProblem(err error) (problem lab.Problem, ok bool) {
	switch {
	case errors.Is(err, errSpreadsheetClosed):
		return lab.Problem{Key: "cavehost.err.closed"}, true
	case errors.Is(err, errSpreadsheetTooBig):
		return lab.Problem{Key: "cavehost.err.too-big"}, true
	}
	return lab.Problem{}, false
}

// caveHostXlsx is the Spreadsheet's file for a preview: the one kept while the picked sheet waits, else fetched now and kept until
// no sheet waits (dropCaveHostXlsx), so a page refresh does not fetch again. Read again (a page view with a header choice
// on the request) fetches afresh and keeps that file in place of the old one, so the Spreadsheet's edits show and a confirm reads
// the file last previewed. Google failing is a Problem for the Learner to read, as it is when linking.
func (a *App) caveHostXlsx(r *http.Request, v *caveHostView) ([]byte, error) {
	fresh := r.Method == http.MethodGet && r.URL.Query().Has("header")
	if v.XlsxKey != "" && !fresh {
		return a.store.Get(r.Context(), v.XlsxKey)
	}
	data, err := a.fetchSpreadsheet(r.Context(), v.Spreadsheet)
	if problem, ok := spreadsheetProblem(err); ok {
		return nil, problem
	}
	if err != nil {
		a.logError(r, err)
		return nil, lab.Problem{Key: "cavehost.err.unreachable"}
	}
	if err := a.keepCaveHostXlsx(r.Context(), v, data, fresh); err != nil { // not kept, so the next view fetches again
		a.logError(r, err)
	}
	return data, nil
}

// keepCaveHostXlsx puts the fetched file data in the Disk store and names it on the Deployment, in place of the file it kept before
// if replace, else unless another view kept its file first.
func (a *App) keepCaveHostXlsx(ctx context.Context, v *caveHostView, data []byte, replace bool) error {
	key, err := newCaveHostKey("xlsx")
	if err != nil {
		return err
	}
	if err = a.store.Put(ctx, key, data); err != nil {
		return err
	}
	var old sql.NullString
	err = a.db.QueryRowContext(ctx, `UPDATE cavehost_deployments ch SET xlsx_key = $2
		FROM (SELECT xlsx_key FROM cavehost_deployments WHERE deployment_id = $1 FOR UPDATE) old
		WHERE ch.deployment_id = $1 AND ($3 OR old.xlsx_key IS NULL) RETURNING old.xlsx_key`, v.ID, key, replace).Scan(&old)
	if err != nil {
		_ = a.store.Delete(context.WithoutCancel(ctx), key)
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return err
	}
	if old.Valid {
		_ = a.store.Delete(context.WithoutCancel(ctx), old.String)
	}
	v.XlsxKey = key
	return nil
}

// partDay is the Part date of a sheet's rows: the date the sheet names, else the day of this read.
func (a *App) partDay(named string) string {
	if named != "" {
		return named
	}
	return a.now().In(malaysia).Format(time.DateOnly)
}

// caveHostPreview reads the sheet waiting to be confirmed from the Spreadsheet, as settings say.
func (a *App) caveHostPreview(r *http.Request, v *caveHostView, settings lab.Settings) (*lab.CleanUp, error) {
	data, err := a.caveHostXlsx(r, v)
	if err != nil {
		return nil, err
	}
	res, err := a.clean(r, bytes.NewReader(data), settings)
	if err == nil && !strings.EqualFold(res.PickedSheet, settings.Sheet) { // Clean-up could not read the sheet and read another instead
		for _, sh := range res.Sheets { // say why, not to pick a header row that cannot help
			if p, ok := sh.Problem.(lab.Problem); ok && sh.Name == settings.Sheet {
				return nil, lab.Problem{Key: "lab.err.on-sheet", Args: []any{sh.Name, p}}
			}
		}
		return nil, lab.Problem{Key: "cavehost.err.sheet", Args: []any{settings.Sheet}}
	}
	return res, err
}

// renderCaveHostDeployment renders the page of v with msg, if any, as its error. An unconfirmed sheet shows its preview, read
// with the header choices on the request; a Clean-up Problem is the error too.
func (a *App) renderCaveHostDeployment(w http.ResponseWriter, r *http.Request, status int, v *caveHostView, msg string) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	p := &caveHostDeploymentPage{pageBase: pageBase{Error: msg}, caveHostView: v, Themes: lab.Themes,
		Phone: r.URL.Query().Has("phone")}
	if v.Pending != nil {
		settings := caveHostSettings(r, v.Pending.Name)
		p.Header, p.TwoRow = settings.HeaderRow, settings.TwoRowHeader
		res, err := a.caveHostPreview(r, v, settings)
		var problem lab.Problem
		switch {
		case errors.As(err, &problem):
			p.Error = problem.In(lang)
			if r.Method == http.MethodPost {
				status = http.StatusUnprocessableEntity
			}
		case err != nil:
			a.serverError(w, r, err)
			return
		default:
			p.Preview, p.Rows = res, previewCells(res.Dataset)
		}
	}
	a.render(w, r, status, "cavehost_deployment", p)
}

func (a *App) caveHostDeploymentPage(w http.ResponseWriter, r *http.Request) {
	if v, ok := a.caveHostViewOf(w, r); ok {
		a.renderCaveHostDeployment(w, r, http.StatusOK, v, "")
	}
}

// confirmCaveHostSheet makes the Clean-up of the sheet waiting to be confirmed, read as the form's header choices say, the sheet's
// columns and Recipe, and keeps its rows as the last good ones. Later Syncs read the sheet with that Recipe. A form for another sheet
// than the one waiting, as when another was picked meanwhile, confirms nothing.
func (a *App) confirmCaveHostSheet(w http.ResponseWriter, r *http.Request) {
	v, ok := a.caveHostViewOf(w, r)
	if !ok {
		return
	}
	if v.Pending == nil || r.PostFormValue("sheet") != "" && r.PostFormValue("sheet") != v.Pending.Name {
		http.Redirect(w, r, "/cavehost/"+v.Name, http.StatusSeeOther)
		return
	}
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	settings := caveHostSettings(r, v.Pending.Name)
	res, err := a.caveHostPreview(r, v, settings)
	var problem lab.Problem
	if errors.As(err, &problem) {
		a.renderCaveHostDeployment(w, r, http.StatusUnprocessableEntity, v, problem.In(lang))
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	rows, err := lab.PartRows(res.Dataset, a.partDay(res.PartDate))
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	settings.Recipe = &lab.Recipe{Sheet: res.PickedSheet, HeaderRow: res.HeaderRow, HeaderTyped: settings.HeaderRow > 0,
		MonthColumns: append([]string{}, res.MonthColumns...)}
	saved, err := json.Marshal(settings)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	columns, err := json.Marshal(res.Dataset.Columns)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	key, err := newCaveHostKey("rows")
	if err == nil {
		err = a.store.Put(r.Context(), key, rows)
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	// Its section's blocks: built at its first confirm, and again after Reset columns.
	config, err := json.Marshal(lab.Build(res.Dataset))
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	confirmed := false
	var replaced, xlsx sql.NullString // the rows of a sheet after Reset columns, which these replace; the fetched file, if nothing waits now
	err = a.inTx(r.Context(), func(tx *sql.Tx) error {
		// Two confirms at once: the first sets the rows, the second finds them set and changes nothing.
		err := tx.QueryRowContext(r.Context(), `UPDATE cavehost_sheets sh SET columns = $2, settings = $3, rows_key = $4, config = $5,
				reset = false, confirmed_at = COALESCE(sh.confirmed_at, now())
			FROM (SELECT id, rows_key FROM cavehost_sheets WHERE id = $1 AND ticked AND (rows_key IS NULL OR reset) FOR UPDATE) old
			WHERE sh.id = old.id RETURNING old.rows_key`, v.Pending.ID, columns, saved, key, config).Scan(&replaced)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		confirmed = true
		xlsx, err = dropCaveHostXlsx(r.Context(), tx, v.ID)
		return err
	})
	if err != nil || !confirmed {
		_ = a.store.Delete(context.WithoutCancel(r.Context()), key)
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if confirmed && replaced.Valid {
		_ = a.store.Delete(context.WithoutCancel(r.Context()), replaced.String)
	}
	if confirmed && xlsx.Valid {
		_ = a.store.Delete(context.WithoutCancel(r.Context()), xlsx.String)
	}
	http.Redirect(w, r, "/cavehost/"+v.Name, http.StatusSeeOther)
}

// builtCaveHostPage is the page Cave builds for the CaveHost Deployment with this id, called name: one section per shown sheet that
// has rows, in sheet order, each drawn in the Deployment's Theme under the sheet's name. A section's blocks are the ones stored on
// its sheet, built now from the sheet's last good rows when it has none (a sheet shown before Cave built sections, or one from
// before them). It is nil while no shown sheet has rows.
func (a *App) builtCaveHostPage(ctx context.Context, id int64, name string) ([]byte, error) {
	var theme string
	if err := a.db.QueryRowContext(ctx, `SELECT theme FROM cavehost_deployments WHERE deployment_id = $1`, id).Scan(&theme); err != nil {
		return nil, err
	}
	rows, err := a.db.QueryContext(ctx, `SELECT id, name, columns, config, rows_key FROM cavehost_sheets
		WHERE deployment_id = $1 AND ticked AND rows_key IS NOT NULL ORDER BY position, id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sections []lab.Section
	for rows.Next() {
		var sheetID int64
		var title, rowsKey string
		var columns, config []byte
		if err := rows.Scan(&sheetID, &title, &columns, &config, &rowsKey); err != nil {
			return nil, err
		}
		var cols []lab.Column
		if err := json.Unmarshal(columns, &cols); err != nil {
			return nil, err
		}
		cfg := &lab.Config{}
		if config == nil { // blocks built on first need
			if config, err = a.buildCaveHostBlocks(ctx, rowsKey, columns); err != nil {
				return nil, err
			}
			// A Sync or another request may have built them first: theirs stays.
			if _, err := a.db.ExecContext(ctx, `UPDATE cavehost_sheets SET config = $2 WHERE id = $1 AND config IS NULL`, sheetID, config); err != nil {
				return nil, err
			}
		}
		if err := json.Unmarshal(config, cfg); err != nil {
			return nil, err
		}
		sections = append(sections, lab.Section{Title: title, Config: cfg, Columns: cols,
			DataURL: "sections/" + strconv.FormatInt(sheetID, 10) + ".json"})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(sections) == 0 {
		return nil, nil
	}
	return lab.SectionsPage(name, theme, sections)
}

// serveCaveHost serves the file of a CaveHost Deployment named name, with this Link key, at its link on the Deployments host: the
// built page at the link, its chart script at charts.js, each section's rows at sections/<sheet id>.json and the first section's at
// data.json. served is false when no CaveHost Deployment has that name and key. An asleep or taken down Deployment shows the inactive page, as a Lab one does.
func (a *App) serveCaveHost(w http.ResponseWriter, r *http.Request, name, linkKey, file string) (served bool, err error) {
	var id int64
	var awake, takenDown bool
	err = a.db.QueryRowContext(r.Context(), `SELECT dep.id, `+caveHostAwakeSQL+`, dep.taken_down_at IS NOT NULL
		FROM deployments dep JOIN cavehost_deployments ch ON ch.deployment_id = dep.id
		WHERE dep.name = $1 AND COALESCE(dep.link_key, '') = $2`, name, linkKey).Scan(&id, &awake, &takenDown)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	switch {
	case takenDown:
		a.pagesMessage(w, r, http.StatusOK, "cavehost.sleeping.title", "lab.dep.sleeping-taken")
		return true, nil
	case !awake:
		a.pagesMessage(w, r, http.StatusOK, "cavehost.sleeping.title", "cavehost.sleeping")
		return true, nil
	}
	var key string
	switch file {
	case "charts.js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(lab.ChartScript)
		return true, nil
	case "index.html":
		page, err := a.builtCaveHostPage(r.Context(), id, name)
		if err != nil {
			return true, err
		}
		if page == nil { // no sheet confirmed yet
			a.notFound(w, r)
			return true, nil
		}
		w.Header().Set("Content-Security-Policy", a.deploymentCSP())
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
		return true, nil
	case "data.json", "sections":
		key, err = caveHostRowsFile(r.Context(), a.db, id, file, r.PathValue("key"))
	default:
		err = sql.ErrNoRows
	}
	if errors.Is(err, sql.ErrNoRows) {
		w.Header().Set("Access-Control-Allow-Origin", "*") // a sandboxed page's origin is null: without this it sees a network error, not "not picked"
		a.notFound(w, r)
		return true, nil
	}
	if err != nil {
		return true, err
	}
	data, err := a.store.Get(r.Context(), key)
	if err != nil {
		return true, err
	}
	// Any origin may read them, as a sandboxed page's origin is null; five minutes' cache, so sleep and Takedown take effect soon.
	w.Header().Set("Access-Control-Allow-Origin", "*")
	writeCaveHostData(w, "public, max-age=300", data)
	return true, nil
}

// caveHostRowsFile is the Disk store key of the rows a page's data address names: for "sections", the section of the sheet whose id
// is key (with or without its .json), and for "data.json", the first shown sheet that has rows, as a page of one section always
// served them. ErrNoRows when there are none.
func caveHostRowsFile(ctx context.Context, db *sql.DB, id int64, file, key string) (string, error) {
	var rowsKey string
	if file != "sections" {
		err := db.QueryRowContext(ctx, `SELECT rows_key FROM cavehost_sheets
			WHERE deployment_id = $1 AND ticked AND rows_key IS NOT NULL ORDER BY position, id LIMIT 1`, id).Scan(&rowsKey)
		return rowsKey, err
	}
	sheetID, err := strconv.ParseInt(strings.TrimSuffix(key, ".json"), 10, 64)
	if err != nil {
		return "", sql.ErrNoRows
	}
	err = db.QueryRowContext(ctx, `SELECT rows_key FROM cavehost_sheets
		WHERE deployment_id = $1 AND id = $2 AND ticked AND rows_key IS NOT NULL`, id, sheetID).Scan(&rowsKey)
	return rowsKey, err
}

// writeCaveHostData writes a sheet's rows as a Lab Dataset's data.json: one JSON array, each row as stored.
func writeCaveHostData(w http.ResponseWriter, cache string, data []byte) {
	w.Header().Set("Cache-Control", cache)
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte("[\n"))
	_, _ = w.Write(data)
	_, _ = w.Write([]byte("\n]\n"))
}
