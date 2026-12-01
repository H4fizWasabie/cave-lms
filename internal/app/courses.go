package app

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// maxVenue is the most characters a Course's Venue may have.
const maxVenue = 200

// course is a Course as the pages show it. StartDate and EndDate are YYYY-MM-DD, or empty when none. A Live Course
// has an EndDate and Days (1 to 5); a self-paced one has neither (ADR 0012).
type course struct {
	ID             int64
	Title          string
	Description    string
	StartDate      string
	EndDate        string
	Days           int
	PCCDays        int    // a self-paced Course's PCC Level, as the days that give it (1 to 5), 0 when none
	OrganisationID int64  // the Organisation whose logo the Course's Certificates print, 0 when none
	Venue          string // a Live Course's Venue, the place it is held, "" for none
	DesignID       int64  // the Certificate Design of that Organisation the Course prints its Certificates on, 0 for CAVELMS's own
	Open           bool   // the Admin's open or closed to new joins
	Published      bool   // false for a Draft, which only the Admin sees
	Ended          bool   // a Live Course past the end of its end date, Malaysia time
	Upcoming       bool   // before the start of its start date, Malaysia time
	PictureKey     string // the optional picture's storage key, empty when the Course has none
	pictureType    string
	LessonCount    int  // published Lessons
	HasExam        bool // an Exam with a published question, which Learners can take
}

// Live reports whether the Course is a Live Course.
func (c course) Live() bool { return c.Days > 0 }

// Joinable reports whether a Learner may join the Course now.
func (c course) Joinable() bool { return c.Open && !c.Ended }

// Level is the Course's PCC Level: a Live Course's follows from its days, a self-paced one's is set by the Admin, or "" for none.
func (c course) Level() string {
	switch cmp.Or(c.Days, c.PCCDays) {
	case 0:
		return ""
	case 1:
		return "Basic"
	case 2:
		return "Foundation"
	case 3:
		return "Practitioner"
	default:
		return "Professional"
	}
}

// Badge is the static file of the PCC Level's badge, or "" for a Course with no Level.
func (c course) Badge() string {
	if c.Level() == "" {
		return ""
	}
	return "pcc-" + strings.ToLower(c.Level()) + ".jpg"
}

// EndOn is the end date written in lang, or "" when the Course has none.
func (c course) EndOn(lang string) string {
	day, err := time.Parse(time.DateOnly, c.EndDate)
	if err != nil {
		return ""
	}
	return text.Date(lang, day)
}

// StartOn is the start date written in lang, or "" when the Course has none.
func (c course) StartOn(lang string) string {
	day, err := time.Parse(time.DateOnly, c.StartDate)
	if err != nil {
		return ""
	}
	return text.Date(lang, day)
}

const courseColumns = `id, title, description, COALESCE(start_date::text, ''), COALESCE(end_date::text, ''),
	COALESCE(days, 0), COALESCE(pcc_days, 0), is_open, published, COALESCE(organisation_id, 0), COALESCE(design_id, 0), picture_key, picture_type,
	(SELECT count(*) FROM lessons l WHERE l.course_id = courses.id AND l.published),
	EXISTS (SELECT 1 FROM exams e JOIN exam_questions q ON q.exam_id = e.id WHERE e.course_id = courses.id AND NOT q.is_draft),
	COALESCE(venue, '')`

// courses lists every published Course for Visitors and Learners, or the ones matching the words in ?q: in the Course's
// title or description, or in the title or objective of one of its published Lessons, or in the body of one when the
// Learner is enrolled in the Course or is the Admin, who can open every Lesson (a word found in a body the searcher
// cannot open would leak what it says). Nothing else changes who sees what, so a Draft Course and a Draft Lesson are
// never found.
func (a *App) courses(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	query, args := `SELECT `+courseColumns+` FROM courses WHERE published ORDER BY start_date NULLS LAST, id`, []any(nil)
	if q != "" {
		learner, err := a.currentLearner(r)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		var learnerID int64                        // 0 for a Visitor: no Enrollment has it
		admin := learner != nil && learner.IsAdmin // as showLesson lets the Admin in
		if learner != nil {
			learnerID = learner.ID
		}
		// websearch_to_tsquery never raises a syntax error, whatever the Learner typed. The enrollments test is
		// the one enrolled() makes, inlined to run per Course.
		query = `SELECT ` + courseColumns + ` FROM courses WHERE published AND (
			search @@ websearch_to_tsquery('simple', $1)
			OR EXISTS (SELECT 1 FROM lessons l WHERE l.course_id = courses.id AND l.published AND (
				l.search @@ websearch_to_tsquery('simple', $1)
				OR (l.body_search @@ websearch_to_tsquery('simple', $1)
					AND ($3 OR EXISTS (SELECT 1 FROM enrollments e WHERE e.learner_id = $2 AND e.course_id = courses.id))))))
			ORDER BY start_date NULLS LAST, id`
		args = []any{q, learnerID, admin}
	}
	list, err := a.queryCourses(r, query, args...)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "courses", page{Courses: list, Query: q})
}

