package app_test

import (
	"context"
	"database/sql"
	"html"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/config"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// The dashboards only read, so these tests put pupils, marks and reports in with SQL.

func (p pupilSite) progressPath() string { return "/my-cohorts/" + id(p.f.x) + "/progress" }

func (p pupilSite) schoolPath(school int64) string {
	return "/my-cohorts/" + id(p.f.x) + "/schools/" + id(school)
}

// put is a pupil of Cohort x; leftDay is 0 for one who has not left.
func (p pupilSite) put(school int64, name string, fromDay, leftDay int) int64 {
	p.t.Helper()
	return p.number(`INSERT INTO pupils (cohort_id, school_id, name, consent_on, consent_form, consent_research, from_day, left_day)
		VALUES ($1, $2, $3, '2027-02-20', '1', false, $4, NULLIF($5::int, 0)) RETURNING id`, p.f.x, school, name, fromDay, leftDay)
}

// giveMarks gives Days first to last of the pupil the same mark.
func (p pupilSite) giveMarks(pupil int64, first, last int, mark string) {
	p.t.Helper()
	p.run(`INSERT INTO pupil_days (pupil_id, day, mark) SELECT $1, d, $4 FROM generate_series($2::int, $3::int) d`, pupil, first, last, mark)
}

// giveReport saves report number of the pupil, submitted or a draft.
func (p pupilSite) giveReport(pupil int64, number int, submitted bool) {
	p.t.Helper()
	p.run(`INSERT INTO pupil_reports (pupil_id, number, observed_from, assessed_on, submitted_at)
		VALUES ($1, $2, CASE WHEN $2 = 0 THEN date '2027-02-01' END, CASE WHEN $2 = 0 THEN date '2027-02-02' END, CASE WHEN $3 THEN now() END)`,
		pupil, number, submitted)
}

var tags = regexp.MustCompile(`<[^>]*>`)

// words is the words of a piece of HTML, single spaced.
func words(page string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(page, " "))), " ")
}

// figure is the words of the card headed label.
func figure(t *testing.T, body, label string) string {
	t.Helper()
	_, rest, ok := strings.Cut(body, "<span>"+label+"</span>")
	if !ok {
		t.Fatalf("no card %q in:\n%s", label, body)
	}
	rest, _, _ = strings.Cut(rest, "</div>")
	return words(rest)
}

// tableRows are the words of the rows of the body's table.
func tableRows(body string) []string {
	var rows []string
	for _, m := range regexp.MustCompile(`(?s)<tr>\s*<td.*?</tr>`).FindAllString(body, -1) {
		rows = append(rows, words(m))
	}
	return rows
}

func expectRows(t *testing.T, body string, wants ...string) {
	t.Helper()
	got := tableRows(body)
	if strings.Join(got, "\n") != strings.Join(wants, "\n") {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(wants, "\n"))
	}
}

type workedExample struct {
	a, b, c, d, e int64
	other         []int64
}

// worked is the example the figures below were worked out from by hand, on Day 15. School One has five pupils: Aiman
// has every day On the day; Balqis is Late on Days 1 to 10, Missed on 11 and 12, unmarked since; Chong joins on Day 8
// (the marks before it do not count) and is On the day to Day 14; Devi leaves after Day 7 (4 On the day, 3 Missed; the
// marks after do not count); Emir has only Day 1. School Two has four pupils, Missed every day.
func (p pupilSite) worked() workedExample {
	p.t.Helper()
	one, two := p.f.schoolOne, p.f.schoolTwo
	x := workedExample{a: p.put(one, "Aiman Rekaan", 1, 0), b: p.put(one, "Balqis Contoh", 1, 0), c: p.put(one, "Chong Rekaan", 8, 0),
		d: p.put(one, "Devi Contoh", 1, 7), e: p.put(one, "Emir Rekaan", 1, 0)}
	p.giveMarks(x.a, 1, 15, "on_day")
	p.giveMarks(x.b, 1, 10, "late")
	p.giveMarks(x.b, 11, 12, "missed")
	p.giveMarks(x.c, 1, 7, "missed")
	p.giveMarks(x.c, 8, 14, "on_day")
	p.giveMarks(x.d, 1, 4, "on_day")
	p.giveMarks(x.d, 5, 7, "missed")
	p.giveMarks(x.d, 8, 10, "on_day")
	p.giveMarks(x.e, 1, 1, "on_day")
	p.giveReport(x.a, 1, true)
	p.giveReport(x.a, 2, true)
	p.giveReport(x.b, 1, true)
	p.giveReport(x.b, 2, false)
	p.giveReport(x.c, 2, true)
	p.giveReport(x.a, 0, true)
	p.giveReport(x.b, 0, true)
	for i, name := range []string{"Farah Lain", "Gopal Lain", "Hana Lain", "Irfan Lain"} {
		n := p.put(two, name, 1, 0)
		p.giveMarks(n, 1, 15, "missed")
		if i == 0 {
			p.giveReport(n, 0, true)
		}
		x.other = append(x.other, n)
	}
	return x
}

