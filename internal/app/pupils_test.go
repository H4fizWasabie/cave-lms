package app_test

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/app"
)

// pupilSite is the cohortFixture with a clock: ADAM 6M Cohort x starts on 1 March 2027, and today is Day day of it.
type pupilSite struct {
	*site
	f cohortFixture
	// teacher watches School One in x, other School Two in x, away School One in y.
	teacher, other, away *site
}

func newPupilSite(t *testing.T, day int) pupilSite {
	t.Helper()
	s := cohortSite(t)
	p := pupilSite{site: s, f: s.cohortFixture()}
	s.invite(p.f.x, "Guru Satu", "teacher@example.com", "monitoring_teacher", p.f.schoolOne)
	s.invite(p.f.x, "Guru Dua", "teacher2@example.com", "monitoring_teacher", p.f.schoolTwo)
	s.invite(p.f.y, "Guru Tiga", "teacher3@example.com", "monitoring_teacher", p.f.schoolOne)
	p.teacher, p.other, p.away = s.accept("teacher@example.com"), s.accept("teacher2@example.com"), s.accept("teacher3@example.com")
	p.onDay(day)
	return p
}

// onDay sets the clock to noon in Malaysia on Day day of the Cohorts, which start on 1 March 2027.
func (p pupilSite) onDay(day int) {
	at := time.Date(2027, time.March, day, 4, 0, 0, 0, time.UTC)
	p.application.SetClock(func() time.Time { return at })
}

func (p pupilSite) pupilsOf(cohort int64) string { return "/my-cohorts/" + id(cohort) + "/pupils/" }

func (p pupilSite) pupilPath(pupil int64) string { return p.pupilsOf(p.f.x) + id(pupil) }

func newPupilForm(name string, school int64) url.Values {
	return url.Values{"consent": {"yes"}, "consent_on": {"2027-02-20"}, "consent_form": {"1"}, "name": {name}, "class": {"6 Bestari"}, "school_id": {id(school)}, "starts_on": {"2027-03-01"}}
}

func editedForm(name string, more ...string) url.Values {
	f := url.Values{"consent_on": {"2027-02-20"}, "consent_form": {"1"}, "name": {name}, "class": {"6 Bestari"}, "from_day": {"1"}, "starts_on": {"2027-03-01"}}
	for i := 0; i+1 < len(more); i += 2 {
		f.Set(more[i], more[i+1])
	}
	return f
}

func erasing(pupil string) url.Values {
	return url.Values{"withdrawn_on": {"2027-03-10"}, "code": {pupil}}
}

// addPupil adds a pupil to Cohort x as who, and returns their ID.
func (p pupilSite) addPupil(who *site, school int64, name string) int64 {
	p.t.Helper()
	who.posted(p.pupilsOf(p.f.x)+"new", newPupilForm(name, school))
	return p.number(`SELECT max(id) FROM pupils`)
}

// everything is all that is stored of pupils and their history.
func (p pupilSite) everything() string {
	p.t.Helper()
	var out string
	if err := p.db.QueryRow(`SELECT concat_ws(' ',
		(SELECT jsonb_agg(to_jsonb(x) ORDER BY id) FROM pupils x),
		(SELECT jsonb_agg(to_jsonb(x) ORDER BY pupil_id, day) FROM pupil_days x),
		(SELECT jsonb_agg(to_jsonb(x) ORDER BY pupil_id, number) FROM pupil_reports x),
		(SELECT jsonb_agg(to_jsonb(x) ORDER BY id) FROM change_history x))`).Scan(&out); err != nil {
		p.t.Fatal(err)
	}
	return out
}

