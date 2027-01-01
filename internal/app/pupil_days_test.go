package app_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

func (p pupilSite) days(cohort int64) string { return "/my-cohorts/" + id(cohort) + "/days" }

// dayForm marks Day day of a Cohort that starts on 1 March 2027; marks are pairs of a pupil ID and a mark.
func dayForm(day string, marks ...any) url.Values {
	f := url.Values{"starts_on": {"2027-03-01"}, "day": {day}}
	for i := 0; i+1 < len(marks); i += 2 {
		f.Set("mark_"+id(marks[i].(int64)), marks[i+1].(string))
	}
	return f
}

// stored is all that is stored of pupils and their history, indicators of the reports included.
func (p pupilSite) stored() string {
	p.t.Helper()
	var indicators string
	if err := p.db.QueryRow(`SELECT coalesce((SELECT jsonb_agg(to_jsonb(x) ORDER BY pupil_id, number, indicator_id)
		FROM pupil_report_indicators x)::text, '')`).Scan(&indicators); err != nil {
		p.t.Fatal(err)
	}
	return p.everything() + " " + indicators
}

// marks is the stored day marks, as "pupil:day:mark" in order.
func (p pupilSite) marks() string {
	p.t.Helper()
	var out string
	if err := p.db.QueryRow(`SELECT coalesce(string_agg(pupil_id || ':' || day || ':' || mark, ' ' ORDER BY pupil_id, day), '') FROM pupil_days`).Scan(&out); err != nil {
		p.t.Fatal(err)
	}
	return out
}

// refuseHistory makes every write of the Change history fail.
func (p pupilSite) refuseHistory() {
	p.t.Helper()
	p.run(`CREATE FUNCTION refuse_history() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'refused'; END $$`)
	p.run(`CREATE TRIGGER refuse_history BEFORE INSERT ON change_history FOR EACH ROW EXECUTE FUNCTION refuse_history()`)
}

// outsiders are the accounts that reach no pupil of Cohort x, by who they are. The visitor is not one of them.
func (p pupilSite) outsiders() map[string]*site {
	p.t.Helper()
	p.invite(p.f.a1, "Jurulatih", "trainer@example.com", "trainer", 0)
	p.inviteRep(p.f.orgA, "Wakil", "rep@example.com")
	plain := p.second()
	plain.loginAsNewLearner("Ada", "ada@example.com", password)
	return map[string]*site{"teacher of another Cohort": p.away, "trainer": p.accept("trainer@example.com"),
		"representative": p.accept("rep@example.com"), "plain account": plain}
}

func TestOnlyTheRightAccountsMarkDays(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	grantOne := p.number(`SELECT id FROM cohort_roles WHERE school_id = $1 AND cohort_id = $2`, p.f.schoolOne, p.f.x)
	refused := p.outsiders()
	mine := p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	theirs := p.addPupil(p.other, p.f.schoolTwo, "Balqis Contoh")
	p.away.posted(p.pupilsOf(p.f.y)+"new", newPupilForm("Chong Rekaan", p.f.schoolOne))
	elsewhere := p.number(`SELECT max(id) FROM pupils`)
	path := p.days(p.f.x)
	form := dayForm("15", mine, "on_day", theirs, "on_day", elsewhere, "on_day")

	before := p.stored()
	for who, c := range refused {
		res, body := c.get(path)
		_, gone := c.get(p.days(999999))
		if res.StatusCode != http.StatusNotFound || strings.ReplaceAll(body, path, p.days(999999)) != gone {
			t.Errorf("%s GET %s = %d, want what a missing cohort gets", who, path, res.StatusCode)
		}
		if res, _ := c.post(path, form); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s POST %s = %d, want 404", who, path, res.StatusCode)
		}
	}
	visitor := p.second()
	res, body := visitor.get(path)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	res, body = visitor.post(path, form)
	expectRedirect(t, res, body, "/login")
	for _, cohort := range []int64{p.f.a1, 999999} {
		res, body = p.get(p.days(cohort))
		expectStatus(t, res, body, http.StatusNotFound, "")
		res, body = p.post(p.days(cohort), form)
		expectStatus(t, res, body, http.StatusNotFound, "")
	}
	if after := p.stored(); after != before {
		t.Errorf("a refused request changed something:\n%s\n%s", before, after)
	}

	// Each teacher sees and marks their own School's pupils in this Cohort; anything else sent is ignored.
	res, body = p.teacher.get(path)
	expectStatus(t, res, body, http.StatusOK, "Aiman Rekaan")
	expectNone(t, body, "Balqis Contoh", "Chong Rekaan", "pupils.day", "days.")
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Error("the day marks may be kept by a browser")
	}
	p.teacher.posted(path, form)
	if got, want := p.marks(), id(mine)+":15:on_day"; got != want {
		t.Fatalf("marks %q, want %q", got, want)
	}
	p.other.posted(path, dayForm("15", mine, "missed", theirs, "late"))
	if got, want := p.marks(), id(mine)+":15:on_day "+id(theirs)+":15:late"; got != want {
		t.Fatalf("marks %q, want %q", got, want)
	}
	res, body = p.get(path)
	expectStatus(t, res, body, http.StatusOK, "Aiman Rekaan")
	expectAll(t, body, "Balqis Contoh")
	expectNone(t, body, "Chong Rekaan")
	p.posted(path, dayForm("14", mine, "late", theirs, "late", elsewhere, "late"))
	if n := p.number(`SELECT count(*) FROM pupil_days WHERE pupil_id = $1`, elsewhere); n != 0 {
		t.Fatal("a pupil of another Cohort was marked")
	}

	// A removed role stops at the next request.
	p.posted("/admin/grants/"+id(grantOne)+"/remove", confirming)
	before = p.stored()
	res, body = p.teacher.get(path)
	expectStatus(t, res, body, http.StatusNotFound, "")
	res, body = p.teacher.post(path, dayForm("13", mine, "missed"))
	expectStatus(t, res, body, http.StatusNotFound, "")
	if p.stored() != before {
		t.Error("a removed teacher changed something")
	}
}

