package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/H4fizWasabie/cave-lms/internal/lab"
)

// A CaveHost Deployment lists every sheet of its Spreadsheet (spec #536) and Cave builds its page from the sheets the Learner shows
// (ADR 0031, amended): one section per ticked sheet, each drawn in the Deployment's Theme under the sheet's name. Only the sheet in
// the pasted link starts shown (the first when Cave cannot match it), and a sheet added to the Spreadsheet later is listed unticked
// by the next Sync (addNewCaveHostSheets). A sheet with no confirmed Clean-up shows its preview for the Learner to confirm, and its
// section joins the page then. ponytail: a sheet taken out of the Spreadsheet stays in the list; its section fails its Sync (#542), another
// reads as unreadable if ticked. Prune the list in Sync if that confuses Learners.

// tickCaveHostSheet shows the sheet called by the form's sheet, adding its section to the page: it waits on the Deployment's page
// for its Clean-up to be confirmed, as a sheet shown the first time does. A sheet that is not listed, or is shown already, is left
// as it is.
func (a *App) tickCaveHostSheet(w http.ResponseWriter, r *http.Request) {
	v, ok := a.caveHostViewOf(w, r)
	if !ok {
		return
	}
	if _, err := a.db.ExecContext(r.Context(), `UPDATE cavehost_sheets SET ticked = true WHERE deployment_id = $1 AND name = $2 AND NOT ticked`,
		v.ID, r.PostFormValue("sheet")); err != nil {
		a.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/cavehost/"+v.Name, http.StatusSeeOther)
}

// untickCaveHostSheet hides the sheet called by the form's sheet: its section leaves the page at once, and its rows and Recipe go,
// from the store too, so showing it again asks for its Clean-up afresh.
func (a *App) untickCaveHostSheet(w http.ResponseWriter, r *http.Request) {
	v, ok := a.caveHostViewOf(w, r)
	if !ok {
		return
	}
	var rowsKey, xlsx sql.NullString // the sheet's rows, and the fetched file if no shown sheet waits now
	err := a.inTx(r.Context(), func(tx *sql.Tx) error {
		err := tx.QueryRowContext(r.Context(), `UPDATE cavehost_sheets sh SET ticked = false, reset = false, columns = NULL, settings = NULL,
				rows_key = NULL, config = NULL, confirmed_at = NULL
			FROM (SELECT id, rows_key FROM cavehost_sheets WHERE deployment_id = $1 AND name = $2 AND ticked FOR UPDATE) old
			WHERE sh.id = old.id RETURNING old.rows_key`, v.ID, r.PostFormValue("sheet")).Scan(&rowsKey)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		xlsx, err = dropCaveHostXlsx(r.Context(), tx, v.ID)
		return err
	})
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	for _, key := range []sql.NullString{rowsKey, xlsx} {
		if key.Valid {
			if err := a.store.Delete(context.WithoutCancel(r.Context()), key.String); err != nil {
				a.logError(r, err)
			}
		}
	}
	http.Redirect(w, r, "/cavehost/"+v.Name, http.StatusSeeOther)
}

// buildCaveHostBlocks is the blocks the builder makes for the rows kept at rowsKey with these columns, as stored JSON.
func (a *App) buildCaveHostBlocks(ctx context.Context, rowsKey string, columns []byte) ([]byte, error) {
	var cols []lab.Column
	if err := json.Unmarshal(columns, &cols); err != nil {
		return nil, err
	}
	rows, err := a.store.Get(ctx, rowsKey)
	if err != nil {
		return nil, err
	}
	d, err := lab.PartDataset(rows, cols)
	if err != nil {
		return nil, err
	}
	return json.Marshal(lab.Build(d))
}

// resetCaveHostSheet is Reset columns: the confirmed sheet called by the form's sheet is read afresh. Its last good rows stay online
// and Sync leaves it alone, while its page shows a new Clean-up preview to confirm, which sets its columns, Recipe and section again.
// For a Learner who restructured the sheet on purpose, whose Syncs would fail on the columns they confirmed. Another sheet is left
// as it is.
func (a *App) resetCaveHostSheet(w http.ResponseWriter, r *http.Request) {
	v, ok := a.caveHostViewOf(w, r)
	if !ok {
		return
	}
	if _, err := a.db.ExecContext(r.Context(), `UPDATE cavehost_sheets SET reset = true WHERE deployment_id = $1 AND name = $2 AND ticked AND rows_key IS NOT NULL`,
		v.ID, r.PostFormValue("sheet")); err != nil {
		a.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/cavehost/"+v.Name, http.StatusSeeOther)
}

// dropCaveHostXlsx forgets the fetched Spreadsheet file of the Deployment with this id once no shown sheet waits for its Clean-up to
// be confirmed, whether a first one or after Reset columns, and gives the file's key to delete from the store, if it was kept.
func dropCaveHostXlsx(ctx context.Context, tx *sql.Tx, id int64) (key sql.NullString, err error) {
	err = tx.QueryRowContext(ctx, `UPDATE cavehost_deployments ch SET xlsx_key = NULL
		FROM (SELECT xlsx_key FROM cavehost_deployments WHERE deployment_id = $1 FOR UPDATE) old
		WHERE ch.deployment_id = $1 AND NOT EXISTS (SELECT 1 FROM cavehost_sheets sh WHERE sh.deployment_id = $1 AND sh.ticked AND (sh.rows_key IS NULL OR sh.reset))
		RETURNING old.xlsx_key`, id).Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return key, err
}

// addNewCaveHostSheets lists the sheets of the fetched Spreadsheet data that the Deployment does not list yet, unticked and after
// the others, so no section goes online without the Learner's say.
func (a *App) addNewCaveHostSheets(ctx context.Context, id int64, data []byte) error {
	names, err := a.sheetNamesOf(ctx, data)
	if err != nil {
		return err
	}
	for _, name := range names {
		if _, err := a.db.ExecContext(ctx, `INSERT INTO cavehost_sheets (deployment_id, name, position, ticked)
			SELECT $1, $2, COALESCE(max(position) + 1, 0), false FROM cavehost_sheets WHERE deployment_id = $1
			ON CONFLICT (deployment_id, name) DO NOTHING`, id, name); err != nil {
			return err
		}
	}
	return nil
}