func TestOnlyTheRightAccountsReachAPupil(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	grantOne := p.number(`SELECT id FROM cohort_roles WHERE school_id = $1 AND cohort_id = $2`, p.f.schoolOne, p.f.x)
	p.invite(p.f.a1, "Jurulatih", "trainer@example.com", "trainer", 0)
	p.inviteRep(p.f.orgA, "Wakil", "rep@example.com")
	trainer, rep := p.accept("trainer@example.com"), p.accept("rep@example.com")
	plain := p.second()
	plain.loginAsNewLearner("Ada", "ada@example.com", password)
	visitor := p.second()
	mine := p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	theirs := p.addPupil(p.other, p.f.schoolTwo, "Balqis Contoh")
	lonely := p.addSchool("SMK Tiada Guru", "johor")
	const missing = 999999

	// Each address of one pupil, with what a POST there sends.
	pages := []struct {
		suffix    string
		post      func(pupil int64) url.Values // nil for a page with no form
		adminOnly bool
	}{
		{"", nil, false},
		{"/edit", func(int64) url.Values { return editedForm("Nama Ditukar") }, false},
		{"/erase", func(n int64) url.Values { return erasing("A6M-00" + id(n)) }, true},
	}
	before := p.everything()
	refused := map[string]*site{"teacher of another School": p.other, "teacher of another Cohort": p.away, "trainer": trainer, "representative": rep, "plain account": plain}
	for _, page := range pages {
		path := p.pupilPath(mine) + page.suffix
		for who, c := range refused {
			res, body := c.get(path)
			_, gone := c.get(p.pupilPath(missing) + page.suffix)
			if res.StatusCode != http.StatusNotFound || strings.ReplaceAll(body, path, p.pupilPath(missing)+page.suffix) != gone {
				t.Errorf("%s GET %s = %d, want what a missing pupil gets", who, path, res.StatusCode)
			}
			if page.post != nil {
				if res, _ := c.post(path, page.post(mine)); res.StatusCode != http.StatusNotFound {
					t.Errorf("%s POST %s = %d, want 404", who, path, res.StatusCode)
				}
			}
		}
		res, body := visitor.get(path)
		expectStatus(t, res, body, http.StatusSeeOther, "")
		if page.post != nil {
			res, body = visitor.post(path, page.post(mine))
			expectRedirect(t, res, body, "/login")
		}
		for who, c := range map[string]*site{"Admin": p.site, "own teacher": p.teacher} {
			want := http.StatusOK
			if page.adminOnly && who != "Admin" {
				want = http.StatusNotFound
				if res, _ := c.post(path, page.post(mine)); res.StatusCode != want {
					t.Errorf("%s POST %s = %d, want 404", who, path, res.StatusCode)
				}
			}
			res, body := c.get(path)
			if res.StatusCode != want {
				t.Errorf("%s GET %s = %d, want %d", who, path, res.StatusCode, want)
			}
			if want == http.StatusOK && res.Header.Get("Cache-Control") != "no-store" {
				t.Errorf("%s: %s may be kept by a browser", who, path)
			}
			if want == http.StatusOK && !strings.Contains(body, "Aiman Rekaan") {
				t.Errorf("%s GET %s lacks the pupil", who, path)
			}
		}
		// A pupil under another Cohort's address is not there, for the Admin too; nor is an Academy Cohort's.
		for _, cohort := range []int64{p.f.y, p.f.a1, 999999} {
			wrong := p.pupilsOf(cohort) + id(mine) + page.suffix
			res, body := p.get(wrong)
			expectStatus(t, res, body, http.StatusNotFound, "")
			if page.post != nil {
				res, body = p.post(wrong, page.post(mine))
				expectStatus(t, res, body, http.StatusNotFound, "")
			}
		}
		for _, bad := range []string{"0", "-1", "abc"} {
			res, body := p.get(p.pupilsOf(p.f.x) + bad + page.suffix)
			expectStatus(t, res, body, http.StatusNotFound, "")
		}
	}

	// The add page, and its POST.
	add := p.pupilsOf(p.f.x) + "new"
	for who, c := range map[string]*site{"teacher of another Cohort": p.away, "trainer": trainer, "representative": rep, "plain account": plain} {
		res, body := c.get(add)
		expectStatus(t, res, body, http.StatusNotFound, "")
		if res, _ := c.post(add, newPupilForm("Nama Rekaan", p.f.schoolOne)); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s POST %s = %d, want 404", who, add, res.StatusCode)
		}
	}
	res, body := visitor.get(add)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	res, body = visitor.post(add, newPupilForm("Nama Rekaan", p.f.schoolOne))
	expectRedirect(t, res, body, "/login")
	for _, cohort := range []int64{p.f.a1, 999999} {
		res, body = p.get(p.pupilsOf(cohort) + "new")
		expectStatus(t, res, body, http.StatusNotFound, "")
		res, body = p.post(p.pupilsOf(cohort)+"new", newPupilForm("Nama Rekaan", p.f.schoolOne))
		expectStatus(t, res, body, http.StatusNotFound, "")
	}

	// A School id in the form is checked against the ones the caller may add to.
	for name, c := range map[string]struct {
		who    *site
		school int64
	}{
		"another teacher's School":     {p.teacher, p.f.schoolTwo},
		"a School with no teacher":     {p.site, lonely},
		"a School that does not exist": {p.site, 999999},
		"no School":                    {p.teacher, 0},
	} {
		res, body := c.who.post(add, newPupilForm("Nama Rekaan", c.school))
		if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, "Choose a school") {
			t.Errorf("%s: %d, want 422", name, res.StatusCode)
		}
	}
	_, body = p.teacher.get(add)
	expectAll(t, body, "SMK Rekaan Satu")
	expectNone(t, body, "SMK Rekaan Dua", "SMK Tiada Guru")
	_, body = p.get(add)
	expectAll(t, body, "SMK Rekaan Satu", "SMK Rekaan Dua")
	expectNone(t, body, "SMK Tiada Guru")

	if after := p.everything(); after != before {
		t.Errorf("a refused request changed something:\n%s\n%s", before, after)
	}

	// The list: each teacher their own School's pupils, the Admin all.
	list := "/my-cohorts/" + id(p.f.x)
	res, body = p.teacher.get(list)
	expectStatus(t, res, body, http.StatusOK, "Aiman Rekaan")
	expectNone(t, body, "Balqis Contoh")
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Error("the list may be kept by a browser")
	}
	_, body = p.other.get(list)
	expectAll(t, body, "Balqis Contoh")
	expectNone(t, body, "Aiman Rekaan")
	_, body = p.get(list)
	expectAll(t, body, "Aiman Rekaan", "Balqis Contoh")
	_, body = p.away.get("/my-cohorts/" + id(p.f.y))
	expectNone(t, body, "Aiman Rekaan", "Balqis Contoh")
	// An Admin who is also a teacher still sees all.
	p.invite(p.f.x, "Abah", "admin@example.com", "monitoring_teacher", p.f.schoolTwo)
	_, body = p.get(list)
	expectAll(t, body, "Aiman Rekaan", "Balqis Contoh")

	// A removed role stops at the next request.
	p.posted("/admin/grants/"+id(grantOne)+"/remove", confirming)
	for _, path := range []string{list, add, p.pupilPath(mine), p.pupilPath(mine) + "/edit", p.pupilPath(theirs)} {
		res, body := p.teacher.get(path)
		expectStatus(t, res, body, http.StatusNotFound, "")
	}
	res, body = p.teacher.post(p.pupilPath(mine)+"/edit", editedForm("Nama Ditukar"))
	expectStatus(t, res, body, http.StatusNotFound, "")
	res, body = p.teacher.post(add, newPupilForm("Nama Rekaan", p.f.schoolOne))
	expectStatus(t, res, body, http.StatusNotFound, "")
	// The pupils stay with the School, for its next teacher.
	p.invite(p.f.x, "Guru Baharu", "teacher4@example.com", "monitoring_teacher", p.f.schoolOne)
	res, body = p.accept("teacher4@example.com").get(p.pupilPath(mine))
	expectStatus(t, res, body, http.StatusOK, "Aiman Rekaan")
}

// holding is every table that has a row with word in any column.
func (p pupilSite) holding(word string) []string {
	p.t.Helper()
	var found []string
	var tables string
	if err := p.db.QueryRow(`SELECT string_agg(quote_ident(tablename), ',' ORDER BY tablename) FROM pg_tables WHERE schemaname = current_schema()`).Scan(&tables); err != nil {
		p.t.Fatal(err)
	}
	for _, table := range strings.Split(tables, ",") {
		if p.number(`SELECT count(*) FROM `+table+` t WHERE strpos(lower(t::text), lower($1)) > 0`, word) > 0 {
			found = append(found, table)
		}
	}
	return found
}