func TestDayMarksAreSavedWithTheirHistory(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	one := p.addPupil(p.teacher, p.f.schoolOne, "Zzyqx Rekaan")
	two := p.addPupil(p.teacher, p.f.schoolOne, "Qjzv Contoh")
	path := p.days(p.f.x)
	lines := func() int64 { return p.number(`SELECT count(*) FROM change_history WHERE entity = 'pupil_day'`) }

	res, body := p.teacher.get(path) // today, by default
	expectStatus(t, res, body, http.StatusOK, "0 of 2 marked")
	expectAll(t, body, "Day 15", "Monday, 15 March 2027", "Not marked yet", `href="`+path+`?day=14"`, `name="day" value="15"`, `name="starts_on" value="2027-03-01"`)
	expectNone(t, body, `href="`+path+`?day=16"`, "checked")

	// A pupil without a choice stays unmarked, and what is not a mark is not one.
	res, body = p.teacher.post(path, dayForm("15", one, "on_day", two, "sick"))
	expectRedirect(t, res, body, path+"?day=15&saved=1")
	if got := p.marks(); got != id(one)+":15:on_day" {
		t.Fatalf("marks %q", got)
	}
	res, body = p.teacher.get(path + "?day=15&saved=1")
	expectStatus(t, res, body, http.StatusOK, "1 of 2 marked")
	expectAll(t, body, "Saved.", `value="on_day" checked`)
	if lines() != 1 {
		t.Fatalf("%d lines", lines())
	}
	p.teacher.posted(path, dayForm("15", one, "on_day")) // the same again changes nothing
	p.teacher.posted(path, dayForm("15"))
	if lines() != 1 || p.marks() != id(one)+":15:on_day" {
		t.Fatal("a save that changes nothing changed something")
	}
	p.teacher.posted(path, dayForm("15", one, "late", two, "missed"))
	if lines() != 3 || p.number(`SELECT count(*) FROM change_history WHERE entity = 'pupil_day' AND action = 'update' AND entity_id = $1
		AND before = '{"day": 15, "mark": "on_day"}' AND after = '{"day": 15, "mark": "late"}' AND actor_id = $2`, one, p.accountID("teacher@example.com")) != 1 {
		t.Fatal("the change of a mark has no line with its old and new values")
	}
	_, body = p.get("/admin/changes?kind=pupil_day")
	expectAll(t, body, "Added: Day marks “A6M-001”", "Changed: Day marks “A6M-001”", "Day: 15", "Mark: On the day", "Mark: Late", "Mark: Missed")
	expectNone(t, body, "Zzyqx", "Qjzv", "changes.", "on_day")

	// A pupil is marked only on their own days.
	p.run(`UPDATE pupils SET from_day = 10 WHERE id = $1`, one)
	p.run(`UPDATE pupils SET left_day = 9 WHERE id = $1`, two)
	_, body = p.teacher.get(path + "?day=9")
	expectAll(t, body, "Qjzv Contoh")
	expectNone(t, body, "Zzyqx")
	p.teacher.posted(path, dayForm("9", one, "late", two, "late"))
	if n := p.number(`SELECT count(*) FROM pupil_days WHERE day = 9 AND pupil_id = $1`, two); n != 1 {
		t.Fatal("the last day was not marked")
	}
	if n := p.number(`SELECT count(*) FROM pupil_days WHERE day = 9 AND pupil_id = $1`, one); n != 0 {
		t.Fatal("a day before the first was marked")
	}

	// Nothing is saved without its history.
	p.refuseHistory()
	before := p.stored()
	res, body = p.teacher.post(path, dayForm("14", one, "on_day"))
	expectStatus(t, res, body, http.StatusInternalServerError, "")
	if after := p.stored(); after != before {
		t.Errorf("a mark was saved without its history:\n%s\n%s", before, after)
	}
}

