package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/testutil"
)

// withReflection types reflection into the RPH at address, as its editor posts it.
func withReflection(t *testing.T, s *site, address, reflection string) {
	t.Helper()
	form := editorForm(t, s, address)
	form.Set("reflection", reflection)
	res, body := s.post(address, form)
	expectRedirect(t, res, body, address)
}

func TestAnRPHPrintsOnItsOwnPageWithEveryHeadingItsSlotAndDateAndTheSchoolLogoOnTopWhenThereIsOne(t *testing.T) {
	t.Parallel()
	s, address := writtenRPH(t)
	withReflection(t, s, address, "Nine of 32 murid did not finish.")

	// The editor links to it, and it carries every heading, with the reflection, and the Slot's details and date.
	_, body := s.get(address)
	expectAll(t, body, `href="`+address+`/print"`, "Print")
	res, body := s.get(address + "/print")
	expectStatus(t, res, body, http.StatusOK, "")
	expectAll(t, body, "Sains · 5 Bestari", "Monday 2 Mar 2026", "07:30 – 08:30", "Year 4", "32 murid", `data-print`, `href="`+address+`"`,
		"Tema / Tajuk", "Standard Kandungan", "Standard Pembelajaran", "Objektif", "Kriteria kejayaan", "Aktiviti: permulaan", "Aktiviti: perkembangan",
		"Aktiviti: penutup", "BBM", "EMK", "Pentaksiran", "Refleksi",
		"Tema 1: Kajian Saintifik · Kemahiran Saintifik", "1.1.1 Mengenal pasti kemahiran proses sains",
		testutil.FakeRPH.Objectives, testutil.FakeRPH.SuccessCriteria, testutil.FakeRPH.ActivityStart, testutil.FakeRPH.ActivityDevelopment,
		testutil.FakeRPH.ActivityClosing, testutil.FakeRPH.BBM, testutil.FakeRPH.EMK, testutil.FakeRPH.Assessment, "Nine of 32 murid did not finish.")
	expectInOrder(t, body, "<h1>", "Sains · 5 Bestari", "Tema / Tajuk", "Objektif", "Refleksi", "Nine of 32 murid did not finish.")
	expectNone(t, body, `class="pr-logo"`, "<textarea")

	// With a School logo it prints at the top, above the title.
	res, body = s.uploadLogo("logo.png", photo(t, 60, 40))
	expectRedirect(t, res, body, "/teachers/profile")
	_, body = s.get(address + "/print")
	expectInOrder(t, body, `class="pr-logo" src="`+logoAddress+`"`, "<h1>", "Tema / Tajuk")
	res, body = s.post(logoAddress+"/delete", nil)
	expectRedirect(t, res, body, "/teachers/profile")
	_, body = s.get(address + "/print")
	expectNone(t, body, `class="pr-logo"`)
	expectNotFound(t, s, slotAddress(t, s, "2026-03-09", 0)+"/print") // nothing written there
}

func TestAWeekPrintsEveryWrittenRPHByDayAndTimeIncludingOnesWhoseSlotWasRemovedAndNoOtherWeeksOrTeachers(t *testing.T) {
	t.Parallel()
	admin, ada := logoTeacher(t)
	s := admin
	for _, form := range [][]string{{"start", "06:00", "end", "07:00", "classes", "5 Cerdas"}, {"day", "2", "start", "08:00", "end", "09:00", "classes", "4 Ceria"}} {
		res, body := s.addSlot(slotForm(form...))
		expectRedirect(t, res, body, "/teachers/schedule")
	}
	// My schedule lists 5 Cerdas (Monday 06:00), 5 Bestari (Monday 07:30), 4 Ceria (Tuesday 08:00); the RPHs are written out of order.
	for _, w := range []struct {
		date string
		i    int
		note string
	}{{"2026-03-03", 2, "tuesday note"}, {"2026-03-02", 1, "bestari note"}, {"2026-03-02", 0, "cerdas note"}, {"2026-03-09", 1, "NEXT WEEK ONLY"}} {
		address := slotAddress(t, s, w.date, w.i)
		res, body := writeRPH(t, s, address, "1.1.1")
		expectRedirect(t, res, body, address)
		withReflection(t, s, address, w.note)
	}
	// Ada's RPH for the same day is hers alone.
	ada.addSlot(slotForm())
	adaAddress := slotAddress(t, ada, "2026-03-02", 0)
	res, body := writeRPH(t, ada, adaAddress, "1.1.1")
	expectRedirect(t, res, body, adaAddress)
	withReflection(t, ada, adaAddress, "ADA ONLY")
	// A Slot removed from My schedule keeps its RPH on its day, and it prints.
	res, body = s.post(slotRef(t, s, 0)+"/delete", nil)
	expectRedirect(t, res, body, "/teachers/schedule")

	// The week links to it, and any day of the week addresses it.
	_, body = s.get("/teachers/week/2026-03-02")
	expectAll(t, body, `href="/teachers/week/2026-03-02/print"`, "Print the week")
	res, body = s.get("/teachers/week/2026-03-04/print")
	expectStatus(t, res, body, http.StatusOK, "")
	expectInOrder(t, body, "<h1>", "Monday", "5 Cerdas", "06:00 – 07:00", "cerdas note", "5 Bestari", "07:30 – 08:30", "bestari note",
		"Tuesday", "4 Ceria", "08:00 – 09:00", "tuesday note")
	expectNone(t, body, "NEXT WEEK ONLY", "ADA ONLY", `class="pr-logo"`)
	if n := strings.Count(body, `class="pr-sheet"`); n != 3 {
		t.Errorf("the week prints %d RPHs, want its 3", n)
	}
	if n := strings.Count(body, "Objektif"); n != 3 {
		t.Errorf("the week prints %d Objektif headings, want one for each of its 3 RPHs", n)
	}
	// The logo is at the top, once.
	s.uploadLogo("logo.png", photo(t, 60, 40))
	_, body = s.get("/teachers/week/2026-03-02/print")
	expectInOrder(t, body, `class="pr-logo"`, "<h1>", "Monday")
	if n := strings.Count(body, `class="pr-logo"`); n != 1 {
		t.Errorf("the week prints the logo %d times, want once at its top", n)
	}
	// The next week prints its own, and a week with none says so.
	_, body = s.get("/teachers/week/2026-03-09/print")
	expectAll(t, body, "NEXT WEEK ONLY")
	expectNone(t, body, "cerdas note")
	_, body = s.get("/teachers/week/2026-03-16/print")
	expectAll(t, body, "No RPH is written for this week yet.")
	expectNone(t, body, `class="pr-sheet"`)
	_, body = s.getAsking("/teachers/week/2026-03-02/print", "ms")
	expectAll(t, body, "Cetak atau simpan sebagai PDF", "Isnin", "Selasa")
	expectNotFound(t, s, "/teachers/week/not-a-date/print")
}