func TestErasingLeavesNothingOfThePupil(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	kept := p.addPupil(p.teacher, p.f.schoolOne, "Murid Kekal")
	p.run(`ALTER TABLE pupils ALTER COLUMN id RESTART WITH 987654`)
	const name, class, note = "Zzyqx Tiadaduanya", "Kelas Wvxq", "Catatan Qjzv"
	gone := p.addPupil(p.teacher, p.f.schoolOne, name)
	if gone != 987654 {
		t.Fatalf("pupil id %d", gone)
	}
	p.teacher.posted(p.pupilPath(gone)+"/edit", editedForm(name, "class", class, "research", "yes"))
	p.run(`INSERT INTO pupil_days VALUES ($1, 1, 'late')`, gone)
	p.run(`INSERT INTO pupil_reports (pupil_id, number, note, action, submitted_at) VALUES ($1, 1, $2, $2, now())`, gone, note)
	p.run(`INSERT INTO pupil_report_indicators SELECT $1, 1, id, false, $2 FROM indicators`, gone, note)
	// The lines part 2 writes.
	p.run(`INSERT INTO change_history (actor_id, action, entity, entity_id, before, after) VALUES
		(1, 'create', 'pupil_day', $1, NULL, '{"day": 1, "mark": "late"}'),
		(1, 'update', 'pupil_report', $1, jsonb_build_object('note', $2::text), jsonb_build_object('note', $2::text))`, gone, note)
	// Errors on the pupil's addresses are logged, without saying whose.
	p.run(`CREATE FUNCTION refuse_history() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'refused'; END $$`)
	p.run(`CREATE TRIGGER refuse_history BEFORE INSERT ON change_history FOR EACH ROW EXECUTE FUNCTION refuse_history()`)
	for _, as := range []string{id(gone), "%2B" + id(gone)} {
		res, body := p.post(p.pupilsOf(p.f.x)+as+"/edit", editedForm("Lain"))
		expectStatus(t, res, body, http.StatusInternalServerError, "")
	}
	res, body := p.post(p.pupilPath(gone)+"/erase", erasing("A6M-987654"))
	expectStatus(t, res, body, http.StatusInternalServerError, "")
	if n := p.number(`SELECT count(*) FROM pupils WHERE id = $1`, gone); n != 1 {
		t.Fatal("the pupil was erased without the history line")
	}
	p.run(`DROP TRIGGER refuse_history ON change_history`)
	if n := p.number(`SELECT count(*) FROM system_log WHERE path = $1`, p.pupilsOf(p.f.x)+"{pupil}/edit"); n != 2 {
		t.Errorf("%d redacted log lines, want 2", n)
	}

	// The search finds them while they are there.
	for word, tables := range map[string][]string{
		name:     {"pupils"},
		class:    {"pupils"},
		note:     {"change_history", "pupil_report_indicators", "pupil_reports"},
		"987654": {"change_history", "pupil_days", "pupil_report_indicators", "pupil_reports", "pupils"},
	} {
		if got := p.holding(word); !slices.Equal(got, tables) {
			t.Errorf("before erasing %q is in %v, want %v", word, got, tables)
		}
	}
	lines := p.number(`SELECT count(*) FROM change_history`)
	mine := p.number(`SELECT count(*) FROM change_history WHERE entity_id = $1 AND entity LIKE 'pupil%'`, gone)

	path := p.pupilPath(gone) + "/erase"
	res, body = p.get(path)
	expectStatus(t, res, body, http.StatusOK, name)
	expectAll(t, body, "A6M-987654", "cannot be undone")
	for label, c := range map[string]struct {
		form url.Values
		want string
	}{
		"another code":  {erasing("A6M-001"), "does not match"},
		"no code":       {erasing(""), "does not match"},
		"no date":       {url.Values{"code": {"A6M-987654"}}, "date consent was withdrawn"},
		"a future date": {url.Values{"code": {"A6M-987654"}, "withdrawn_on": {"2027-03-16"}}, "date consent was withdrawn"},
		"year nought":   {url.Values{"code": {"A6M-987654"}, "withdrawn_on": {"0000-01-01"}}, "date consent was withdrawn"},
	} {
		res, body := p.post(path, c.form)
		if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, c.want) {
			t.Errorf("%s: %d, want 422 with %q", label, res.StatusCode, c.want)
		}
	}
	res, body = p.post(path, erasing(" a6m-987654 "))
	expectRedirect(t, res, body, "/my-cohorts/"+id(p.f.x)+"?erased=1")

	for _, word := range []string{name, "Zzyqx", class, note, "987654"} {
		if got := p.holding(word); got != nil {
			t.Errorf("after erasing %q is still in %v", word, got)
		}
	}
	if n := p.number(`SELECT (SELECT count(*) FROM pupil_days) + (SELECT count(*) FROM pupil_reports) + (SELECT count(*) FROM pupil_report_indicators)`); n != 0 {
		t.Errorf("%d rows of the pupil are left", n)
	}
	if n := p.number(`SELECT count(*) FROM change_history WHERE entity LIKE 'pupil%' AND entity_id = 0 AND before IS NULL AND after IS NULL`); n != mine {
		t.Errorf("%d emptied lines, want %d", n, mine)
	}
	if n := p.number(`SELECT count(*) FROM change_history WHERE action = 'delete' AND entity = 'pupil' AND entity_id = 0
		AND before = '{"withdrawn_on": "2027-03-10"}' AND after IS NULL AND actor_id = $1`, p.accountID("admin@example.com")); n != 1 {
		t.Error("no line says that a pupil was erased")
	}
	if p.number(`SELECT count(*) FROM change_history`) != lines+1 {
		t.Error("lines were added or lost")
	}
	// The other pupil's lines are untouched.
	if n := p.number(`SELECT count(*) FROM change_history WHERE entity = 'pupil' AND entity_id = $1 AND after IS NOT NULL`, kept); n != 1 {
		t.Error("another pupil's line went")
	}
	for _, path := range []string{p.pupilPath(gone), path} {
		res, body = p.get(path)
		expectStatus(t, res, body, http.StatusNotFound, "")
	}
	res, body = p.post(path, erasing("A6M-987654"))
	expectStatus(t, res, body, http.StatusNotFound, "")
	_, body = p.get("/my-cohorts/" + id(p.f.x) + "?erased=1")
	expectAll(t, body, "have been erased", "Murid Kekal")
	expectNone(t, body, "Zzyqx")

	_, body = p.get("/admin/changes")
	expectAll(t, body, "Deleted: Pupil (erased)", "Added: Day marks (erased)", "Changed: Pupil report (erased)", "Consent withdrawn: 10 March 2027")
	expectNone(t, body, "987654", "Zzyqx", "changes.")
	_, body = p.getAsking("/admin/changes?kind=pupil", "ms")
	expectAll(t, body, "Dipadam: Murid (dipadam)")
}

