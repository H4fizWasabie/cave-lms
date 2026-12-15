package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// groupBYear is a Group B Takwim as the Admin's form posts it: two terms with a school holiday between them, and two
// public holidays, one of every Group B state and one of Johor only.
func groupBYear() url.Values {
	return url.Values{
		"term_start":      {"2026-01-05", "2026-03-30"},
		"term_end":        {"2026-03-20", "2026-04-10"},
		"holiday_start":   {"2026-03-21"},
		"holiday_end":     {"2026-03-29"},
		"public_date":     {"2026-02-01", "2026-03-23"},
		"public_name":     {"Thaipusam", "Hari Hol Johor"},
		"public_states_0": {"johor", "selangor", "sabah"},
		"public_states_1": {"johor"},
	}
}

func withDo(form url.Values, do string) url.Values {
	form.Set("do", do)
	return form
}

func TestTheAdminEntersAGroupBTakwimAndPreviewsItsSchoolWeeksBeforeSaving(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAsNewAdmin("Abah", "admin@example.com", "correct horse battery")

	res, body := s.post("/admin/takwim/2026/B", withDo(groupBYear(), "preview"))
	expectStatus(t, res, body, http.StatusOK, "")
	// Term 1 runs 5 January to 20 March, M1 to M11; the school holiday after it takes no number, so term 2 (30 March to 10 April)
	// is M12 and M13.
	expectInOrder(t, body, ">M1<", "5 Jan 2026", "9 Jan 2026", ">M2<", "12 Jan 2026", ">M11<", "16 Mar 2026", "20 Mar 2026", ">M12<", "30 Mar 2026", "3 Apr 2026", ">M13<", "6 Apr 2026", "10 Apr 2026")
	expectAll(t, body, "Monday to Friday", "Not saved yet")
	expectNone(t, body, ">M14<")

	// Previewing saved nothing.
	_, body = s.get("/admin/takwim/2026/B")
	expectNone(t, body, ">M1<", "Thaipusam")
	_, body = s.get("/admin/takwim")
	expectNone(t, body, "Saved")
}

func TestTheAdminSavesATakwimAndOpensItAgainToEditInPlace(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAsNewAdmin("Abah", "admin@example.com", "correct horse battery")

	res, body := s.post("/admin/takwim/2026/B", withDo(groupBYear(), "save"))
	expectStatus(t, res, body, http.StatusSeeOther, "")
	if got := res.Header.Get("Location"); !strings.HasPrefix(got, "/admin/takwim/2026/B") {
		t.Fatalf("saved to %q, want back on the Takwim's page", got)
	}
	res, body = s.get("/admin/takwim/2026/B")
	expectStatus(t, res, body, http.StatusOK, "")
	expectAll(t, body, `value="2026-01-05"`, `value="2026-03-20"`, `value="2026-03-30"`, `value="2026-03-21"`, `value="2026-03-29"`,
		"Thaipusam", "Hari Hol Johor", ">M1<", ">M13<")
	if n := strings.Count(body, `value="selangor" checked`); n != 1 {
		t.Errorf("Selangor ticked on %d public holidays, want only Thaipusam", n)
	}
	if n := strings.Count(body, `value="johor" checked`); n != 2 {
		t.Errorf("Johor ticked on %d public holidays, want both", n)
	}
	_, list := s.get("/admin/takwim")
	expectAll(t, list, "2026", "/admin/takwim/2026/B", "Saved")

	// Correcting it: the second term ends a week later, Hari Hol Johor goes, and no second Takwim appears.
	fix := groupBYear()
	fix.Set("do", "save")
	fix["term_end"] = []string{"2026-03-20", "2026-04-17"}
	fix["public_date"], fix["public_name"] = fix["public_date"][:1], fix["public_name"][:1]
	res, body = s.post("/admin/takwim/2026/B", fix)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = s.get("/admin/takwim/2026/B")
	expectAll(t, body, `value="2026-04-17"`, "Thaipusam", ">M14<")
	expectNone(t, body, `value="2026-04-10"`, "Hari Hol Johor")
	_, list = s.get("/admin/takwim")
	if n := strings.Count(list, "/admin/takwim/2026/B"); n != 1 {
		t.Errorf("the list links the Takwim %d times, want 1", n)
	}
}

func TestAGroupATakwimsWeeksRunSundayToThursdayAndItsPublicHolidaysOfferOnlyItsStates(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAsNewAdmin("Abah", "admin@example.com", "correct horse battery")

	_, body := s.get("/admin/takwim/2026/A")
	expectAll(t, body, "Kedah", "Kelantan", "Terengganu")
	expectNone(t, body, "Johor", "Selangor", "Sabah")
	_, body = s.get("/admin/takwim/2026/B")
	expectAll(t, body, "Johor", "Selangor", "Sabah")
	expectNone(t, body, "Kedah", "Kelantan", "Terengganu")

	form := url.Values{"do": {"preview"}, "term_start": {"2026-01-04"}, "term_end": {"2026-01-22"}}
	res, body := s.post("/admin/takwim/2026/A", form)
	expectStatus(t, res, body, http.StatusOK, "")
	expectAll(t, body, "Sunday to Thursday", ">M1<", "4 Jan 2026", "8 Jan 2026", ">M2<", "11 Jan 2026", "15 Jan 2026", ">M3<", "18 Jan 2026", "22 Jan 2026")
	expectNone(t, body, ">M4<")

	// Group A and Group B of the same year are two Takwims.
	s.post("/admin/takwim/2026/A", withDo(form, "save"))
	_, body = s.get("/admin/takwim/2026/B")
	expectNone(t, body, `value="2026-01-04"`)
}

