package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func (p pupilSite) report(pupil int64, number int) string {
	return p.pupilPath(pupil) + "/reports/" + id(int64(number))
}

// reportForm is a report's form for a Cohort that starts on 1 March 2027, with pairs of a field and its value.
func reportForm(fields ...string) url.Values {
	f := url.Values{"starts_on": {"2027-03-01"}}
	for i := 0; i+1 < len(fields); i += 2 {
		f.Set(fields[i], fields[i+1])
	}
	return f
}

// indicator is the ID of the indicator at position of the first rubric, as the form's field names end.
func (p pupilSite) indicator(position int) string {
	return id(p.number(`SELECT id FROM indicators WHERE rubric_version = 1 AND position = $1`, position))
}

// baselineForm fills the baseline: both dates and a note for every indicator.
func (p pupilSite) baselineForm(fields ...string) url.Values {
	f := reportForm("observed_from", "2027-02-01", "assessed_on", "2027-02-26")
	for i := 1; i <= 5; i++ {
		f.Set("note_"+p.indicator(i), "Rajin")
	}
	for i := 0; i+1 < len(fields); i += 2 {
		f.Set(fields[i], fields[i+1])
	}
	return f
}

// markDays gives the pupil the mark on each of Days first to last.
func (p pupilSite) markDays(pupil int64, first, last int, mark string) {
	p.t.Helper()
	p.run(`INSERT INTO pupil_days SELECT $1, d, $4 FROM generate_series($2::int, $3::int) d
		ON CONFLICT (pupil_id, day) DO UPDATE SET mark = excluded.mark`, pupil, first, last, mark)
}

// rejected posts form as who and expects 422 with why, and nothing stored changed.
func (p pupilSite) rejected(who *site, path string, form url.Values, why string) string {
	p.t.Helper()
	before := p.stored()
	res, body := who.post(path, form)
	if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, why) {
		p.t.Errorf("POST %s = %d, want 422 with %q", path, res.StatusCode, why)
	}
	if after := p.stored(); after != before {
		p.t.Errorf("POST %s was refused but saved:\n%s\n%s", path, before, after)
	}
	return body
}

func (p pupilSite) submittedReports(pupil int64, number int) int64 {
	return p.number(`SELECT count(*) FROM pupil_reports WHERE pupil_id = $1 AND number = $2 AND submitted_at IS NOT NULL`, pupil, number)
}

func TestOnlyTheRightAccountsReachAReport(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 30)
	grantOne := p.number(`SELECT id FROM cohort_roles WHERE school_id = $1 AND cohort_id = $2`, p.f.schoolOne, p.f.x)
	refused := p.outsiders()
	refused["teacher of another School"] = p.other
	mine := p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	visitor := p.second()
	const missing = 999999
	before := p.stored()
	for _, n := range []int{0, 1, 5} {
		path := p.report(mine, n)
		for who, c := range refused {
			res, body := c.get(path)
			_, gone := c.get(p.report(missing, n))
			if res.StatusCode != http.StatusNotFound || strings.ReplaceAll(body, path, p.report(missing, n)) != gone {
				t.Errorf("%s GET %s = %d, want what a missing pupil gets", who, path, res.StatusCode)
			}
			if res, _ := c.post(path, reportForm("note", "x", "submit", "yes")); res.StatusCode != http.StatusNotFound {
				t.Errorf("%s POST %s = %d, want 404", who, path, res.StatusCode)
			}
		}
		res, body := visitor.get(path)
		expectStatus(t, res, body, http.StatusSeeOther, "")
		res, body = visitor.post(path, reportForm())
		expectRedirect(t, res, body, "/login")
		for who, c := range map[string]*site{"Admin": p.site, "own teacher": p.teacher} {
			res, body := c.get(path)
			if res.StatusCode != http.StatusOK || res.Header.Get("Cache-Control") != "no-store" {
				t.Errorf("%s GET %s = %d, Cache-Control %q", who, path, res.StatusCode, res.Header.Get("Cache-Control"))
			}
			expectAll(t, body, "Aiman Rekaan", "A6M-001")
			expectNone(t, body, "report.", "changes.", "pupils.report")
		}
		for _, cohort := range []int64{p.f.y, p.f.a1, missing} {
			wrong := p.pupilsOf(cohort) + id(mine) + "/reports/" + id(int64(n))
			res, body := p.get(wrong)
			expectStatus(t, res, body, http.StatusNotFound, "")
			res, body = p.post(wrong, reportForm())
			expectStatus(t, res, body, http.StatusNotFound, "")
		}
	}
	for _, bad := range []string{"16", "-1", "01", "+1", "x"} {
		res, body := p.get(p.pupilPath(mine) + "/reports/" + bad)
		expectStatus(t, res, body, http.StatusNotFound, "")
		res, body = p.post(p.pupilPath(mine)+"/reports/"+bad, reportForm())
		expectStatus(t, res, body, http.StatusNotFound, "")
	}
	if after := p.stored(); after != before {
		t.Errorf("a refused request changed something:\n%s\n%s", before, after)
	}
	p.posted("/admin/grants/"+id(grantOne)+"/remove", confirming)
	res, body := p.teacher.get(p.report(mine, 1))
	expectStatus(t, res, body, http.StatusNotFound, "")
	res, body = p.teacher.post(p.report(mine, 1), reportForm("note", "x"))
	expectStatus(t, res, body, http.StatusNotFound, "")
}