func TestTheHistoryLetsOnlyAnErasedPupilsLinesBeEmptied(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	pupil := p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	line := p.number(`SELECT id FROM change_history WHERE entity = 'pupil'`)
	school := p.number(`SELECT id FROM change_history WHERE entity = 'school' ORDER BY id LIMIT 1`)
	p.run(`INSERT INTO change_history (actor_id, action, entity, entity_id, before) VALUES (1, 'delete', 'pupil', 0, '{"withdrawn_on": "2027-03-10"}')`)
	erasure := p.number(`SELECT max(id) FROM change_history`)
	const empty = `UPDATE change_history SET before = NULL, after = NULL, entity_id = 0 WHERE id = `
	refused := func(why, query string) {
		t.Helper()
		if _, err := p.db.Exec(query); err == nil {
			t.Errorf("%s was accepted: %s", why, query)
		}
	}
	refused("emptying a pupil who is there", empty+id(line))
	p.run(`DELETE FROM pupils WHERE id = $1`, pupil)
	refused("emptying a School's line", empty+id(school))
	refused("emptying the line of the erasure", empty+id(erasure))
	for _, also := range []string{"actor_id = 99", "at = now() + interval '1 day'", "action = 'update'", "entity = 'pupil_day'", "id = DEFAULT"} {
		refused("changing more", `UPDATE change_history SET before = NULL, after = NULL, entity_id = 0, `+also+` WHERE id = `+id(line))
	}
	for _, set := range []string{"before = NULL", "after = NULL", "entity_id = 0", "before = NULL, after = NULL", "before = NULL, entity_id = 0",
		"before = NULL, after = NULL, entity_id = 5", "before = NULL, after = 'null', entity_id = 0", "before = NULL, after = '{}', entity_id = 0"} {
		refused("another change", `UPDATE change_history SET `+set+` WHERE id = `+id(line))
	}
	refused("deleting", `DELETE FROM change_history WHERE id = `+id(line))
	refused("truncating", `TRUNCATE change_history`)
	refused("updating every line", `UPDATE change_history SET before = NULL, after = NULL, entity_id = 0`)
	p.run(empty + id(line))
	refused("emptying twice", empty+id(line))
}

func TestAPupilIsSavedOnlyWithTheGuardiansConsent(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	add := p.pupilsOf(p.f.x) + "new"
	form := func(more ...string) url.Values {
		f := newPupilForm("Zzyqx Rekaan", p.f.schoolOne)
		for i := 0; i+1 < len(more); i += 2 {
			f.Set(more[i], more[i+1])
		}
		return f
	}
	_, body := p.teacher.get(add)
	expectAll(t, body, `name="consent"`, `name="research" value="yes">`, `name="from_day" value="1"`, `max="2027-03-15"`, "Version 1")
	for name, bad := range map[string]url.Values{
		"no consent":      form("consent", ""),
		"no date":         form("consent_on", ""),
		"a future date":   form("consent_on", "2027-03-16"),
		"year nought":     form("consent_on", "0000-01-01"),
		"no such form":    form("consent_form", "9"),
		"an unticked box": {"name": {"Zzyqx Rekaan"}, "school_id": {id(p.f.schoolOne)}, "starts_on": {"2027-03-01"}},
	} {
		res, body := p.teacher.post(add, bad)
		if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, "Nothing has been saved") {
			t.Errorf("%s: %d, want 422", name, res.StatusCode)
		}
		expectNone(t, body, "Zzyqx", "6 Bestari")
	}
	for name, c := range map[string]struct {
		form url.Values
		want string
	}{
		"a blank name":   {form("name", "  "), "name"},
		"a long name":    {form("name", strings.Repeat("a", 101)), "up to 100"},
		"a long class":   {form("class", strings.Repeat("a", 41)), "up to 40"},
		"first day 0":    {form("from_day", "0"), "first day"},
		"first day 91":   {form("from_day", "91"), "first day"},
		"first day word": {form("from_day", "x"), "first day"},
	} {
		res, body := p.teacher.post(add, c.form)
		if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, c.want) {
			t.Errorf("%s: %d, want 422 with %q", name, res.StatusCode, c.want)
		}
	}
	if n := p.number(`SELECT (SELECT count(*) FROM pupils) + (SELECT count(*) FROM change_history WHERE entity = 'pupil')`); n != 0 {
		t.Fatalf("%d rows after refusals", n)
	}

	// Today in Malaysia, just after midnight there, while UTC is still the day before.
	p.application.SetClock(func() time.Time { return time.Date(2027, time.March, 14, 16, 30, 0, 0, time.UTC) })
	p.teacher.posted(add, form("consent_on", "2027-03-15", "from_day", "15", "name", strings.Repeat("a", 100), "class", ""))
	if n := p.number(`SELECT count(*) FROM pupils WHERE from_day = 15 AND NOT consent_research AND class = '' AND consent_on = '2027-03-15' AND left_day IS NULL`); n != 1 {
		t.Fatal("the pupil was not saved as typed")
	}
	// On Day 1 no first day is asked, and one sent is not taken.
	p.onDay(1)
	_, body = p.teacher.get(add)
	expectNone(t, body, `name="from_day"`)
	p.teacher.posted(add, form("from_day", "40", "research", "yes"))
	if n := p.number(`SELECT count(*) FROM pupils WHERE from_day = 1 AND consent_research`); n != 1 {
		t.Fatal("a first day was taken on Day 1")
	}
}