func TestOnlyOpenDaysCanBeMarked(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 0)
	pupil := p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	path := p.days(p.f.x)
	refused := func(who *site, day, why string) {
		t.Helper()
		before := p.stored()
		res, body := who.post(path, dayForm(day, pupil, "on_day"))
		if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, why) {
			t.Errorf("Day %s: %d, want 422 with %q", day, res.StatusCode, why)
		}
		if p.stored() != before {
			t.Errorf("Day %s: saved", day)
		}
	}
	res, body := p.teacher.get(path)
	expectStatus(t, res, body, http.StatusOK, "Day marks start on 1 March 2027")
	expectNone(t, body, `name="day"`)
	refused(p.site, "1", "has not come yet")

	p.onDay(15)
	refused(p.teacher, "16", "has not come yet")
	refused(p.site, "16", "has not come yet")
	for _, bad := range []string{"0", "91", "x", ""} {
		refused(p.site, bad, "Choose a day")
	}
	for _, bad := range []string{"16", "0", "91", "x"} {
		res, body = p.get(path + "?day=" + bad)
		expectStatus(t, res, body, http.StatusNotFound, "")
	}

	// Malaysia's midnight starts the next day while UTC is still the day before.
	p.application.SetClock(func() time.Time { return time.Date(2027, time.March, 15, 15, 59, 0, 0, time.UTC) })
	refused(p.teacher, "16", "has not come yet")
	p.application.SetClock(func() time.Time { return time.Date(2027, time.March, 15, 16, 1, 0, 0, time.UTC) })
	p.teacher.posted(path, dayForm("16", pupil, "on_day"))

	// Book 1 closes after Day 37, Book 3 after Day 97.
	p.onDay(37)
	p.teacher.posted(path, dayForm("30", pupil, "late"))
	p.onDay(38)
	refused(p.teacher, "30", "is closed")
	_, body = p.teacher.get(path + "?day=30")
	expectAll(t, body, "This pupil workbook is closed", "Late")
	expectNone(t, body, `name="day"`, "disabled checked", `type="radio"`)
	p.posted(path, dayForm("30", pupil, "missed"))
	p.teacher.posted(path, dayForm("31", pupil, "on_day"))

	p.onDay(97)
	p.teacher.posted(path, dayForm("90", pupil, "on_day"))
	_, body = p.teacher.get(path)
	expectAll(t, body, "Day 90", `type="radio"`)
	p.onDay(98)
	refused(p.teacher, "90", "is closed")
	_, body = p.teacher.get(path)
	expectAll(t, body, "Day 90", "This pupil workbook is closed")
	expectNone(t, body, `type="radio"`)
	p.posted(path, dayForm("90", pupil, "late"))

	// A form made before the start date changed saves nothing.
	p.run(`UPDATE cohorts SET starts_on = '2027-02-28' WHERE id = $1`, p.f.x)
	refused(p.site, "90", "The start date has changed")
	stale := dayForm("90", pupil, "on_day")
	stale.Del("starts_on")
	res, body = p.post(path, stale)
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "The start date has changed")
}