func TestPrintPagesAreTheOwnersAloneAndAVisitorOrAnotherTeacherGetsNone(t *testing.T) {
	t.Parallel()
	admin, ada := logoTeacher(t)
	ada.addSlot(slotForm())
	address := slotAddress(t, ada, "2026-03-02", 0)
	res, body := writeRPH(t, ada, address, "1.1.1")
	expectRedirect(t, res, body, address)
	withReflection(t, ada, address, "ADA ONLY")
	res, body = ada.uploadLogo("logo.png", photo(t, 60, 40))
	expectRedirect(t, res, body, "/teachers/profile")

	_, body = ada.get(address + "/print")
	expectAll(t, body, "ADA ONLY", `class="pr-logo"`)
	_, body = ada.get("/teachers/week/2026-03-02/print")
	expectAll(t, body, "ADA ONLY", `class="pr-logo"`)

	// The Admin, another Teacher and a Visitor are not shown it: the address is the reader's own RPH, of which there is none.
	bob := admin.second()
	bob.loginAsNewLearner("Bob", "bob@example.com", teachersPassword)
	res, body = bob.post("/teachers/profile", url.Values{"subjects": {"Sains"}, "years": {"Y4"}, "state": {"selangor"}})
	expectRedirect(t, res, body, "/teachers")
	for _, reader := range []*site{admin, bob} {
		expectNotFound(t, reader, address+"/print")
	}
	_, body = admin.get("/teachers/week/2026-03-02/print")
	expectNone(t, body, "ADA ONLY", `class="pr-logo"`)
	res, body = admin.second().get(address + "/print")
	expectRedirect(t, res, body, "/login?next=%2Fteachers%2Frph%2F2026-03-02%2F"+strings.TrimPrefix(address, "/teachers/rph/2026-03-02/")+"%2Fprint")
}

func TestATeacherWhoseTrialAndProHaveEndedStillPrintsTheirRPHsAndBeforeTheReleaseNoTeacherDoes(t *testing.T) {
	t.Parallel()
	admin := rphAdmin(t)
	ada := newDSKPTeacher(admin) // the redesigned portal is not open to Teachers yet
	expectNotFound(t, ada, "/teachers/week/2026-03-02/print")
	expectNotFound(t, ada, "/teachers/rph/2026-03-02/1/print")

	admin, ada = logoTeacher(t)
	ada.addSlot(slotForm())
	address := slotAddress(t, ada, "2026-03-02", 0)
	res, body := writeRPH(t, ada, address, "1.1.1")
	expectRedirect(t, res, body, address)
	admin.ageTrial(20) // her trial ends, and she has no Pro
	res, body = ada.get(address + "/print")
	expectStatus(t, res, body, http.StatusOK, testutil.FakeRPH.Objectives)
	res, body = ada.get("/teachers/week/2026-03-02/print")
	expectStatus(t, res, body, http.StatusOK, testutil.FakeRPH.Objectives)
}

func TestTheStylesheetHidesThePortalsChromeWhenPrinting(t *testing.T) {
	t.Parallel()
	all, _ := stylesheet(t)
	expectAll(t, all, "@media print {", ".site-header, .site-footer, .portal-side, .portal-menu, .skip, .pr-bar { display: none; }")
}