func TestTheHistoryOfAPupilHasNoNameOrClass(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	pupil := p.addPupil(p.teacher, p.f.schoolOne, "Zzyqx Rekaan")
	edit := p.pupilPath(pupil) + "/edit"
	same := editedForm("Zzyqx Rekaan")
	p.teacher.posted(edit, same)
	updates := func() int64 {
		return p.number(`SELECT count(*) FROM change_history WHERE entity = 'pupil' AND action = 'update'`)
	}
	if updates() != 0 {
		t.Fatal("an edit that changes nothing was recorded")
	}
	p.teacher.posted(edit, editedForm("Qjzv Contoh"))
	if n := p.number(`SELECT count(*) FROM change_history WHERE action = 'update' AND entity_id = $1 AND after->>'name_changed' = 'true' AND NOT after ? 'class_changed'`, pupil); n != 1 {
		t.Fatal("a change of the name alone left no line")
	}
	p.teacher.posted(edit, editedForm("Qjzv Contoh", "class", "Kelas Wvxq"))
	if n := p.number(`SELECT count(*) FROM change_history WHERE action = 'update' AND after->>'class_changed' = 'true' AND NOT after ? 'name_changed'`); n != 1 {
		t.Fatal("a change of the class alone left no line")
	}
	p.teacher.posted(edit, editedForm("Qjzv Contoh", "class", "Kelas Wvxq", "research", "yes", "from_day", "3", "left_day", "40"))
	if n := p.number(`SELECT count(*) FROM change_history h WHERE h::text ~* 'zzyqx|qjzv|wvxq|bestari'`); n != 0 {
		t.Errorf("%d lines hold a name or class", n)
	}
	_, body := p.get("/admin/changes?kind=pupil")
	expectAll(t, body, "Added: Pupil “A6M-001”", "Changed: Pupil “A6M-001”", "Name changed: Yes", "Class changed: Yes",
		"Research allowed: No", "Research allowed: Yes", "First day: 3", "Last day: 40", "Consent received: 20 February 2027",
		"SMK Rekaan Satu", "Kohort Empat")
	expectNone(t, body, "Zzyqx", "Qjzv", "Wvxq", "changes.")

	// Not saved when the history cannot be.
	p.run(`CREATE FUNCTION refuse_history() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'refused'; END $$`)
	p.run(`CREATE TRIGGER refuse_history BEFORE INSERT ON change_history FOR EACH ROW EXECUTE FUNCTION refuse_history()`)
	before := p.everything()
	for path, form := range map[string]url.Values{p.pupilsOf(p.f.x) + "new": newPupilForm("Lain", p.f.schoolOne), edit: editedForm("Lain")} {
		res, body := p.teacher.post(path, form)
		expectStatus(t, res, body, http.StatusInternalServerError, "")
	}
	if after := p.everything(); after != before {
		t.Errorf("something was saved without its history:\n%s\n%s", before, after)
	}
}

func TestNewFirstAndLastDaysRemoveMissedMarksAndKeepFilledOnes(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 46)
	pupil := p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	// The Admin moves the days, since some are in Book 1, which closed on Day 37.
	edit := p.pupilPath(pupil) + "/edit"
	p.run(`INSERT INTO pupil_days VALUES ($1, 5, 'missed'), ($1, 10, 'on_day'), ($1, 20, 'late'), ($1, 45, 'on_day'), ($1, 46, 'missed')`, pupil)
	p.run(`INSERT INTO pupil_reports (pupil_id, number, note, submitted_at) VALUES ($1, 1, 'Catatan', now())`, pupil)
	_, body := p.teacher.get(edit)
	expectAll(t, body, "Missed marks before the first day or after the last day are removed.")
	_, body = p.teacher.get(p.pupilsOf(p.f.x) + "new")
	expectNone(t, body, "are removed")

	// An On the day or Late mark outside refuses, names the days, and removes no Missed mark either.
	before := p.everything()
	for name, c := range map[string]struct{ from, left, want string }{
		"before":            {"11", "", "Look at these days: 10."},
		"after":             {"1", "19", "Look at these days: 20, 45."},
		"last before first": {"10", "9", "The first day is from 1 to 90"},
	} {
		res, body := p.post(edit, editedForm("Aiman Rekaan", "from_day", c.from, "left_day", c.left))
		if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, c.want) {
			t.Errorf("%s: %d, want 422 with %q", name, res.StatusCode, c.want)
		}
	}
	if after := p.everything(); after != before {
		t.Fatalf("a refused change saved something:\n%s\n%s", before, after)
	}

	// Left on Day 45 and marked Missed on Day 46; and joined on Day 10. The submitted report of Days 1 to 7 stays.
	report := func() string {
		var row string
		if err := p.db.QueryRow(`SELECT to_jsonb(x) FROM pupil_reports x WHERE number = 1`).Scan(&row); err != nil {
			t.Fatal(err)
		}
		return row
	}
	sent := report()
	p.posted(edit, editedForm("Aiman Rekaan", "from_day", "10", "left_day", "45"))
	if n := p.number(`SELECT count(*) FROM pupil_days WHERE day IN (10, 20, 45)`); n != 3 || p.number(`SELECT count(*) FROM pupil_days`) != 3 {
		t.Fatalf("marks left:\n%s", p.marks())
	}
	if n := p.number(`SELECT count(*) FROM change_history WHERE entity = 'pupil_day' AND action = 'delete' AND entity_id = $1
		AND before->>'day' IN ('5', '46') AND before->>'mark' = 'missed' AND after IS NULL`, pupil); n != 2 {
		t.Fatalf("%d lines for the removed marks, want 2", n)
	}
	if got := report(); got != sent {
		t.Errorf("the report changed:\n%s\n%s", sent, got)
	}
	_, body = p.get("/admin/changes?kind=pupil_day")
	expectAll(t, words(body), "Deleted: Day marks “A6M-001” Day: 5 Mark: Missed", "Deleted: Day marks “A6M-001” Day: 46 Mark: Missed")

	// With both unchanged, anything else can still be edited.
	p.run(`INSERT INTO pupil_days VALUES ($1, 80, 'late')`, pupil)
	p.teacher.posted(edit, editedForm("Aiman Contoh", "from_day", "10", "left_day", "45"))
	_, body = p.teacher.get(p.pupilPath(pupil))
	expectAll(t, body, "Left", "First day: 10", "Last day: 45")

	// A submitted report that is now outside the pupil's days is not counted.
	other := p.addPupil(p.teacher, p.f.schoolOne, "Balqis Contoh")
	p.run(`INSERT INTO pupil_reports (pupil_id, number, submitted_at) VALUES ($1, 8, now())`, other) // Days 45 to 51
	p.teacher.posted(p.pupilPath(other)+"/edit", editedForm("Balqis Contoh", "left_day", "40"))
	_, body = p.teacher.get("/my-cohorts/" + id(p.f.x))
	expectAll(t, body, "0 submitted, 0 draft, 1 not complete")

	// A Missed mark stays when its removal cannot be recorded.
	p.run(`INSERT INTO pupil_days VALUES ($1, 46, 'missed')`, pupil)
	p.refuseHistory()
	res, body := p.teacher.post(edit, editedForm("Aiman Contoh", "from_day", "10", "left_day", "44"))
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Look at these days: 45, 80.")
	p.run(`DELETE FROM pupil_days WHERE day IN (45, 80)`)
	res, body = p.teacher.post(edit, editedForm("Aiman Contoh", "from_day", "10", "left_day", "44"))
	expectStatus(t, res, body, http.StatusInternalServerError, "")
	if n := p.number(`SELECT count(*) FROM pupil_days WHERE day = 46`); n != 1 {
		t.Error("the mark went without its line of the history")
	}
}