func TestTheDashboardsAgreeWithAHandWorkedExample(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	x := p.worked()

	res, body := p.get(p.progressPath())
	expectStatus(t, res, body, http.StatusOK, "Kohort Empat")
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Error("the programme page may be kept by a browser")
	}
	for label, want := range map[string]string{
		"Schools":             "2 2 monitoring teachers",
		"Pupils":              "9 8 active, 1 left",
		"Reports submitted":   "4 of 16 12 overdue, from 2 schools",
		"Baselines submitted": "3 of 9 6 overdue",
	} {
		if got := figure(t, body, label); got != want {
			t.Errorf("%s = %q, want %q", label, got, want)
		}
	}
	expectRows(t, body,
		"SMK Rekaan Dua 4 8 reports overdue Hidden, fewer than 5 pupils",
		"SMK Rekaan Satu 5 4 reports overdue 88% 18 days still unmarked 64% 18 days still unmarked")
	expectAll(t, words(body),
		"Book 1 Being filled in, day 15 of 30.",
		"Book 2 Starts on Day 31, 31 March 2027.",
		"Book 3 Starts on Day 61, 30 April 2027.",
		"Book 1 week 1, Days 1 to 7: Completion 38%, Consistency 24%, 6 days still unmarked",
		"Book 1 week 2, Days 8 to 14: Completion 36%, Consistency 30%, 9 days still unmarked",
		"Book 1 week 3, Days 15 to 21: Completion 20%, Consistency 20%, 3 days still unmarked",
		"Waiting for the coach's rubric")
	expectNone(t, body, "Book 1 week 4", "pupils.", `class="num">0%`)

	res, body = p.teacher.get(p.schoolPath(p.f.schoolOne))
	expectStatus(t, res, body, http.StatusOK, "SMK Rekaan Satu")
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Error("the School page may be kept by a browser")
	}
	for label, want := range map[string]string{
		"Completion Rate":   "88% 37 of 42 marked days filled in, late ones included 18 days still unmarked",
		"Consistency Rate":  "64% 27 of 42 marked days filled in on the right day 18 days still unmarked",
		"Reports submitted": "4 of 8 4 overdue",
	} {
		if got := figure(t, body, label); got != want {
			t.Errorf("%s = %q, want %q", label, got, want)
		}
	}
	// Most Missed days first; one who has left is last.
	expectRows(t, body,
		"Balqis Contoh 2 of 4 days filled in 3 days unmarked 83% 3 days still unmarked 0% 3 days still unmarked",
		"Aiman Rekaan 7 of 7 days filled in 100% 100%",
		"Chong Rekaan 6 of 6 days filled in 1 day unmarked 100% 1 day still unmarked 100% 1 day still unmarked",
		"Emir Rekaan No marks yet 7 days unmarked 100% 14 days still unmarked 100% 14 days still unmarked",
		"Devi Contoh Left 57% 57%")
	expectAll(t, words(body), "Day 15 · Book 1 · 5 pupils")
	_, fromAdmin := p.get(p.schoolPath(p.f.schoolOne))
	expectRows(t, fromAdmin, tableRows(body)...)

	// The pupil pages add up to the School's: submitted 2+1+1+0+0 = 4, overdue 0+1+0+1+2 = 4.
	for _, want := range []struct {
		pupil                                int64
		completion, consistency, reports     string
		onDay, late, missed, unmarked, ahead int
		outside                              int
	}{
		{x.a, "100% 15 of 15 marked days filled in, late ones included", "100% 15 of 15 marked days filled in on the right day", "2 of 15 None overdue", 15, 0, 0, 0, 75, 0},
		{x.b, "83% 10 of 12 marked days filled in, late ones included 3 days still unmarked", "0% 0 of 12 marked days filled in on the right day 3 days still unmarked",
			"1 of 15 1 overdue, the oldest: Week 2, Book 1", 0, 10, 2, 3, 75, 0},
		{x.c, "100% 7 of 7 marked days filled in, late ones included 1 day still unmarked", "100% 7 of 7 marked days filled in on the right day 1 day still unmarked",
			"1 of 14 None overdue", 7, 0, 0, 1, 75, 7},
		{x.d, "57% 4 of 7 marked days filled in, late ones included", "57% 4 of 7 marked days filled in on the right day", "0 of 2 1 overdue, the oldest: Week 1, Book 1", 4, 0, 3, 0, 0, 83},
		{x.e, "100% 1 of 1 marked days filled in, late ones included 14 days still unmarked", "100% 1 of 1 marked days filled in on the right day 14 days still unmarked",
			"0 of 15 2 overdue, the oldest: Week 1, Book 1", 1, 0, 0, 14, 75, 0},
	} {
		res, body := p.teacher.get(p.pupilPath(want.pupil))
		expectStatus(t, res, body, http.StatusOK, "Waiting for the coach&#39;s rubric")
		for label, text := range map[string]string{"Completion Rate": want.completion, "Consistency Rate": want.consistency, "Reports submitted": want.reports} {
			if got := figure(t, body, label); got != text {
				t.Errorf("pupil %d: %s = %q, want %q", want.pupil, label, got, text)
			}
		}
		for state, n := range map[string]int{"on_day": want.onDay, "late": want.late, "missed": want.missed, "unmarked": want.unmarked, "ahead": want.ahead, "outside": want.outside} {
			if got := strings.Count(body, `<li class="pupil-d-`+state+`"`); got != n {
				t.Errorf("pupil %d: %d days %s, want %d", want.pupil, got, state, n)
			}
		}
		expectAll(t, body, `href="`+p.schoolPath(p.f.schoolOne)+`"`)
		expectNone(t, body, "pupils.")
	}
	_, body = p.teacher.get(p.pupilPath(x.b))
	expectAll(t, body, "Day 11: Missed", "Day 13: Not marked yet", "Day 16: Not yet", "Day 10: Late")
	expectAll(t, words(body),
		"Book 1 week 1, Days 1 to 7: Completion 100%, Consistency 0%",
		"Book 1 week 2, Days 8 to 14: Completion 60%, Consistency 0%, 2 days still unmarked",
		"Book 1 week 3, Days 15 to 21: No marks yet, 1 day still unmarked")

	// The links between them: the Admin to the programme, a teacher to their own School and never to the programme.
	list := "/my-cohorts/" + id(p.f.x)
	_, body = p.get(list)
	expectAll(t, body, `href="`+p.progressPath()+`"`)
	_, body = p.teacher.get(list)
	expectAll(t, body, `href="`+p.schoolPath(p.f.schoolOne)+`"`)
	expectNone(t, body, p.progressPath(), p.schoolPath(p.f.schoolTwo))

	for path, want := range map[string]string{p.progressPath(): "Status buku kerja", p.schoolPath(p.f.schoolOne): "7 hari terakhir", p.pupilPath(x.b): "Trend mingguan"} {
		_, body = p.getAsking(path, "ms")
		expectAll(t, body, want)
		expectNone(t, body, "pupils.", "cohorts.")
	}
}