func TestAWeeklyReport(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 7)
	pupil := p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	path := p.report(pupil, 2) // Days 8 to 14
	res, body := p.teacher.get(path)
	expectStatus(t, res, body, http.StatusOK, "This report opens on Day 8 (8 March 2027).")
	expectNone(t, body, "<textarea", "Completion Rate")
	p.rejected(p.teacher, path, reportForm("note", "x"), "not open yet")
	p.rejected(p.site, path, reportForm("note", "x"), "not open yet")

	p.onDay(10)
	res, body = p.teacher.get(path)
	expectStatus(t, res, body, http.StatusOK, "No marks yet")
	expectAll(t, body, "Days not marked yet: 7", "<textarea", "Days 8 to 14 (8 March 2027 to 14 March 2027)", "Waiting for the coach&#39;s rubric", "cannot_"+p.indicator(1))
	expectNone(t, body, "0%", "Missed")

	p.markDays(pupil, 8, 8, "on_day")
	p.markDays(pupil, 9, 9, "late")
	p.markDays(pupil, 10, 10, "missed")
	_, body = p.teacher.get(path)
	expectAll(t, body, `<strong class="num">67%</strong>`, `<strong class="num">33%</strong>`, "2 of 3 marked days", "1 of 3 marked days", "Days not marked yet: 4")

	// A draft, with the browser's line ends.
	draft := reportForm("note", " Baris satu\r\nBaris dua ", "action", "Ingatkan", "cannot_"+p.indicator(4), "yes", "summary", "not a weekly field")
	res, body = p.teacher.post(path, draft)
	expectRedirect(t, res, body, path+"?saved=draft")
	if n := p.number(`SELECT count(*) FROM pupil_reports WHERE pupil_id = $1 AND number = 2 AND note = E'Baris satu\nBaris dua' AND action = 'Ingatkan' AND summary = '' AND submitted_at IS NULL`, pupil); n != 1 {
		t.Fatal("the draft was not saved as typed")
	}
	if n := p.number(`SELECT count(*) FROM pupil_report_indicators WHERE pupil_id = $1 AND number = 2 AND cannot_assess`, pupil); n != 1 {
		t.Fatal("cannot be assessed was not saved")
	}
	res, body = p.teacher.get(path + "?saved=draft")
	expectStatus(t, res, body, http.StatusOK, "Draft saved.")
	expectAll(t, body, "Baris satu\nBaris dua", `value="yes" checked`, "Draft")

	submit := reportForm("note", "Akhir", "submit", "yes")
	p.rejected(p.teacher, path, submit, "before its report day")
	p.onDay(14)
	body = p.rejected(p.teacher, path, submit, "Mark every day")
	expectAll(t, body, ">\nAkhir</textarea>") // what was typed stays
	p.markDays(pupil, 11, 14, "on_day")
	p.rejected(p.teacher, path, reportForm("note", strings.Repeat("a", 2001)), "up to 2,000")
	p.rejected(p.teacher, path, reportForm("action", "a\x00b"), "up to 2,000")
	p.rejected(p.teacher, path, reportForm("action", "a\xffb"), "up to 2,000")
	res, body = p.teacher.post(path, submit)
	expectRedirect(t, res, body, path+"?saved=submitted")
	if p.submittedReports(pupil, 2) != 1 {
		t.Fatal("not submitted")
	}
	// A correction stays submitted, as it was when first submitted.
	p.onDay(16)
	p.run(`UPDATE pupil_reports SET submitted_at = '2027-03-14 04:00+00'`)
	p.teacher.posted(path, reportForm("note", strings.Repeat("é", 2000)))
	if n := p.number(`SELECT count(*) FROM pupil_reports WHERE number = 2 AND submitted_at = '2027-03-14 04:00+00' AND char_length(note) = 2000`); n != 1 {
		t.Fatal("the correction did not keep the time of submission")
	}
	res, body = p.teacher.get(path)
	expectStatus(t, res, body, http.StatusOK, "Save correction")
	expectNone(t, body, "Save draft")

	// The list and the pupil's page lead to the reports.
	_, body = p.teacher.get("/my-cohorts/" + id(p.f.x))
	expectAll(t, body, `href="`+p.report(pupil, 3)+`"`, `href="`+p.days(p.f.x)+`"`, `href="`+p.pupilPath(pupil)+`"`)
	_, body = p.teacher.get(p.pupilPath(pupil))
	expectAll(t, body, `href="`+p.report(pupil, 0)+`"`, `href="`+p.report(pupil, 15)+`"`)
}

