package app

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/H4fizWasabie/cave-lms/internal/lab"
)

// saveCaveHostTheme sets the Theme the built page draws in, and asks for the Preview at the width it was picked at; a Theme Cave
// does not offer is refused.
func (a *App) saveCaveHostTheme(w http.ResponseWriter, r *http.Request) {
	v, ok := a.caveHostViewOf(w, r)
	if !ok {
		return
	}
	theme := r.PostFormValue("theme")
	if _, ok := lab.ThemeByKey(theme); !ok {
		http.Error(w, "unknown theme", http.StatusBadRequest)
		return
	}
	if _, err := a.db.ExecContext(r.Context(), `UPDATE cavehost_deployments SET theme = $2 WHERE deployment_id = $1`, v.ID, theme); err != nil {
		a.serverError(w, r, err)
		return
	}
	to := "/cavehost/" + v.Name
	if r.PostFormValue("phone") != "" {
		to += "?phone"
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// caveHostPreviewFile serves the built page to the Deployment's Preview, same-origin under the preview's policy so its own fetch of
// data.json carries the Learner's session: "index.html" at view/, its chart script at view/charts.js and the picked sheet's rows at
// view/data.json. Only the Learner whose Deployment it is reaches it, as the rest of CaveHost.
func (a *App) caveHostPreviewFile(file string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, ok := a.caveHostViewOf(w, r)
		if !ok {
			return
		}
		switch file {
		case "charts.js":
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			_, _ = w.Write(lab.ChartScript)
			return
		case "index.html":
			page, err := a.builtCaveHostPage(r.Context(), v.ID, v.Name)
			if err != nil {
				a.serverError(w, r, err)
				return
			}
			if page == nil { // no sheet confirmed yet: nothing is built
				a.notFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Security-Policy", previewCSP)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(page)
			return
		}
		var key string
		err := a.db.QueryRowContext(r.Context(), `SELECT rows_key FROM cavehost_sheets
			WHERE deployment_id = $1 AND ticked AND rows_key IS NOT NULL`, v.ID).Scan(&key)
		if errors.Is(err, sql.ErrNoRows) {
			a.notFound(w, r)
			return
		}
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		data, err := a.store.Get(r.Context(), key)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		writeCaveHostData(w, "no-store", data)
	}
}