func TestNothingMarkedIsNeverZeroPercent(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 0)
	// Before any pupil: the Schools with a teacher are there, with nothing to average.
	res, body := p.get(p.progressPath())
	expectStatus(t, res, body, http.StatusOK, "Schools")
	expectRows(t, body, "SMK Rekaan Dua 0 None overdue No marks yet", "SMK Rekaan Satu 0 None overdue No marks yet")
	res, body = p.teacher.get(p.schoolPath(p.f.schoolOne))
	expectStatus(t, res, body, http.StatusOK, "No pupils yet.")
	expectNone(t, body, "0%<", "NaN")

	var first int64
	for _, name := range []string{"Aiman Rekaan", "Balqis Contoh", "Chong Rekaan", "Devi Contoh", "Emir Rekaan"} {
		first = p.put(p.f.schoolOne, name, 1, 0)
	}
	for _, day := range []int{0, 15, 98} {
		p.onDay(day)
		for _, path := range []string{p.progressPath(), p.schoolPath(p.f.schoolOne), p.pupilPath(first)} {
			res, body := p.get(path)
			expectStatus(t, res, body, http.StatusOK, "No marks yet")
			expectNone(t, body, "0%<", ": Completion", "<polyline", "<circle", "pupils.")
		}
	}
	_, body = p.get(p.progressPath()) // Day 98: nobody is active any more
	expectAll(t, words(body), "0 completed, 5 incomplete, 0 left")
	p.onDay(97)
	_, body = p.get(p.progressPath())
	expectAll(t, words(body), "5 active, 0 left")
	// One with every report is Completed, and one who left stays Left.
	p.run(`INSERT INTO pupil_reports (pupil_id, number, submitted_at) SELECT $1, n, now() FROM generate_series(1, 15) n`, first)
	p.run(`UPDATE pupils SET left_day = 40 WHERE name = 'Aiman Rekaan'`)
	_, body = p.get(p.progressPath())
	expectAll(t, words(body), "4 active, 1 left")
	p.onDay(98)
	_, body = p.get(p.progressPath())
	expectAll(t, words(body), "1 completed, 3 incomplete, 1 left")
	p.run(`UPDATE pupils SET left_day = NULL`)
	p.run(`DELETE FROM pupil_reports`)

	// A School of ten with marks for only four still shows no average: one pupil would show through it.
	p.onDay(15)
	p.run(`INSERT INTO pupil_days SELECT id, 1, 'on_day' FROM pupils ORDER BY id LIMIT 4`)
	_, body = p.get(p.progressPath())
	expectAll(t, words(body), "SMK Rekaan Satu 5 10 reports overdue Hidden, fewer than 5 pupils have marks 71 days still unmarked")
	p.run(`INSERT INTO pupil_days SELECT id, 2, 'missed' FROM pupils ORDER BY id DESC LIMIT 1`)
	_, body = p.get(p.progressPath())
	expectAll(t, words(body), "SMK Rekaan Satu 5 10 reports overdue 80% 70 days still unmarked 80% 70 days still unmarked")
}