func TestAClosingReport(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 28)
	pupil := p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	path := p.report(pupil, 5)
	res, body := p.teacher.get(path)
	expectStatus(t, res, body, http.StatusOK, "This report opens on Day 29")
	p.rejected(p.teacher, path, reportForm("summary", "x"), "not open yet")

	p.onDay(29)
	p.markDays(pupil, 1, 7, "on_day")
	p.markDays(pupil, 8, 14, "late")
	p.markDays(pupil, 15, 18, "missed")
	p.markDays(pupil, 29, 29, "on_day")
	res, body = p.teacher.get(path)
	expectStatus(t, res, body, http.StatusOK, "Book 1 closing report")
	// 15 of 19 marked days filled in, 8 of them on the day; 11 of the 30 not marked.
	expectAll(t, body, `<strong class="num">79%</strong>`, `<strong class="num">42%</strong>`, "15 of 19 marked days", "8 of 19 marked days", "Days not marked yet: 11",
		"Days 15 to 21", "Days 29 to 30", "Suggestions for Book 2", ">Closing<small>", "Submit report", "No marks yet", "Days not marked yet: 3", "Days not marked yet: 7", "Character development", `<b class="num">100%</b>`, `<b class="num">0%</b>`)
	p.teacher.posted(path, reportForm("summary", "Baik", "achievements", "Tujuh hari", "improvements", "Malam", "suggestions", "Masa tetap", "note", "not a closing field"))
	if n := p.number(`SELECT count(*) FROM pupil_reports WHERE number = 5 AND summary = 'Baik' AND achievements = 'Tujuh hari' AND improvements = 'Malam' AND suggestions = 'Masa tetap' AND note = ''`); n != 1 {
		t.Fatal("the closing draft was not saved")
	}
	p.markDays(pupil, 19, 28, "on_day")
	p.rejected(p.teacher, path, reportForm("submit", "yes"), "before its report day")
	p.onDay(30)
	p.rejected(p.teacher, path, reportForm("submit", "yes"), "Mark every day")
	p.markDays(pupil, 30, 30, "missed")
	res, body = p.teacher.post(path, reportForm("submit", "yes"))
	expectRedirect(t, res, body, path+"?saved=submitted")
}