func TestAPupilFormMadeForAnotherStartDateIsRefused(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	pupil := p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	add, edit := p.pupilsOf(p.f.x)+"new", p.pupilPath(pupil)+"/edit"
	for _, path := range []string{add, edit} {
		_, body := p.teacher.get(path)
		expectAll(t, body, `name="starts_on" value="2027-03-01"`)
	}
	p.run(`UPDATE cohorts SET starts_on = '2027-03-02' WHERE id = $1`, p.f.x)
	before := p.everything()
	for path, form := range map[string]url.Values{add: newPupilForm("Balqis Contoh", p.f.schoolOne), edit: editedForm("Aiman Contoh", "left_day", "10")} {
		res, body := p.teacher.post(path, form)
		expectStatus(t, res, body, http.StatusUnprocessableEntity, "The start date has changed, open the page again.")
		// Sending the same page again is refused again.
		expectAll(t, body, `name="starts_on" value="2027-03-01"`)
	}
	if after := p.everything(); after != before {
		t.Errorf("something was saved:\n%s\n%s", before, after)
	}
}

func TestAddingAPupilWaitsForTheStartDate(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	commit := p.hold(`SELECT 1 FROM cohorts WHERE id = `+id(p.f.x)+` FOR UPDATE`,
		`UPDATE cohorts SET starts_on = '2027-03-02' WHERE id = `+id(p.f.x))
	saved := p.whileBlocked(func() *http.Response {
		res, _ := p.teacher.post(p.pupilsOf(p.f.x)+"new", newPupilForm("Aiman Rekaan", p.f.schoolOne))
		return res
	})
	commit()
	if got := saved(); got != http.StatusUnprocessableEntity {
		t.Fatalf("the save = %d, want 422", got)
	}
	if n := p.number(`SELECT count(*) FROM pupils`); n != 0 {
		t.Fatalf("%d pupils were added for the old start date", n)
	}
}