func TestSchoolsAreListedByOverdueReportsThenLowestCompletion(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 7) // Week 1 is due today, so nothing is overdue yet
	schools := map[string]string{"SMK A Tinggi": "on_day", "SMK B Rendah": "missed", "SMK C Kosong": "", "SMK D Lewat": "on_day"}
	for name, mark := range schools {
		school := p.addSchool(name, "johor")
		for i := range 5 {
			n := p.put(school, name+" "+id(int64(i)), 1, 0)
			if mark != "" {
				p.giveMarks(n, 1, 7, mark)
			}
			if name != "SMK D Lewat" {
				p.giveReport(n, 1, true)
			}
		}
	}
	order := func() []string {
		_, body := p.get(p.progressPath())
		var names []string
		for _, row := range tableRows(body) {
			cells := strings.Fields(row)
			names = append(names, cells[1][:1])
		}
		return names
	}
	// On Day 7 no report is overdue: the lowest Completion is first, and Schools with nothing to average come last.
	if got := strings.Join(order(), ""); got != "BADCRR" { // C Kosong, then the fixture's Rekaan Dua and Satu
		t.Errorf("order on Day 7 = %v", order())
	}
	p.onDay(8)
	if got := strings.Join(order(), ""); got != "DBACRR" {
		t.Errorf("order on Day 8 = %v", order())
	}
}