func TestTheCharacterBaseline(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 0)
	pupil := p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	path := p.report(pupil, 0)
	res, body := p.teacher.get(path)
	expectStatus(t, res, body, http.StatusOK, "Complete before 1 March 2027 (Day 1)")
	expectAll(t, body, "Discipline", `name="observed_from"`, `name="note_`+p.indicator(5)+`"`, "Not assessed yet")

	// A draft may hold anything that can be stored.
	res, body = p.teacher.post(path, reportForm("note_"+p.indicator(1), "Kemas"))
	expectRedirect(t, res, body, path+"?saved=draft")
	for name, bad := range map[string]url.Values{
		"after today":              p.baselineForm("assessed_on", "2027-03-01"),
		"not a date":               reportForm("observed_from", "semalam"),
		"watched after":            reportForm("observed_from", "2027-02-20", "assessed_on", "2027-02-19"),
		"watched after, submitted": p.baselineForm("observed_from", "2027-02-27", "submit", "yes"),
		"no first date":            p.baselineForm("observed_from", "", "submit", "yes"),
		"no last date":             p.baselineForm("assessed_on", "", "submit", "yes"),
		"year nought":              p.baselineForm("observed_from", "0000-01-01"),
	} {
		t.Log(name)
		p.rejected(p.teacher, path, bad, "Enter both dates")
	}
	for _, missing := range []url.Values{
		p.baselineForm("note_"+p.indicator(3), "  ", "submit", "yes"),
		p.baselineForm("note_"+p.indicator(3), "", "cannot_"+p.indicator(3), "yes", "submit", "yes"),
	} {
		p.rejected(p.teacher, path, missing, "For every indicator")
	}
	p.teacher.posted(path, p.baselineForm("cannot_"+p.indicator(4), "yes", "note_"+p.indicator(4), "Belum cukup peluang", "submit", "yes"))
	if p.submittedReports(pupil, 0) != 1 {
		t.Fatal("the baseline was not submitted")
	}
	res, body = p.teacher.get(path)
	expectStatus(t, res, body, http.StatusOK, "is locked")
	expectAll(t, body, "Belum cukup peluang", "Cannot be assessed", "1 February 2027", "26 February 2027")
	expectNone(t, body, "<textarea", `type="date"`, "submitted on Day")
	p.rejected(p.teacher, path, p.baselineForm(), "is locked")

	// The Admin may correct it, and it stays submitted and complete.
	p.onDay(3)
	p.rejected(p.site, path, p.baselineForm("note_"+p.indicator(2), ""), "For every indicator")
	p.posted(path, p.baselineForm("note_"+p.indicator(2), "Dibetulkan"))
	if p.submittedReports(pupil, 0) != 1 || p.number(`SELECT count(*) FROM pupil_report_indicators WHERE note = 'Dibetulkan'`) != 1 {
		t.Fatal("the Admin's correction was not saved")
	}
	_, body = p.get(path)
	expectNone(t, body, "submitted on Day")

	// Submitted on or after the pupil's first day, and the page says so. Closed Pupil workbooks do not close it.
	late := p.addPupil(p.teacher, p.f.schoolOne, "Balqis Contoh")
	p.onDay(40)
	p.teacher.posted(p.report(late, 0), p.baselineForm("submit", "yes"))
	_, body = p.teacher.get(p.report(late, 0))
	expectAll(t, body, "submitted on Day 40")
}

func TestAReportOutsideThePupilsDaysIsNotNeeded(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 40)
	pupil := p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	p.run(`UPDATE pupils SET from_day = 10, left_day = 34`)
	res, body := p.teacher.get(p.report(pupil, 1))
	expectStatus(t, res, body, http.StatusOK, "This report is not needed")
	expectNone(t, body, "<textarea", "Completion Rate")
	p.rejected(p.teacher, p.report(pupil, 1), reportForm("note", "x"), "not needed")
	p.rejected(p.site, p.report(pupil, 7), reportForm("note", "x"), "not needed")

	// A week they took part in for only some days counts those alone.
	p.markDays(pupil, 31, 34, "on_day")
	res, body = p.teacher.get(p.report(pupil, 6))
	expectStatus(t, res, body, http.StatusOK, `<strong class="num">100%</strong>`)
	expectAll(t, body, "4 of 4 marked days", "Not needed")
	expectNone(t, body, "Days not marked yet")
	p.teacher.posted(p.report(pupil, 6), reportForm("submit", "yes"))

	// The Pupil workbook's closing report counts Days 10 to 30, and shows the first week as not needed.
	p.markDays(pupil, 10, 30, "late")
	res, body = p.get(p.report(pupil, 5))
	expectStatus(t, res, body, http.StatusOK, "21 of 21 marked days")
	expectAll(t, body, "Not needed")
}

