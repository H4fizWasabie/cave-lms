package app

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/dataset"
	"github.com/H4fizWasabie/cave-lms/internal/lab"
	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// folderAssignment is one Assignment in a Learner's Folder: their files in it and the Admin's comment.
type folderAssignment struct {
	ID        int64
	Title     string
	Published bool
	Comment   string
	Files     []submissionFile
}

// folderCourse is one Course in a Learner's Folder. A Course they left is read only.
type folderCourse struct {
	ID          int64
	Title       string
	Enrolled    bool
	Assignments []folderAssignment
}

// folderDashboard is a Dashboard with pages in a Learner's Folder, its pages current first.
type folderDashboard struct {
	ID        int64
	Name      string
	Link      string // the link to its Deployment, as the Deploy tab shows it; empty without a Deployment
	State     string // the Deployment's: awake, asleep or taken-down; empty without one
	Pages     []folderPageFile
	Workbooks []workbook // the Workbooks it has a Part cleaned from, as far as the Folder lists them
}

// folderCaveHost is a CaveHost Deployment in a Learner's Folder, with the name of its page's Theme once the page is built.
type folderCaveHost struct {
	Name  string
	Link  string
	State string // the Deployment's: awake, asleep or taken-down
	Theme string // "" until its sheet's first Clean-up is confirmed
}

type folderPageFile struct {
	ID       int64
	Current  bool
	Size     int64
	Uploaded string // Malaysia time, in the page's language
}

type folderPage struct {
	pageBase
	Owner      *learner          // whose Folder the Admin is reading, nil for the Learner's own
	LabPart    bool              // the Folder's owner has the Lab part: their Plan, not the viewer's
	Workbooks  []workbook        // a Learner with none sees no Workbooks part
	Dashboards []folderDashboard // with pages, only while the Lab is open to the Learner
	CaveHost   []folderCaveHost  // with or without a Plan: CaveHost runs on its own CaveHost Plan, most recently changed first
	Courses    []folderCourse
	DSKPs      []dskp // the DSKPs the owner uploaded as a Teacher, newest first; no section without
	Logo       bool   // the Learner's own School logo, which is kept here; never shown in the Admin's reading of another Folder
	Restored   bool   // the Learner has just restored an earlier page from here
	Used       int64  // bytes kept against the Storage allowance, shown when the Workbooks part is
	Allowance  int64  // the active Plan period's, 0 without one
}

// Mine reports whether the Learner may upload and delete here: their own Folder, with the Lab open.
func (p *folderPage) Mine() bool { return p.LabPart && p.Owner == nil }

// WorkbooksPart reports whether the Workbooks part (and with it the rail) shows.
func (p *folderPage) WorkbooksPart() bool { return p.LabPart || len(p.Workbooks) > 0 }

// myFolderRedirect sends the Learner to their Folder, which has their Username in its address (ADR 0023).
func (a *App) myFolderRedirect(w http.ResponseWriter, r *http.Request) {
	learner, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/my-folder/"+learner.Username, http.StatusFound)
}

// myFolder is the Learner's Folder: their Workbooks, if they have any, and their Submissions by Course, with the
// Admin's comments. A Learner is sent from any other Username's address to their own; the Admin reads that Learner's
// Folder there, or gets Not found for a Username nobody has.
func (a *App) myFolder(w http.ResponseWriter, r *http.Request) {
	viewer, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	owner := viewer
	if username := r.PathValue("username"); username != viewer.Username {
		if !viewer.IsAdmin {
			http.Redirect(w, r, "/my-folder/"+viewer.Username, http.StatusFound)
			return
		}
		owner = &learner{}
		err = a.db.QueryRowContext(r.Context(), `SELECT id, name, is_admin, username FROM learners WHERE username = $1`, username).
			Scan(&owner.ID, &owner.Name, &owner.IsAdmin, &owner.Username)
		if errors.Is(err, sql.ErrNoRows) {
			a.notFound(w, r)
			return
		}
		if err != nil {
			a.serverError(w, r, err)
			return
		}
	}
	a.renderFolder(w, r, owner, http.StatusOK, "")
}