func TestTheStartDateStaysOnceAPupilHasRecords(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	pupil := p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	path := "/admin/cohorts/" + id(p.f.x)
	move := func(day, name string) (*http.Response, string) {
		return p.post(path, cohortForm("", name, day, ""))
	}
	p.run(`INSERT INTO pupil_reports (pupil_id, number) VALUES ($1, 0)`, pupil) // the baseline comes before Day 1
	res, body := move("2027-03-02", "Kohort Empat")
	expectStatus(t, res, body, http.StatusSeeOther, "")
	for name, q := range map[string]string{
		"a day mark":     `INSERT INTO pupil_days VALUES ($1, 1, 'on_day')`,
		"a draft report": `INSERT INTO pupil_reports (pupil_id, number) VALUES ($1, 15)`,
	} {
		p.run(q, pupil)
		res, body = move("2027-03-03", "Kohort Empat")
		if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, "start date cannot change") {
			t.Errorf("%s: %d, want 422", name, res.StatusCode)
		}
		res, body = move("2027-03-02", "Nama Baharu "+name) // the rest can still be changed
		expectStatus(t, res, body, http.StatusSeeOther, "")
		p.run(`DELETE FROM pupil_days`)
		p.run(`DELETE FROM pupil_reports WHERE number > 0`)
	}

	// A mark being written while the date is changed: the change waits for it, and then refuses.
	tx, err := p.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO pupil_days VALUES ($1, 1, 'on_day')`, pupil); err != nil {
		t.Fatal(err)
	}
	res, body = waitingFor(t, tx.Commit, func() (*http.Response, string) { return move("2027-03-04", "Kohort Empat") })
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "start date cannot change")
	if n := p.number(`SELECT count(*) FROM cohorts WHERE id = $1 AND starts_on = '2027-03-02'`, p.f.x); n != 1 {
		t.Fatal("the date moved")
	}
}

// waitingFor sends a request while another transaction holds what it needs, checks that it waits, then commits that one
// and returns the answer.
func waitingFor(t *testing.T, commit func() error, send func() (*http.Response, string)) (*http.Response, string) {
	t.Helper()
	type answer struct {
		res  *http.Response
		body string
	}
	done := make(chan answer, 1)
	go func() {
		res, body := send()
		done <- answer{res, body}
	}()
	select {
	case a := <-done:
		t.Errorf("did not wait: %d", a.res.StatusCode)
		return a.res, a.body
	case <-time.After(500 * time.Millisecond):
	}
	if err := commit(); err != nil {
		t.Fatal(err)
	}
	a := <-done
	return a.res, a.body
}

func TestTwoSavesOfOnePupilFollowEachOther(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	pupil := p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	edit := p.pupilPath(pupil) + "/edit"
	hold := func(queries ...string) (commit func() error) {
		t.Helper()
		tx, err := p.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = tx.Rollback() })
		for _, q := range append([]string{`SELECT 1 FROM pupils WHERE id = ` + id(pupil) + ` FOR UPDATE`}, queries...) {
			if _, err := tx.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		return tx.Commit
	}

	// An edit reads what the one before it saved.
	res, body := waitingFor(t, hold(`UPDATE pupils SET from_day = 5`), func() (*http.Response, string) {
		return p.teacher.post(edit, editedForm("Aiman Rekaan", "from_day", "9"))
	})
	expectStatus(t, res, body, http.StatusSeeOther, "")
	if n := p.number(`SELECT count(*) FROM change_history WHERE action = 'update' AND before->>'from_day' = '5' AND after->>'from_day' = '9'`); n != 1 {
		t.Error("the history's old value is not the one that was replaced")
	}

	// Erasing waits for a save, and empties the line that save wrote.
	res, body = waitingFor(t, hold(`INSERT INTO change_history (actor_id, action, entity, entity_id, after) VALUES (1, 'create', 'pupil_day', `+id(pupil)+`, '{"day": 1}')`),
		func() (*http.Response, string) { return p.post(p.pupilPath(pupil)+"/erase", erasing("A6M-001")) })
	expectStatus(t, res, body, http.StatusSeeOther, "")
	if n := p.number(`SELECT count(*) FROM change_history WHERE entity LIKE 'pupil%' AND entity_id <> 0`); n != 0 {
		t.Errorf("%d lines of the erased pupil are left", n)
	}

	// A save that waited for an erasure finds nothing, and writes nothing.
	pupil = p.addPupil(p.teacher, p.f.schoolOne, "Balqis Contoh")
	edit = p.pupilPath(pupil) + "/edit"
	lines := p.number(`SELECT count(*) FROM change_history`)
	res, body = waitingFor(t, hold(`DELETE FROM pupils WHERE id = `+id(pupil)), func() (*http.Response, string) {
		return p.teacher.post(edit, editedForm("Nama Ditukar"))
	})
	expectStatus(t, res, body, http.StatusNotFound, "")
	if p.number(`SELECT count(*) FROM change_history`) != lines {
		t.Error("a line was written for an erased pupil")
	}
}

func TestACohortOrSchoolWithPupilsIsNotDeleted(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	for path, why := range map[string]string{
		"/admin/cohorts/" + id(p.f.x) + "/delete":         "This cohort has pupils",
		"/admin/schools/" + id(p.f.schoolOne) + "/delete": "This school has pupils",
	} {
		res, body := p.post(path, confirming)
		expectStatus(t, res, body, http.StatusConflict, why)
	}
}

func TestThePupilPagesShowWhereEachReportStands(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 0)
	list := "/my-cohorts/" + id(p.f.x)
	res, body := p.teacher.get(list)
	expectStatus(t, res, body, http.StatusOK, "No pupils yet.")
	expectAll(t, body, "Add pupil")

	first := p.addPupil(p.teacher, p.f.schoolOne, "Aiman <b>Rekaan</b>")
	second := p.addPupil(p.teacher, p.f.schoolOne, "Balqis Contoh")
	p.run(`INSERT INTO pupil_reports (pupil_id, number, observed_from, assessed_on, submitted_at) VALUES ($1, 0, '2027-02-01', '2027-02-02', now())`, first)
	_, body = p.teacher.get(list)
	expectAll(t, body, "Aiman &lt;b&gt;Rekaan&lt;/b&gt;", "Balqis Contoh", "A6M-001", "A6M-002", "6 Bestari", "Recorded",
		"Character baseline", "1 of 2 submitted", "Week 1 report", "Next: Week 1, Day 7")
	expectNone(t, body, "<b>Rekaan", "pupils.")

	p.onDay(8)
	p.run(`INSERT INTO pupil_days VALUES ($1, 8, 'on_day')`, first)
	p.run(`INSERT INTO pupil_reports (pupil_id, number, submitted_at) VALUES ($1, 1, now()), ($1, 2, now())`, first)
	p.run(`INSERT INTO pupil_reports (pupil_id, number) VALUES ($1, 2)`, second)
	_, body = p.teacher.get(list)
	expectAll(t, body, "Day 8 · Book 1", "Day 8: 1 of 2 pupils marked", "Week 2 report", "1 submitted, 1 draft, 0 not complete", "Next: Week 2, Day 14")

	// One who has left is listed last and counted on no day after.
	p.run(`UPDATE pupils SET left_day = 7 WHERE id = $1`, first)
	_, body = p.teacher.get(list)
	expectAll(t, body, "Left", "Day 8: 0 of 1 pupils marked")
	if strings.Index(body, "Balqis Contoh") > strings.Index(body, "Aiman &lt;b&gt;") {
		t.Error("the pupil who left is not listed last")
	}
	p.run(`UPDATE pupils SET left_day = NULL`)

	for day, wants := range map[int][]string{
		29: {"Book 1 closing report", "Next: Book 1 closing, Day 30"},
		31: {"Day 31 · Book 2", "Week 1 report", "Next: Week 1, Day 37"},
		90: {"Day 90: 0 of 2", "Book 3 closing report", "Every report day has passed."},
		91: {"Ended", "Day 90: 0 of 2"},
		98: {"Incomplete"},
	} {
		p.onDay(day)
		_, body = p.teacher.get(list)
		expectAll(t, body, wants...)
	}
	p.run(`INSERT INTO pupil_reports (pupil_id, number, submitted_at) SELECT $1, n, now() FROM generate_series(3, 15) n`, first)
	p.onDay(98)
	_, body = p.teacher.get(list)
	expectAll(t, body, "Completed")

	p.onDay(15)
	p.run(`DELETE FROM pupil_reports WHERE number > 2`)
	page := p.pupilPath(first)
	_, body = p.teacher.get(page)
	expectAll(t, body, "Report schedule", "12 weekly reports", "Book 1", "Book 2", "Book 3", "Weekly 4", "Book 3 closing",
		"Days 29 to 30", "Day 88", "14 Mar", "until 6 April 2027", "until 5 June 2027", "Submitted", "Open", "Not yet",
		"received on 20 February 2027, form version 1", "Not allowed for research", "tell the Admin", `href="`+page+`/edit"`)
	expectNone(t, body, page+"/erase", "pupils.", "Overdue")
	_, body = p.get(page)
	expectAll(t, body, `href="`+page+`/erase"`)
	expectNone(t, body, "tell the Admin")
	_, body = p.teacher.get(p.pupilPath(second))
	expectAll(t, body, "Overdue")
	_, body = p.teacher.getAsking(page, "ms")
	expectAll(t, body, "Jadual laporan", "Penilaian karakter awal", "Buku 1", "Mingguan 1", "Penutup Buku 1", "Dihantar", "Belum tiba", "maklumkan kepada Admin")
	expectNone(t, body, "pupils.")
	_, body = p.teacher.getAsking(list, "ms")
	expectAll(t, body, "Tambah murid", "Tanda hari", "Hari 15", "Jadual 15 laporan", "Persetujuan penjaga", "Direkodkan")
	expectNone(t, body, "pupils.")
	_, body = p.teacher.getAsking(page+"/edit", "ms")
	expectAll(t, body, "Sunting murid", "Persetujuan penjaga", "Maklumat murid")
	_, body = p.getAsking(page+"/erase", "ms")
	expectAll(t, body, "Padam data murid?", "Taip kod murid")

	// The Admin reaches the list from the Cohort's page.
	_, body = p.get("/admin/cohorts/" + id(p.f.x))
	expectAll(t, body, `href="`+list+`"`)
	_, body = p.get("/admin/cohorts/" + id(p.f.a1))
	expectNone(t, body, `href="/my-cohorts/`+id(p.f.a1)+`"`)
}

func TestThePupilMigrationGoesDownAndUpAgain(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	if n := p.number(`SELECT count(*) FROM indicators WHERE rubric_version = 1`); n != 5 {
		t.Fatalf("%d indicators", n)
	}
	ctx := context.Background()
	if err := app.MigrateDownTo(ctx, p.db, 186); err != nil {
		t.Fatal(err)
	}
	if n := p.number(`SELECT count(*) FROM pg_tables WHERE schemaname = current_schema()
		AND tablename IN ('pupils', 'pupil_days', 'indicators', 'pupil_reports', 'pupil_report_indicators')`); n != 0 {
		t.Fatalf("%d tables left after Down", n)
	}
	// Nothing of the pupil stays where it could no longer be erased, and the history is as M1 left it.
	if n := p.number(`SELECT count(*) FROM change_history WHERE entity = 'pupil' AND (before IS NOT NULL OR after IS NOT NULL OR entity_id <> 0)`); n != 0 {
		t.Errorf("%d pupil lines kept their values", n)
	}
	for _, q := range []string{`UPDATE change_history SET before = NULL, after = NULL, entity_id = 0`, `DELETE FROM change_history`, `TRUNCATE change_history`} {
		if _, err := p.db.Exec(q); err == nil {
			t.Errorf("%s was accepted", q)
		}
	}
	if err := app.MigrateUp(ctx, p.db); err != nil {
		t.Fatal(err)
	}
	p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
}

// What a teacher may not do in the day and report forms, they may not do by moving the pupil's days either.
func TestATeacherCannotMoveAPupilsDaysOverWhatIsSettled(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	const why = "only the Admin can set them"
	late := p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	p.teacher.posted(p.pupilPath(late)+"/edit", editedForm("Aiman Rekaan", "from_day", "3"))
	p.markDays(late, 3, 7, "on_day")
	p.teacher.posted(p.report(late, 1), reportForm("submit", "yes"))
	p.rejected(p.teacher, p.pupilPath(late)+"/edit", editedForm("Aiman Rekaan", "from_day", "1"), why)
	// Leaving from a day no report covers yet is the teacher's to record.
	p.teacher.posted(p.pupilPath(late)+"/edit", editedForm("Aiman Rekaan", "from_day", "3", "left_day", "12"))

	unmarked := p.addPupil(p.teacher, p.f.schoolOne, "Balqis Rekaan")
	p.onDay(38) // Book 1 closed on Day 37
	p.rejected(p.teacher, p.pupilPath(unmarked)+"/edit", editedForm("Balqis Rekaan", "from_day", "31"), why)
	p.rejected(p.teacher, p.pupilPath(unmarked)+"/edit", editedForm("Balqis Rekaan", "left_day", "20"), why)
	p.teacher.posted(p.pupilPath(unmarked)+"/edit", editedForm("Balqis Rekaan", "left_day", "40"))
	p.posted(p.pupilPath(unmarked)+"/edit", editedForm("Balqis Rekaan", "from_day", "31"))
}

func TestAPupilsNameCanBeSeen(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 1)
	for _, name := range []string{"\u200b", "\u2060\u200e", "...", "Aiman \u202e Rekaan"} {
		res, _ := p.teacher.post(p.pupilsOf(p.f.x)+"new", newPupilForm(name, p.f.schoolOne))
		if res.StatusCode != http.StatusUnprocessableEntity || p.number(`SELECT count(*) FROM pupils`) != 0 {
			t.Errorf("the name %q = %d, want 422 and no pupil", name, res.StatusCode)
		}
	}
	p.addPupil(p.teacher, p.f.schoolOne, "கவின் A/L முருகன்")
}