func (a *App) showCourse(w http.ResponseWriter, r *http.Request) {
	c, ok := a.courseFor(w, r)
	if !ok {
		return
	}
	learner, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if !c.Published && (learner == nil || !learner.IsAdmin) {
		a.courseNotFound(w, r)
		return
	}
	enrolled := false
	if learner != nil {
		if enrolled, err = a.enrolled(r.Context(), learner.ID, c.ID); err != nil {
			a.serverError(w, r, err)
			return
		}
	}
	// Everyone sees the published Lesson titles, so they know what the Course contains; only members open them.
	lessons, err := a.lessonsOf(r.Context(), c.ID, learner != nil && learner.IsAdmin)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	var done, total int
	if enrolled {
		if done, total, err = a.courseProgress(r.Context(), learner.ID, c.ID); err != nil {
			a.serverError(w, r, err)
			return
		}
		completed, err := a.completedLessons(r.Context(), learner.ID, c.ID)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		for i := range lessons {
			lessons[i].Completed = completed[lessons[i].ID]
		}
	}
	p := page{Course: &c, Learner: learner, Enrolled: enrolled, Lessons: lessons, Done: done, Total: total}
	if admin := learner != nil && learner.IsAdmin; enrolled || admin {
		if p.Assignments, err = a.assignmentsOf(r.Context(), c.ID, admin); err != nil {
			a.serverError(w, r, err)
			return
		}
	}
	// Everyone sees the Exams the Course leads to; only members open them.
	for _, format := range []string{multipleChoice, written} {
		e, err := a.loadExam(r.Context(), c.ID, format)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		if e.Usable {
			p.Exams = append(p.Exams, e)
		}
	}
	if enrolled {
		step, err := a.nextStep(r.Context(), learner, c, nil)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		p.Step = &step
		if len(p.Exams) > 0 { // the IC is asked for before the first Exam attempt; remind until it is set
			ic, err := a.learnerIC(r.Context(), learner.ID)
			if err != nil {
				a.serverError(w, r, err)
				return
			}
			p.NeedsIC = ic == ""
			if p.NeedsIC {
				err = a.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM exam_attempts t JOIN exams x ON x.id = t.exam_id
					WHERE t.learner_id = $1 AND x.course_id = $2 AND t.passed)`, learner.ID, c.ID).Scan(&p.PassedNoIC)
				if err != nil {
					a.serverError(w, r, err)
					return
				}
			}
		}
	}
	a.render(w, r, http.StatusOK, "course", p)
}

func (a *App) adminCourses(w http.ResponseWriter, r *http.Request) {
	list, err := a.listCourses(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "admin_courses", page{Courses: list})
}

func (a *App) newCourseForm(w http.ResponseWriter, r *http.Request) {
	a.renderCourseForm(w, r, http.StatusOK, page{Course: &course{}})
}

func (a *App) editCourseForm(w http.ResponseWriter, r *http.Request) {
	c, ok := a.courseFor(w, r)
	if !ok {
		return
	}
	a.renderCourseForm(w, r, http.StatusOK, page{Course: &c})
}

// renderCourseForm renders the Course form with the Organisations a Live Course may be run for.
func (a *App) renderCourseForm(w http.ResponseWriter, r *http.Request, status int, p page) {
	var err error
	if p.Organisations, err = a.organisations(r.Context()); err != nil {
		a.serverError(w, r, err)
		return
	}
	if p.DesignChoices, err = a.designChoices(r.Context(), *p.Course); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, status, "course_form", p)
}

func (a *App) createCourse(w http.ResponseWriter, r *http.Request) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if status, key := readPictureForm(w, r); status != 0 {
		a.renderCourseForm(w, r, status, page{Course: &course{}, NewLive: r.PostFormValue("kind") == "live", Error: text.T(lang, key)})
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	live := r.PostFormValue("kind") == "live"
	c, msg := courseFromForm(r, lang, live)
	if msg == "" {
		if msg, err = a.designProblem(r.Context(), lang, c); err != nil {
			a.serverError(w, r, err)
			return
		}
	}
	if msg == "" {
		if msg, err = a.takePicture(r, lang, &c); err != nil {
			a.serverError(w, r, err)
			return
		}
	}
	if msg != "" {
		a.renderCourseForm(w, r, http.StatusUnprocessableEntity, page{Course: &c, NewLive: live, Error: msg})
		return
	}
	_, err = a.db.ExecContext(r.Context(),
		`INSERT INTO courses (title, description, start_date, end_date, days, organisation_id, picture_key, picture_type, pcc_days, design_id, venue)
		VALUES ($1, $2, NULLIF($3, '')::date, NULLIF($4, '')::date, NULLIF($5, 0), NULLIF($6, 0), $7, $8, NULLIF($9, 0), NULLIF($10, 0), NULLIF($11, ''))`,
		c.Title, c.Description, c.StartDate, c.EndDate, c.Days, c.OrganisationID, c.PictureKey, c.pictureType, c.PCCDays, c.DesignID, c.Venue)
	if isForeignKeyError(err) { // the Organisation was deleted while the form was open
		a.dropPicture(r, c.PictureKey)
		c.PictureKey, c.pictureType = "", ""
		a.renderCourseForm(w, r, http.StatusUnprocessableEntity, page{Course: &c, NewLive: live, Error: text.T(lang, "adm.courses.err.organisation")})
		return
	}
	if err != nil {
		a.dropPicture(r, c.PictureKey)
		a.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/courses", http.StatusSeeOther)
}

func (a *App) updateCourse(w http.ResponseWriter, r *http.Request) {
	existing, ok := a.courseFor(w, r)
	if !ok {
		return
	}
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if status, key := readPictureForm(w, r); status != 0 {
		a.renderCourseForm(w, r, status, page{Course: &existing, Error: text.T(lang, key)})
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	c, msg := courseFromForm(r, lang, existing.Live())
	c.ID, c.PictureKey, c.pictureType = existing.ID, existing.PictureKey, existing.pictureType
	if r.PostFormValue("remove_picture") != "" {
		c.PictureKey, c.pictureType = "", ""
	}
	if msg == "" {
		if msg, err = a.designProblem(r.Context(), lang, c); err != nil {
			a.serverError(w, r, err)
			return
		}
	}
	if msg == "" {
		if msg, err = a.takePicture(r, lang, &c); err != nil {
			a.serverError(w, r, err)
			return
		}
	}
	if msg != "" {
		c.PictureKey, c.pictureType = existing.PictureKey, existing.pictureType
		a.renderCourseForm(w, r, http.StatusUnprocessableEntity, page{Course: &c, Error: msg})
		return
	}
	_, err = a.db.ExecContext(r.Context(), `UPDATE courses SET title = $2, description = $3, start_date = NULLIF($4, '')::date,
		end_date = NULLIF($5, '')::date, days = NULLIF($6, 0), organisation_id = NULLIF($7, 0), picture_key = $8, picture_type = $9,
		pcc_days = NULLIF($10, 0), design_id = NULLIF($11, 0), venue = NULLIF($12, '') WHERE id = $1`,
		c.ID, c.Title, c.Description, c.StartDate, c.EndDate, c.Days, c.OrganisationID, c.PictureKey, c.pictureType, c.PCCDays, c.DesignID, c.Venue)
	if err != nil && c.PictureKey != existing.PictureKey {
		a.dropPicture(r, c.PictureKey)
	}
	if isForeignKeyError(err) { // the Organisation was deleted while the form was open
		c.PictureKey, c.pictureType = existing.PictureKey, existing.pictureType
		a.renderCourseForm(w, r, http.StatusUnprocessableEntity, page{Course: &c, Error: text.T(lang, "adm.courses.err.organisation")})
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if existing.PictureKey != c.PictureKey {
		a.dropPicture(r, existing.PictureKey)
	}
	http.Redirect(w, r, "/admin/courses", http.StatusSeeOther)
}

// setCourseOpen returns the handler that opens or closes a Course to new joins.
func (a *App) setCourseOpen(open bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, ok := a.courseFor(w, r)
		if !ok {
			return
		}
		if _, err := a.db.ExecContext(r.Context(), `UPDATE courses SET is_open = $2 WHERE id = $1`, c.ID, open); err != nil {
			a.serverError(w, r, err)
			return
		}
		http.Redirect(w, r, "/admin/courses", http.StatusSeeOther)
	}
}

// deleteCoursePage is the confirmation page for deleting c, refused with the catalog key errKey when not "".
func deleteCoursePage(c course, errKey string) confirmation {
	id := strconv.FormatInt(c.ID, 10)
	return confirmation{pageBase: pageBase{Error: errKey}, Side: "courses", Heading: "adm.courses.delete", Question: "adm.delete-ask",
		Cancel: "/admin/courses/" + id + "/edit", Action: "/admin/courses/" + id + "/delete"}
}

// confirmDeleteCourse asks the Admin to confirm deleting a Course.
func (a *App) confirmDeleteCourse(w http.ResponseWriter, r *http.Request) {
	if c, ok := a.courseFor(w, r); ok {
		a.confirm(w, r, http.StatusOK, deleteCoursePage(c, ""), c.Title)
	}
}

// deleteCourse deletes a Course nothing holds on to, once its confirmation page is posted.
func (a *App) deleteCourse(w http.ResponseWriter, r *http.Request) {
	c, ok := a.courseFor(w, r)
	if !ok || unconfirmed(w, r) {
		return
	}
	// Enrollments, Lessons, Assignments, Exam attempts and Certificates hold ON DELETE RESTRICT, so the database refuses the delete.
	_, err := a.db.ExecContext(r.Context(), `DELETE FROM courses WHERE id = $1`, c.ID)
	if isForeignKeyError(err) {
		a.confirm(w, r, http.StatusConflict, deleteCoursePage(c, "adm.courses.err.in-use"), c.Title)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.dropPicture(r, c.PictureKey)
	http.Redirect(w, r, "/admin/courses", http.StatusSeeOther)
}

// takePicture stores the Course form's new picture, if one was sent, as c's picture. msg is the problem, in lang,
// when the file is not a picture.
func (a *App) takePicture(r *http.Request, lang string, c *course) (msg string, err error) {
	key, mimeType, bad, err := a.storePicture(r, "")
	switch {
	case err != nil:
		return "", err
	case bad:
		return text.T(lang, "picture.err.type"), nil
	case key != "":
		c.PictureKey, c.pictureType = key, mimeType
	}
	return "", nil
}

// dropPicture removes a picture no longer used. A picture left behind is logged, not shown to the Admin.
func (a *App) dropPicture(r *http.Request, key string) {
	if key == "" {
		return
	}
	if err := a.store.Delete(context.WithoutCancel(r.Context()), key); err != nil {
		a.logError(r, err)
	}
}

// courseFor loads the Course named by the {id} path value. When there is none it writes
// the Not found page and returns false.
func (a *App) courseFor(w http.ResponseWriter, r *http.Request) (course, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		a.courseNotFound(w, r)
		return course{}, false
	}
	c, err := a.courseByID(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		a.courseNotFound(w, r)
		return course{}, false
	}
	if err != nil {
		a.serverError(w, r, err)
		return course{}, false
	}
	return c, true
}

// courseByID loads one Course; sql.ErrNoRows when there is none.
func (a *App) courseByID(ctx context.Context, id int64) (course, error) {
	return a.scanCourse(a.db.QueryRowContext(ctx, `SELECT `+courseColumns+` FROM courses WHERE id = $1`, id))
}

// scanCourse reads one row of courseColumns.
func (a *App) scanCourse(row interface{ Scan(...any) error }) (course, error) {
	var c course
	err := row.Scan(&c.ID, &c.Title, &c.Description, &c.StartDate, &c.EndDate, &c.Days, &c.PCCDays, &c.Open, &c.Published, &c.OrganisationID, &c.DesignID,
		&c.PictureKey, &c.pictureType, &c.LessonCount, &c.HasExam, &c.Venue)
	if end, perr := time.ParseInLocation(time.DateOnly, c.EndDate, malaysia); perr == nil {
		c.Ended = !a.now().Before(end.AddDate(0, 0, 1))
	}
	if start, perr := time.ParseInLocation(time.DateOnly, c.StartDate, malaysia); perr == nil {
		c.Upcoming = a.now().Before(start)
	}
	return c, err
}

func (a *App) courseNotFound(w http.ResponseWriter, r *http.Request) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusNotFound, "message", page{Title: text.T(lang, "course.not-found.title"), Message: text.T(lang, "course.not-found")})
}

func (a *App) listCourses(r *http.Request) ([]course, error) {
	return a.queryCourses(r, `SELECT `+courseColumns+` FROM courses ORDER BY start_date NULLS LAST, id`)
}

// queryCourses runs a query that selects courseColumns and returns the Courses it finds.
func (a *App) queryCourses(r *http.Request, query string, args ...any) ([]course, error) {
	rows, err := a.db.QueryContext(r.Context(), query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []course
	for rows.Next() {
		c, err := a.scanCourse(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

// courseFromForm reads the Course form, with the end date and days when the Course is live. msg is the first problem
// found, in lang, empty when the form is valid.
func courseFromForm(r *http.Request, lang string, live bool) (c course, msg string) {
	c.Title = strings.TrimSpace(r.PostFormValue("title"))
	c.Description = strings.TrimSpace(r.PostFormValue("description"))
	c.StartDate = strings.TrimSpace(r.PostFormValue("start_date"))
	start, startErr := time.Parse(time.DateOnly, c.StartDate)
	var end time.Time
	endErr := errors.New("self-paced")
	daysText := ""
	var orgErr, designErr, pccErr error
	if v := r.PostFormValue("organisation_id"); v != "" { // empty is none
		c.OrganisationID, orgErr = strconv.ParseInt(v, 10, 64)
	}
	if v := r.PostFormValue("design_id"); v != "" { // empty is CAVELMS's own design
		c.DesignID, designErr = strconv.ParseInt(v, 10, 64)
	}
	if live {
		c.EndDate = strings.TrimSpace(r.PostFormValue("end_date"))
		end, endErr = time.Parse(time.DateOnly, c.EndDate)
		daysText = strings.TrimSpace(r.PostFormValue("days"))
		c.Days, _ = strconv.Atoi(daysText)
		c.Venue = strings.TrimSpace(r.PostFormValue("venue"))
	} else if v := r.PostFormValue("pcc_days"); v != "" { // empty is none
		if c.PCCDays, _ = strconv.Atoi(v); c.PCCDays < 1 || c.PCCDays > 5 || strconv.Itoa(c.PCCDays) != v {
			pccErr = errors.New("not 1 to 5")
		}
	}
	switch {
	case c.Title == "":
		msg = text.T(lang, "adm.courses.err.title")
	case c.Description == "":
		msg = text.T(lang, "adm.courses.err.description")
	case live && startErr != nil:
		msg = text.T(lang, "adm.courses.err.live-start-date")
	case live && (endErr != nil || end.Before(start)):
		msg = text.T(lang, "adm.courses.err.end-date")
	case live && (c.Days < 1 || c.Days > 5 || strconv.Itoa(c.Days) != daysText):
		msg = text.T(lang, "adm.courses.err.days")
	case utf8.RuneCountInString(c.Venue) > maxVenue:
		msg = text.T(lang, "adm.courses.err.venue")
	case pccErr != nil:
		msg = text.T(lang, "adm.courses.err.days")
	case orgErr != nil:
		msg = text.T(lang, "adm.courses.err.organisation")
	case designErr != nil:
		msg = text.T(lang, "adm.courses.err.design")
	case c.StartDate != "" && startErr != nil:
		msg = text.T(lang, "adm.courses.err.start-date")
	}
	return c, msg
}