func TestTheWorkbooksStateFollowsTheDay(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 0)
	full := p.put(p.f.schoolOne, "Aiman Rekaan", 1, 0)
	missed := p.put(p.f.schoolOne, "Balqis Contoh", 1, 0)
	p.put(p.f.schoolOne, "Chong Rekaan", 1, 0)
	p.put(p.f.schoolOne, "Devi Contoh", 31, 0) // no day in Book 1
	p.giveMarks(full, 1, 20, "on_day")
	p.giveMarks(full, 21, 30, "late")
	p.giveMarks(missed, 1, 29, "on_day")
	p.giveMarks(missed, 30, 30, "missed")
	for day, wants := range map[int][]string{
		0:  {"Book 1 Starts on Day 1, 1 March 2027."},
		1:  {"Book 1 Being filled in, day 1 of 30."},
		30: {"Book 1 Being filled in, day 30 of 30.", "Book 2 Starts on Day 31"},
		31: {"Book 1 Its 30 days are over. Records can be completed until 6 April 2027.", "Book 2 Being filled in, day 1 of 30."},
		37: {"Book 1 Its 30 days are over."},
		38: {"Book 1 Closed. 1 pupil filled in every day. 1 pupil missed at least one day. 1 pupil has days still unmarked."},
		98: {"Book 3 Closed."},
	} {
		p.onDay(day)
		_, body := p.get(p.progressPath())
		expectAll(t, words(body), wants...)
	}
}

func TestTheTrendHasAGapWhereNothingIsMarked(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 90)
	one := p.put(p.f.schoolOne, "Aiman Rekaan", 1, 0)
	p.giveMarks(one, 1, 14, "on_day")
	p.giveMarks(one, 22, 28, "late")
	p.giveMarks(one, 29, 30, "missed") // in the rates, in no week
	p.giveMarks(one, 31, 37, "on_day")
	_, body := p.get(p.pupilPath(one))
	// Twelve weeks on the axis; the marked ones are 1, 2, 4 and 5: two unbroken runs in each of the two lines.
	if n := strings.Count(body, "<polyline"); n != 4 {
		t.Errorf("%d lines, want 4", n)
	}
	if n := strings.Count(body, "<circle"); n != 8 {
		t.Errorf("%d points, want 8", n)
	}
	expectAll(t, words(body), "Book 1 week 3, Days 15 to 21: No marks yet, 7 days still unmarked", "Book 3 week 4, Days 82 to 88: No marks yet", "W12", "56 days still unmarked in these weeks", "60 days still unmarked")
	expectNone(t, body, "W13")
}