// waiting returns once n sessions of the test database are waiting for a lock.
func (p pupilSite) waiting(n int64) {
	p.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for p.number(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) < n {
		if time.Now().After(deadline) {
			p.t.Fatalf("%d requests never waited for a lock", n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// hold runs the queries in a transaction left open, and returns its commit.
func (p pupilSite) hold(queries ...string) (commit func()) {
	p.t.Helper()
	tx, err := p.db.Begin()
	if err != nil {
		p.t.Fatal(err)
	}
	p.t.Cleanup(func() { _ = tx.Rollback() })
	for _, q := range queries {
		if _, err := tx.Exec(q); err != nil {
			p.t.Fatalf("%s: %v", q, err)
		}
	}
	return func() {
		p.t.Helper()
		if err := tx.Commit(); err != nil {
			p.t.Fatal(err)
		}
	}
}

// erasedDuring erases the pupil while save, which has locked them and written, waits to write its history line. Both
// then finish, and nothing of the pupil is left.
func (p pupilSite) erasedDuring(pupil int64, code string, words []string, save func() *http.Response) {
	p.t.Helper()
	commit := p.hold(`LOCK TABLE change_history IN EXCLUSIVE MODE`)
	saved := p.whileBlocked(save)
	erased := make(chan int, 1)
	go func() {
		res, _ := p.post(p.pupilPath(pupil)+"/erase", erasing(code))
		erased <- res.StatusCode
	}()
	p.waiting(2)
	commit()
	if got := saved(); got != http.StatusSeeOther {
		p.t.Fatalf("the save = %d", got)
	}
	if got := <-erased; got != http.StatusSeeOther {
		p.t.Fatalf("the erasure = %d", got)
	}
	for _, word := range words {
		if got := p.holding(word); got != nil {
			p.t.Errorf("after erasing %q is still in %v", word, got)
		}
	}
	if n := p.number(`SELECT count(*) FROM change_history WHERE entity LIKE 'pupil%' AND entity_id <> 0 AND entity_id = $1`, pupil); n != 0 {
		p.t.Errorf("%d lines of the erased pupil are left", n)
	}
}

func TestErasingDuringADaySaveLeavesNothing(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	p.run(`ALTER TABLE pupils ALTER COLUMN id RESTART WITH 987654`)
	gone := p.addPupil(p.teacher, p.f.schoolOne, "Zzyqx Rekaan")
	kept := p.addPupil(p.teacher, p.f.schoolOne, "Murid Kekal")
	path := p.days(p.f.x)
	p.erasedDuring(gone, "A6M-987654", []string{"987654", "Zzyqx"}, func() *http.Response {
		res, _ := p.teacher.post(path, dayForm("15", gone, "late", kept, "on_day"))
		return res
	})
	if got := p.marks(); got != id(kept)+":15:on_day" {
		t.Fatalf("marks %q", got)
	}

	// A save that waited for an erasure saves the rest, and nothing of the erased pupil.
	gone = p.addPupil(p.teacher, p.f.schoolOne, "Balqis Contoh")
	commit := p.hold(`DELETE FROM pupils WHERE id = ` + id(gone))
	saved := p.whileBlocked(func() *http.Response {
		res, _ := p.teacher.post(path, dayForm("14", gone, "late", kept, "late"))
		return res
	})
	commit()
	if got := saved(); got != http.StatusSeeOther {
		t.Fatalf("the save = %d", got)
	}
	if got := p.marks(); got != id(kept)+":14:late "+id(kept)+":15:on_day" {
		t.Fatalf("marks %q", got)
	}
	if n := p.number(`SELECT count(*) FROM change_history WHERE entity = 'pupil_day' AND entity_id = $1`, gone); n != 0 {
		t.Fatal("a line was written for an erased pupil")
	}
}

func TestADaySaveWaitsForTheStartDate(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	pupil := p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	// As a change of the start date does: the Cohort, then its pupils.
	commit := p.hold(`SELECT 1 FROM cohorts WHERE id = `+id(p.f.x)+` FOR UPDATE`,
		`SELECT 1 FROM pupils WHERE cohort_id = `+id(p.f.x)+` ORDER BY id FOR UPDATE`,
		`UPDATE cohorts SET starts_on = '2027-03-02' WHERE id = `+id(p.f.x))
	saved := p.whileBlocked(func() *http.Response {
		res, _ := p.teacher.post(p.days(p.f.x), dayForm("14", pupil, "on_day"))
		return res
	})
	commit()
	if got := saved(); got != http.StatusUnprocessableEntity {
		t.Fatalf("the save = %d, want 422", got)
	}
	if p.marks() != "" {
		t.Fatal("a mark was saved for the old start date")
	}
}

func TestTwoDaySavesFollowEachOther(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	pupil := p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	commit := p.hold(`SELECT 1 FROM pupils WHERE id = `+id(pupil)+` FOR UPDATE`, `INSERT INTO pupil_days VALUES (`+id(pupil)+`, 15, 'missed')`)
	saved := p.whileBlocked(func() *http.Response {
		res, _ := p.teacher.post(p.days(p.f.x), dayForm("15", pupil, "late"))
		return res
	})
	commit()
	if got := saved(); got != http.StatusSeeOther {
		t.Fatalf("the save = %d", got)
	}
	var before []string
	rows, err := p.db.Query(`SELECT before->>'mark' FROM change_history WHERE entity = 'pupil_day'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		before = append(before, s)
	}
	if !slices.Equal(before, []string{"missed"}) {
		t.Errorf("the history's old value is %v, not the one that was replaced", before)
	}
}