func TestAWorkbooksReportsCloseForTeachers(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 37)
	pupil := p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	p.teacher.posted(p.report(pupil, 4), reportForm("note", "Hari 37"))
	p.onDay(38)
	res, body := p.teacher.get(p.report(pupil, 4))
	expectStatus(t, res, body, http.StatusOK, "This pupil workbook is closed")
	expectAll(t, body, "Hari 37", "Overdue")
	expectNone(t, body, "<textarea", `type="checkbox"`)
	p.rejected(p.teacher, p.report(pupil, 4), reportForm("note", "Hari 38"), "is closed")
	p.posted(p.report(pupil, 4), reportForm("note", "Admin"))

	p.onDay(97)
	_, page := p.teacher.get(p.report(pupil, 15))
	expectNone(t, page, "Suggestions for Book")
	p.teacher.posted(p.report(pupil, 15), reportForm("summary", "Hari 97"))
	p.onDay(98)
	body = p.rejected(p.teacher, p.report(pupil, 15), reportForm("summary", "Hari 98"), "is closed")
	expectAll(t, body, "Hari 97", "Week 4")
	expectNone(t, body, "Week 9")
	p.posted(p.report(pupil, 15), reportForm("summary", "Admin"))
	// A form made before the start date changed saves nothing, and keeps saying so until the page is opened again.
	p.run(`UPDATE cohorts SET starts_on = '2027-02-28' WHERE id = $1`, p.f.x)
	body = p.rejected(p.site, p.report(pupil, 15), reportForm("summary", "Lama"), "The start date has changed")
	expectAll(t, body, `name="starts_on" value="2027-03-01"`, "Lama")
}

func TestTheHistoryOfAReport(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	pupil := p.addPupil(p.teacher, p.f.schoolOne, "Zzyqx Rekaan")
	weekly, baseline := p.report(pupil, 1), p.report(pupil, 0)
	lines := func() int64 { return p.number(`SELECT count(*) FROM change_history WHERE entity = 'pupil_report'`) }
	p.teacher.posted(weekly, reportForm("note", "Catatan lama", "cannot_"+p.indicator(4), "yes"))
	p.teacher.posted(weekly, reportForm("note", "Catatan lama", "cannot_"+p.indicator(4), "yes"))
	if lines() != 1 {
		t.Fatalf("%d lines after a save that changed nothing", lines())
	}
	p.teacher.posted(weekly, reportForm("note", "Catatan baharu"))
	p.markDays(pupil, 1, 7, "on_day")
	p.teacher.posted(weekly, reportForm("note", "Catatan baharu", "submit", "yes"))
	p.teacher.posted(baseline, p.baselineForm("note_"+p.indicator(1), "Kemas sekali"))
	if lines() != 4 || p.number(`SELECT count(*) FROM change_history WHERE entity = 'pupil_report' AND entity_id = $1 AND actor_id = $2`,
		pupil, p.accountID("teacher@example.com")) != 4 {
		t.Fatalf("%d lines", lines())
	}
	if n := p.number(`SELECT count(*) FROM change_history WHERE action = 'update' AND before->>'note' = 'Catatan lama' AND after->>'note' = 'Catatan baharu'`); n != 1 {
		t.Fatal("the correction does not show what it replaced")
	}
	if n := p.number(`SELECT count(*) FROM change_history h WHERE h::text ~* 'zzyqx|bestari'`); n != 0 {
		t.Errorf("%d lines hold a name or class", n)
	}
	res, body := p.get("/admin/changes?kind=pupil_report")
	expectStatus(t, res, body, http.StatusOK, "Added: Pupil report “A6M-001”")
	expectAll(t, body, "Changed: Pupil report “A6M-001”", "Report: Book 1, Week 1", "Report: Character baseline", "Observation note: Catatan lama",
		"Observation note: Catatan baharu", "Time management: cannot be assessed: Yes", "Time management: cannot be assessed: (empty)",
		"Submitted: No", "Submitted: Yes", "Discipline: note: Kemas sekali", "Assessed on: 26 February 2027")
	expectNone(t, body, "Zzyqx", "changes.", "cannot_", "note_")
	_, body = p.getAsking("/admin/changes?kind=pupil_report", "ms")
	expectAll(t, body, "Disiplin: catatan: Kemas sekali", "Laporan: Buku 1, Minggu 1")

	p.refuseHistory()
	before := p.stored()
	for _, path := range []string{weekly, p.report(pupil, 2)} {
		res, body = p.teacher.post(path, reportForm("note", "Tanpa sejarah"))
		expectStatus(t, res, body, http.StatusInternalServerError, "")
	}
	if after := p.stored(); after != before {
		t.Errorf("a report was saved without its history:\n%s\n%s", before, after)
	}
}