func TestSchoolHolidayWeeksAreSkippedInThePreviewAndTheNumbersCarryOn(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAsNewAdmin("Abah", "admin@example.com", "correct horse battery")
	form := url.Values{"do": {"preview"}, "term_start": {"2026-01-05"}, "term_end": {"2026-02-06"},
		"holiday_start": {"2026-01-19"}, "holiday_end": {"2026-01-23"}}
	_, body := s.post("/admin/takwim/2026/B", form)
	expectInOrder(t, body, ">M2<", "12 Jan 2026", ">M3<", "26 Jan 2026", ">M4<", "2 Feb 2026")
	expectNone(t, body, "19 Jan 2026", ">M5<")
}

func TestATakwimTheAdminCannotSaveIsRefusedWithWhatToFixAndNothingIsKept(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAsNewAdmin("Abah", "admin@example.com", "correct horse battery")
	for name, tc := range map[string]struct {
		change func(url.Values)
		want   string
	}{
		"no term":        {func(f url.Values) { delete(f, "term_start"); delete(f, "term_end") }, "Enter at least one term."},
		"term backwards": {func(f url.Values) { f["term_end"] = []string{"2026-01-01", "2026-04-10"} }, "ends before it starts"},
		"overlap":        {func(f url.Values) { f["term_start"] = []string{"2026-01-05", "2026-03-10"} }, "overlap"},
		"terms in 2031": {func(f url.Values) {
			f["term_start"], f["term_end"] = []string{"2031-01-05", "2031-03-30"}, []string{"2031-03-20", "2031-04-10"}
		}, "Every term must start in"},
		"half a term":   {func(f url.Values) { f["term_end"] = []string{"2026-03-20", ""} }, "Enter every date"},
		"bad date":      {func(f url.Values) { f["holiday_start"] = []string{"soon"} }, "Enter every date"},
		"nameless":      {func(f url.Values) { f["public_name"] = []string{"", "Hari Hol Johor"} }, "Name every public holiday."},
		"name too long": {func(f url.Values) { f["public_name"] = []string{strings.Repeat("H", 201), "Hari Hol Johor"} }, "Keep the name of every public holiday to 200 characters or fewer."},
		"no state":      {func(f url.Values) { delete(f, "public_states_1") }, "at least one state"},
	} {
		form := withDo(groupBYear(), "save")
		tc.change(form)
		res, body := s.post("/admin/takwim/2026/B", form)
		if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, tc.want) {
			t.Errorf("%s: got %d without %q", name, res.StatusCode, tc.want)
		}
	}
	_, body := s.get("/admin/takwim/2026/B")
	expectNone(t, body, `value="2026-01-05"`)
}

func TestAddingARowKeepsWhatTheAdminTypedAndShowsAnEmptyRow(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAsNewAdmin("Abah", "admin@example.com", "correct horse battery")
	form := url.Values{"do": {"add-term"}, "term_start": {"2026-01-05"}, "term_end": {"2026-03-20"}}
	res, body := s.post("/admin/takwim/2026/B", form)
	expectStatus(t, res, body, http.StatusOK, `value="2026-01-05"`)
	if n := strings.Count(body, `name="term_start"`); n != 2 {
		t.Errorf("%d term rows, want the typed one and an empty one", n)
	}
}

func TestTakwimPagesNeedTheAdminAndAKnownYearAndGroup(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	res, _ := s.get("/admin/takwim/2026/B")
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/login" {
		t.Errorf("Visitor got %d to %q", res.StatusCode, res.Header.Get("Location"))
	}
	s.loginAsNewLearner("Ada", "ada@example.com", "correct horse battery")
	if res, _ := s.get("/admin/takwim"); res.StatusCode != http.StatusForbidden {
		t.Errorf("Learner got %d, want 403", res.StatusCode)
	}
	if res, _ := s.post("/admin/takwim/2026/B", withDo(groupBYear(), "save")); res.StatusCode != http.StatusForbidden {
		t.Errorf("Learner saving got %d, want 403", res.StatusCode)
	}

	s.logOut()
	s.loginAsNewAdmin("Abah", "admin@example.com", "correct horse battery")
	for _, path := range []string{"/admin/takwim/2026/C", "/admin/takwim/2026/b", "/admin/takwim/soon/B", "/admin/takwim/1/B"} {
		if res, _ := s.get(path); res.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s got %d, want 404", path, res.StatusCode)
		}
	}
}

func TestTheAdminSidebarLinksTakwimAndItsPagesSpeakMalay(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAsNewAdmin("Abah", "admin@example.com", "correct horse battery")
	_, body := s.get("/admin")
	expectAll(t, body, `href="/admin/takwim"`, "Takwim")
	res, body := s.getAsking("/admin/takwim/2026/B", "ms")
	expectStatus(t, res, body, http.StatusOK, "Isnin hingga Jumaat")
	expectNone(t, body, "Monday to Friday")
}
