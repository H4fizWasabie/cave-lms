package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/H4fizWasabie/cave-lms/internal/lab"
)

// A CaveHost Deployment lists every sheet of its Spreadsheet (spec #536) and Cave builds its page from the one the Learner picks
// (ADR 0031): the ticked one, at most one per Deployment, which the database enforces. Only the sheet in the pasted link starts picked
// (the first when Cave cannot match it), and a sheet added to the Spreadsheet later is listed unpicked by the next Sync
// (addNewCaveHostSheets). A picked sheet shows the Clean-up preview of its first read for the Learner to confirm; confirming it builds the page.
// ponytail: a sheet taken out of the Spreadsheet stays in the list; the picked one fails its Sync (#542), another reads as
// unreadable if picked. Prune the list in Sync if that confuses Learners.

// pickCaveHostSheet makes the sheet called by the form's sheet the one the page is built from, in place of the picked one, which
// keeps its Clean-up. A sheet with no confirmed Clean-up then waits on the Deployment's page for it; one with a Clean-up rebuilds the
// page's blocks from its last good rows at once. A sheet that is not listed, or is picked already, is left as it is.
func (a *App) pickCaveHostSheet(w http.ResponseWriter, r *http.Request) {
	v, ok := a.caveHostViewOf(w, r)
	if !ok {
		return
	}
	var id int64
	var columns []byte
	var rowsKey sql.NullString
	err := a.db.QueryRowContext(r.Context(), `SELECT id, columns, rows_key FROM cavehost_sheets WHERE deployment_id = $1 AND name = $2 AND NOT ticked`,
		v.ID, r.PostFormValue("sheet")).Scan(&id, &columns, &rowsKey)
	if errors.Is(err, sql.ErrNoRows) {
		http.Redirect(w, r, "/cavehost/"+v.Name, http.StatusSeeOther)
		return
	}
	var config []byte // the blocks for its confirmed Clean-up's rows; none while it has no Clean-up, the page being built at its confirm
	if err == nil && rowsKey.Valid {
		config, err = a.buildCaveHostBlocks(r.Context(), rowsKey.String, columns)
	}
	var xlsx sql.NullString // the fetched file, if no picked sheet waits now
	if err == nil {
		err = a.inTx(r.Context(), func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(r.Context(), `UPDATE cavehost_sheets SET ticked = false WHERE deployment_id = $1 AND ticked`, v.ID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(r.Context(), `UPDATE cavehost_sheets SET ticked = true WHERE id = $1`, id); err != nil {
				return err
			}
			if config != nil {
				if _, err := tx.ExecContext(r.Context(), `UPDATE cavehost_deployments SET config = $2 WHERE deployment_id = $1`, v.ID, config); err != nil {
					return err
				}
			}
			var err error
			xlsx, err = dropCaveHostXlsx(r.Context(), tx, v.ID)
			return err
		})
	}
	if err != nil && !isUniqueViolation(err) { // two picks at once: the other's stands
		a.serverError(w, r, err)
		return
	}
	if xlsx.Valid {
		if err := a.store.Delete(context.WithoutCancel(r.Context()), xlsx.String); err != nil {
			a.logError(r, err)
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
// and Sync leaves it alone, while its page shows a new Clean-up preview to confirm, which sets its columns and Recipe again. For a
// Learner who restructured the sheet on purpose, whose Syncs would fail on the columns they confirmed. Another sheet is left as it is.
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

// dropCaveHostXlsx forgets the fetched Spreadsheet file of the Deployment with this id once the picked sheet no longer waits for its Clean-up to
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
// the others, so nothing goes online without the Learner's say.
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