func TestOnlyTheRightAccountsSeeAProgressPage(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	grantOne := p.number(`SELECT id FROM cohort_roles WHERE school_id = $1 AND cohort_id = $2`, p.f.schoolOne, p.f.x)
	p.invite(p.f.a1, "Jurulatih", "trainer@example.com", "trainer", 0)
	p.inviteRep(p.f.orgA, "Wakil", "rep@example.com")
	trainer, rep := p.accept("trainer@example.com"), p.accept("rep@example.com")
	plainAccount := p.second()
	plainAccount.loginAsNewLearner("Ada", "ada@example.com", password)
	visitor := p.second()
	x := p.worked()
	lonely := p.addSchool("SMK Tiada Guru", "johor")
	const missingSchool, missingCohort = 999999, 999999

	programme, one := p.progressPath(), p.schoolPath(p.f.schoolOne)
	missing := map[string]string{
		programme: "/my-cohorts/" + id(missingCohort) + "/progress",
		one:       p.schoolPath(missingSchool),
	}
	// as404 is that who gets at path exactly what a missing page gets.
	as404 := func(who string, c *site, path, gone string) {
		t.Helper()
		res, body := c.get(path)
		goneRes, goneBody := c.get(gone)
		if res.StatusCode != http.StatusNotFound || goneRes.StatusCode != http.StatusNotFound || strings.ReplaceAll(body, path, gone) != goneBody {
			t.Errorf("%s GET %s = %d, want what %s gets", who, path, res.StatusCode, gone)
		}
	}
	for who, c := range map[string]*site{"own teacher": p.teacher, "teacher of another School": p.other, "teacher of another Cohort": p.away,
		"trainer": trainer, "representative": rep, "plain account": plainAccount} {
		as404(who, c, programme, missing[programme])
		if c != p.teacher {
			as404(who, c, one, missing[one])
		}
	}
	for _, path := range []string{programme, one} {
		res, body := visitor.get(path)
		expectStatus(t, res, body, http.StatusSeeOther, "")
		res, body = p.get(path)
		expectStatus(t, res, body, http.StatusOK, "SMK Rekaan Satu")
	}
	res, body := p.teacher.get(one)
	expectStatus(t, res, body, http.StatusOK, "Aiman Rekaan")

	// A School the teacher does not watch, and one that has no part in the Cohort.
	as404("teacher", p.teacher, p.schoolPath(p.f.schoolTwo), p.schoolPath(missingSchool))
	as404("teacher", p.teacher, p.schoolPath(lonely), p.schoolPath(missingSchool))
	as404("Admin", p.site, p.schoolPath(lonely), p.schoolPath(missingSchool))
	for _, bad := range []string{"0", "-1", "abc"} {
		res, body := p.get("/my-cohorts/" + id(p.f.x) + "/schools/" + bad)
		expectStatus(t, res, body, http.StatusNotFound, "")
	}
	// Another Cohort's address: an Academy one has neither page, the other ADAM 6M one does not have School Two.
	for _, cohort := range []int64{p.f.a1, missingCohort} {
		for _, path := range []string{"/my-cohorts/" + id(cohort) + "/progress", "/my-cohorts/" + id(cohort) + "/schools/" + id(p.f.schoolOne)} {
			res, body := p.get(path)
			expectStatus(t, res, body, http.StatusNotFound, "")
		}
	}
	res, body = p.get("/my-cohorts/" + id(p.f.y) + "/schools/" + id(p.f.schoolTwo))
	expectStatus(t, res, body, http.StatusNotFound, "")
	res, body = p.teacher.get("/my-cohorts/" + id(p.f.y) + "/schools/" + id(p.f.schoolOne))
	expectStatus(t, res, body, http.StatusNotFound, "")
	res, body = p.away.get("/my-cohorts/" + id(p.f.y) + "/schools/" + id(p.f.schoolOne))
	expectStatus(t, res, body, http.StatusOK, "No pupils yet.")
	expectNone(t, body, "Aiman Rekaan")

	// Nothing of School Two is on a School One teacher's pages, by name or by figure.
	pages := []string{one, p.pupilPath(x.a), "/my-cohorts/" + id(p.f.x)}
	before := map[string]string{}
	for _, path := range pages {
		_, before[path] = p.teacher.get(path)
		expectNone(t, before[path], "SMK Rekaan Dua", "Farah", "Gopal", "Hana", "Irfan", p.schoolPath(p.f.schoolTwo), programme)
	}
	p.run(`DELETE FROM pupil_days WHERE pupil_id = ANY($1)`, x.other)
	for _, n := range x.other {
		p.giveMarks(n, 1, 15, "on_day")
		p.giveReport(n, 1, true)
	}
	p.put(p.f.schoolTwo, "Jamal Lain", 1, 0)
	for _, path := range pages {
		if _, body := p.teacher.get(path); body != before[path] {
			t.Errorf("%s changed with School Two's records", path)
		}
	}

	// A teacher of both Schools sees each on its own page.
	both := p.number(`INSERT INTO cohort_roles (learner_id, cohort_id, role, school_id)
		SELECT learner_id, cohort_id, role, $2 FROM cohort_roles WHERE id = $1 RETURNING id`, grantOne, p.f.schoolTwo)
	res, body = p.teacher.get(p.schoolPath(p.f.schoolTwo))
	expectStatus(t, res, body, http.StatusOK, "Farah Lain")
	expectNone(t, body, "Aiman", "SMK Rekaan Satu")
	_, body = p.teacher.get(one)
	expectNone(t, body, "Farah", "SMK Rekaan Dua")
	p.run(`DELETE FROM cohort_roles WHERE id = $1`, both)

	// A removed role stops counting at once; the Admin still sees a School whose pupils have lost their teacher.
	p.run(`DELETE FROM cohort_roles WHERE id = $1`, grantOne)
	as404("removed teacher", p.teacher, one, missing[one])
	res, body = p.get(one)
	expectStatus(t, res, body, http.StatusOK, "Aiman Rekaan")
	_, body = p.get(programme)
	expectAll(t, words(body), "1 monitoring teacher", "SMK Rekaan Satu 5")
}