func TestErasingDuringAReportSaveLeavesNothing(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	p.run(`ALTER TABLE pupils ALTER COLUMN id RESTART WITH 987654`)
	gone := p.addPupil(p.teacher, p.f.schoolOne, "Zzyqx Rekaan")
	p.erasedDuring(gone, "A6M-987654", []string{"987654", "Zzyqx", "Qjzv"}, func() *http.Response {
		res, _ := p.teacher.post(p.report(gone, 1), reportForm("note", "Catatan Qjzv"))
		return res
	})

	// A save that waited for an erasure finds nothing, and writes nothing.
	gone = p.addPupil(p.teacher, p.f.schoolOne, "Balqis Contoh")
	lines := p.number(`SELECT count(*) FROM change_history`)
	commit := p.hold(`DELETE FROM pupils WHERE id = ` + id(gone))
	saved := p.whileBlocked(func() *http.Response {
		res, _ := p.teacher.post(p.report(gone, 1), reportForm("note", "x"))
		return res
	})
	commit()
	if got := saved(); got != http.StatusNotFound {
		t.Fatalf("the save = %d, want 404", got)
	}
	if p.number(`SELECT count(*) FROM change_history`) != lines || p.number(`SELECT count(*) FROM pupil_reports`) != 0 {
		t.Error("something was written for an erased pupil")
	}
}

func TestAReportSaveReadsWhatTheOneBeforeItSaved(t *testing.T) {
	t.Parallel()
	p := newPupilSite(t, 15)
	pupil := p.addPupil(p.teacher, p.f.schoolOne, "Aiman Rekaan")
	behind := func(why string, want int, path string, form url.Values, queries ...string) {
		t.Helper()
		commit := p.hold(append([]string{`SELECT 1 FROM pupils WHERE id = ` + id(pupil) + ` FOR UPDATE`}, queries...)...)
		saved := p.whileBlocked(func() *http.Response { res, _ := p.teacher.post(path, form); return res })
		commit()
		if got := saved(); got != want {
			t.Fatalf("%s: %d, want %d", why, got, want)
		}
	}
	behind("a draft behind another", http.StatusSeeOther, p.report(pupil, 1), reportForm("note", "kedua"),
		`INSERT INTO pupil_reports (pupil_id, number, note) VALUES (`+id(pupil)+`, 1, 'pertama')`)
	if n := p.number(`SELECT count(*) FROM change_history WHERE action = 'update' AND before->>'note' = 'pertama' AND after->>'note' = 'kedua'`); n != 1 {
		t.Error("the history's old value is not the one that was replaced")
	}
	behind("the baseline submitted meanwhile", http.StatusUnprocessableEntity, p.report(pupil, 0), reportForm("note_"+p.indicator(1), "draf lama"),
		`INSERT INTO pupil_reports (pupil_id, number, observed_from, assessed_on, submitted_at) VALUES (`+id(pupil)+`, 0, '2027-02-01', '2027-02-02', now())`)
	if n := p.number(`SELECT count(*) FROM pupil_report_indicators WHERE note = 'draf lama'`); n != 0 {
		t.Error("a submitted baseline was changed by the teacher")
	}
	behind("the start date changed meanwhile", http.StatusUnprocessableEntity, p.report(pupil, 2), reportForm("note", "x"),
		`UPDATE cohorts SET starts_on = '2027-03-02' WHERE id = `+id(p.f.x))
	if n := p.number(`SELECT count(*) FROM pupil_reports WHERE number = 2`); n != 0 {
		t.Error("a report was saved for the old start date")
	}
}