// renderFolder shows owner's Folder to the logged-in viewer, who is the owner or the Admin, with status, and problem
// above the upload form when not "". It is read only for the Admin in someone else's.
func (a *App) renderFolder(w http.ResponseWriter, r *http.Request, learner *learner, status int, problem string) {
	viewer, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	list, err := a.folder(r.Context(), learner.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	books, err := a.workbooksOf(r.Context(), lang, learner.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	page := &folderPage{pageBase: pageBase{Learner: viewer, Error: problem}, Workbooks: books, Courses: list, Restored: r.URL.Query().Has("restored")}
	if viewer.ID != learner.ID {
		page.Owner = learner
	}
	acc, err := a.labAccessOf(r.Context(), learner)
	page.LabPart = acc.Open()
	if err == nil && page.LabPart { // the Dashboards open only with the Lab
		page.Dashboards, err = a.folderDashboards(r.Context(), lang, learner, books)
	}
	if err == nil {
		page.CaveHost, err = a.folderCaveHost(r.Context(), learner)
	}
	if err == nil {
		page.DSKPs, err = a.ownDSKPs(r.Context(), learner.ID)
	}
	if err == nil && page.Owner == nil { // the logo's address serves the logged-in account's own, so it is shown only in their Folder
		var key string
		key, _, err = a.logoOf(r.Context(), learner.ID)
		page.Logo = key != ""
	}
	if err == nil && page.WorkbooksPart() {
		if acc.Period != nil {
			page.Used, page.Allowance = acc.Period.Used, acc.Period.Storage()
		} else {
			page.Used, err = a.storageUsed(r.Context(), learner.ID)
		}
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, status, "my_folder", page)
}

// folderDashboards lists the Learner's Dashboards that have pages, most recently changed first, each with its current
// page, then its earlier ones newest first, the state of its Deployment and the books (the Learner's Workbooks) it has
// a Part cleaned from. A built Dashboard has no page and is left out.
func (a *App) folderDashboards(ctx context.Context, lang string, owner *learner, books []workbook) ([]folderDashboard, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT d.id, d.name, pg.id, pg.current, pg.size, pg.uploaded_at,
			dep.name, dep.link_key, dep.taken_down_at IS NOT NULL, `+deploymentAwakeSQL+`
		FROM dashboards d JOIN dashboard_pages pg ON pg.dashboard_id = d.id
		LEFT JOIN deployments dep ON dep.dashboard_id = d.id WHERE d.learner_id = $1
		ORDER BY d.updated_at DESC, d.id DESC, pg.current DESC, pg.uploaded_at DESC, pg.id DESC`, owner.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []folderDashboard
	for rows.Next() {
		var d folderDashboard
		var f folderPageFile
		var at time.Time
		var depName, linkKey sql.NullString
		var takenDown, awake bool
		if err := rows.Scan(&d.ID, &d.Name, &f.ID, &f.Current, &f.Size, &at, &depName, &linkKey, &takenDown, &awake); err != nil {
			return nil, err
		}
		f.Uploaded = dateTimeIn(lang, at)
		if len(list) == 0 || list[len(list)-1].ID != d.ID {
			if depName.Valid {
				d.Link = a.deploymentLink(owner.Username, depName.String, linkKey.String)
				d.State = deploymentState(awake, takenDown)
			}
			for _, w := range books {
				if slices.ContainsFunc(w.UsedOn, func(u dataset.Use) bool { return u.ID == d.ID }) {
					d.Workbooks = append(d.Workbooks, w)
				}
			}
			list = append(list, d)
		}
		last := &list[len(list)-1]
		last.Pages = append(last.Pages, f)
	}
	return list, rows.Err()
}

// folderCaveHost lists the Learner's CaveHost Deployments, most recently made first.
func (a *App) folderCaveHost(ctx context.Context, owner *learner) ([]folderCaveHost, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT dep.name, dep.link_key, dep.taken_down_at IS NOT NULL, `+caveHostAwakeSQL+`,
			ch.theme, EXISTS (SELECT 1 FROM cavehost_sheets sh WHERE sh.deployment_id = dep.id AND sh.ticked AND sh.rows_key IS NOT NULL)
		FROM deployments dep JOIN cavehost_deployments ch ON ch.deployment_id = dep.id WHERE dep.learner_id = $1
		ORDER BY dep.deployed_at DESC, dep.id DESC`, owner.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []folderCaveHost
	for rows.Next() {
		var c folderCaveHost
		var linkKey sql.NullString
		var takenDown, awake, built bool
		var theme string
		if err := rows.Scan(&c.Name, &linkKey, &takenDown, &awake, &theme, &built); err != nil {
			return nil, err
		}
		c.Link = a.deploymentLink(owner.Username, c.Name, linkKey.String)
		c.State = deploymentState(awake, takenDown)
		if t, ok := lab.ThemeByKey(theme); built && ok {
			c.Theme = t.Name
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

// deploymentState names a Deployment's state as the Deploy tab does: awake, taken down, else asleep.
func deploymentState(awake, takenDown bool) string {
	switch {
	case awake:
		return "awake"
	case takenDown:
		return "taken-down"
	}
	return "asleep"
}

// uploadWorkbook keeps an .xlsx the Learner uploaded in their Folder as their Workbook, with no Clean-up. It takes the
// file types and size limit of a Dashboard upload, and the Storage allowance check of keepWorkbook. Like every change in
// the Lab it needs an active Plan period (403 without).
func (a *App) uploadWorkbook(w http.ResponseWriter, r *http.Request) {
	acc, ok := a.labOpen(w, r)
	if !ok {
		return
	}
	learner, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	file, name, problem := xlsxOf(w, r, lang)
	if problem != "" {
		a.renderFolder(w, r, learner, http.StatusUnprocessableEntity, problem)
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	id, _, err := a.keepWorkbook(r, learner.ID, 0, acc, dataset.ReplaceData, 0, name, data)
	switch msg := storageMessage(lang, err); {
	case msg != "":
		a.renderFolder(w, r, learner, http.StatusUnprocessableEntity, msg)
	case errors.Is(err, errDatasetStore):
		a.renderFolder(w, r, learner, http.StatusServiceUnavailable, text.T(lang, "lab.d.upload-failed"))
	case err != nil:
		a.serverError(w, r, err)
	case id == 0: // an empty file
		a.renderFolder(w, r, learner, http.StatusUnprocessableEntity, text.T(lang, "lab.err.choose-file"))
	default:
		http.Redirect(w, r, "/my-folder", http.StatusSeeOther)
	}
}

// folder lists every Assignment the Learner has files in or a comment on, by Course.
func (a *App) folder(ctx context.Context, learnerID int64) ([]folderCourse, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT c.id, c.title, EXISTS (SELECT 1 FROM enrollments e WHERE e.course_id = c.id AND e.learner_id = $1),
			a.id, a.title, a.published, COALESCE(sc.body, '')
		FROM assignments a JOIN courses c ON c.id = a.course_id
		LEFT JOIN submission_comments sc ON sc.assignment_id = a.id AND sc.learner_id = $1
		WHERE sc.body IS NOT NULL OR EXISTS (SELECT 1 FROM submission_files f WHERE f.assignment_id = a.id AND f.learner_id = $1)
		ORDER BY lower(c.title), c.id, a.position, a.id`, learnerID)
	if err != nil {
		return nil, err
	}
	var list []folderCourse
	at := map[int64][2]int{} // Assignment ID to its place in list
	for rows.Next() {
		var c folderCourse
		var as folderAssignment
		if err := rows.Scan(&c.ID, &c.Title, &c.Enrolled, &as.ID, &as.Title, &as.Published, &as.Comment); err != nil {
			rows.Close()
			return nil, err
		}
		if len(list) == 0 || list[len(list)-1].ID != c.ID {
			list = append(list, c)
		}
		last := &list[len(list)-1]
		at[as.ID] = [2]int{len(list) - 1, len(last.Assignments)}
		last.Assignments = append(last.Assignments, as)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = a.db.QueryContext(ctx, `SELECT assignment_id, id, name, size, uploaded_at FROM submission_files
		WHERE learner_id = $1 ORDER BY uploaded_at, id`, learnerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var assignmentID int64
		var f submissionFile
		if err := rows.Scan(&assignmentID, &f.ID, &f.Name, &f.Size, &f.UploadedAt); err != nil {
			return nil, err
		}
		if i, ok := at[assignmentID]; ok { // a file uploaded between the two queries waits for the next visit
			as := &list[i[0]].Assignments[i[1]]
			as.Files = append(as.Files, f)
		}
	}
	return list, rows.Err()
}