type queryCounter struct{ n atomic.Int64 }

func (q *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	q.n.Add(1)
	return ctx
}

func (q *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestTheDashboardsAskTheDatabaseAsOftenForOnePupilAsForMany(t *testing.T) {
	t.Parallel()
	queries := &queryCounter{}
	s := newSite(t, func(c *config.Config) {
		// The test database is reached by a registered name: open it again with a tracer that counts.
		db, err := sql.Open("pgx", c.DatabaseURL)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var name string
		if err := db.QueryRow(`SELECT current_database()`).Scan(&name); err != nil {
			t.Fatal(err)
		}
		traced, err := pgx.ParseConfig(os.Getenv("TEST_DATABASE_URL"))
		if err != nil {
			t.Fatal(err)
		}
		traced.Database, traced.Tracer = name, queries
		c.DatabaseURL = stdlib.RegisterConnConfig(traced)
	})
	s.loginAsNewAdmin("Abah", "admin@example.com", password)
	p := pupilSite{site: s, f: s.cohortFixture()}
	p.onDay(42)
	s.invite(p.f.x, "Guru Satu", "teacher@example.com", "monitoring_teacher", p.f.schoolOne)
	p.teacher = s.accept("teacher@example.com")
	first := p.put(p.f.schoolOne, "Murid Pertama", 1, 0)
	p.giveMarks(first, 1, 42, "on_day")
	p.giveReport(first, 1, true)

	count := func() map[string]int64 {
		t.Helper()
		got := map[string]int64{}
		for name, page := range map[string]struct {
			who  *site
			path string
		}{
			"programme":            {p.site, p.progressPath()},
			"School, to the Admin": {p.site, p.schoolPath(p.f.schoolOne)},
			"School, to a teacher": {p.teacher, p.schoolPath(p.f.schoolOne)},
			"pupil":                {p.teacher, p.pupilPath(first)},
		} {
			before := queries.n.Load()
			res, body := page.who.get(page.path)
			expectStatus(t, res, body, http.StatusOK, "")
			got[name] = queries.n.Load() - before
		}
		return got
	}
	small := count()
	// 15 Schools and 150 pupils, all with marks and reports.
	p.run(`INSERT INTO schools (name, state) SELECT 'SMK Contoh ' || n, 'johor' FROM generate_series(1, 13) n`)
	p.run(`INSERT INTO pupils (cohort_id, school_id, name, consent_on, consent_form, consent_research)
		SELECT $1, s.id, 'Murid ' || s.id || '-' || n, '2027-02-20', '1', false FROM schools s, generate_series(1, 10) n`, p.f.x)
	p.run(`INSERT INTO pupil_days SELECT id, d, 'late' FROM pupils, generate_series(1, 42) d WHERE id <> $1`, first)
	p.run(`INSERT INTO pupil_reports (pupil_id, number, submitted_at) SELECT id, 2, now() FROM pupils`)
	if n := p.number(`SELECT count(*) FROM pupils`); n != 151 {
		t.Fatalf("%d pupils", n)
	}
	if n := p.number(`SELECT count(DISTINCT school_id) FROM pupils`); n != 15 {
		t.Fatalf("%d Schools", n)
	}
	many := count()
	for name, n := range small {
		if n == 0 || many[name] != n {
			t.Errorf("%s: %d queries for one pupil, %d for 151", name, n, many[name])
		}
	}
	_, body := p.get(p.progressPath())
	if n := len(tableRows(body)); n != 15 {
		t.Errorf("%d School rows, want 15", n)
	}
	t.Log(small)
}
