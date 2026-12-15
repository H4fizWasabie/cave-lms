package app_test

import (
	"html"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/aiwriter"
	"github.com/H4fizWasabie/cave-lms/internal/testutil"
)

// rphAdmin is the Admin in Selangor with a published Sains DSKP for Year 4 (FakeDSKP: SPs 1.1.1, 1.1.2 and 1.2.1) and a Monday
// Slot of Sains for 5 Bestari with 32 murid, the clock on Monday 2 March 2026.
func rphAdmin(t *testing.T) *site {
	t.Helper()
	s := myScheduleAdmin(t, "selangor", mon2)
	s.publishedDSKP("Sains", "Y4")
	res, body := s.addSlot(slotForm("murid", "32"))
	expectRedirect(t, res, body, "/teachers/schedule")
	return s
}

// slotAddress is the address of the RPH of the Slot at index i on My schedule's page, on date: "/teachers/rph/<date>/<ref>".
func slotAddress(t *testing.T, s *site, date string, i int) string {
	t.Helper()
	return "/teachers/rph/" + date + "/" + strings.TrimPrefix(slotRef(t, s, i), "/teachers/schedule/")
}

var spBox = regexp.MustCompile(`<input type="checkbox" name="sp" value="(\d+)"( checked)?> <strong>([^<]*)</strong>`)

// spBoxes reads the write page's Standard Pembelajaran: the id of each by its code, and the codes ticked, in page order.
func spBoxes(body string) (ids map[string]string, ticked []string) {
	ids = map[string]string{}
	for _, m := range spBox.FindAllStringSubmatch(body, -1) {
		ids[m[3]] = m[1]
		if m[2] != "" {
			ticked = append(ticked, m[3])
		}
	}
	return ids, ticked
}

// writeRPH presses Write on the Slot at address with the Standard Pembelajaran of those codes ticked.
func writeRPH(t *testing.T, s *site, address string, codes ...string) (*http.Response, string) {
	t.Helper()
	_, body := s.get(address + "/write")
	ids, _ := spBoxes(body)
	form := url.Values{}
	for _, c := range codes {
		if ids[c] == "" {
			t.Fatalf("the write page has no Standard Pembelajaran %s", c)
		}
		form.Add("sp", ids[c])
	}
	return s.post(address+"/write", form)
}

// expectTicked checks which Standard Pembelajaran the write page of the Slot at address has ticked, the suggestion.
func expectTicked(t *testing.T, s *site, address string, want ...string) {
	t.Helper()
	res, body := s.get(address + "/write")
	expectStatus(t, res, body, http.StatusOK, "")
	if _, got := spBoxes(body); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("%s suggests %v, want %v", address, got, want)
	}
}

// expectNotFound checks that the address answers 404.
func expectNotFound(t *testing.T, s *site, address string) {
	t.Helper()
	if res, _ := s.get(address); res.StatusCode != http.StatusNotFound {
		t.Errorf("GET %s got %d, want 404", address, res.StatusCode)
	}
}

var rphHeading = regexp.MustCompile(`(?s)<label for="rph-[a-z_]+">(.*?)</label>\s*<textarea[^>]*>(.*?)</textarea>`)

// headingsOf reads an RPH page as its headings and their texts, in order: the editor's labels and what is in their boxes.
func headingsOf(body string) (labels, texts []string) {
	for _, m := range rphHeading.FindAllStringSubmatch(body, -1) {
		labels, texts = append(labels, plain(m[1])), append(texts, strings.TrimSpace(html.UnescapeString(m[2])))
	}
	return labels, texts
}

func TestPressingWriteOnAnEmptySlotWritesItsRPHUnderTheKPMHeadingsFromTheDSKPsFirstStandardAndLeavesTheReflection(t *testing.T) {
	t.Parallel()
	s := rphAdmin(t)
	address := slotAddress(t, s, "2026-03-02", 0)

	// The week offers Write on the empty Slot, and none is written yet.
	_, body := s.get("/teachers/week/2026-03-02")
	expectAll(t, body, `href="`+address+`/write"`, "Write", "0 / 1 RPH")
	expectNone(t, body, "Open RPH")

	// The first RPH for the class starts at the DSKP's first Standard Pembelajaran, ticked for the Teacher; there is no RPH to read yet.
	expectNotFound(t, s, address)
	expectTicked(t, s, address, "1.1.1")
	_, body = s.get(address + "/write")
	expectAll(t, body, "Sains", "Year 4", "5 Bestari", "32 murid", "07:30 – 08:30", "1.1.2", "1.2.1", "Mengenal pasti kemahiran proses sains")

	res, body := writeRPH(t, s, address, "1.1.1")
	expectRedirect(t, res, body, address)
	_, body = s.get(address)
	labels, texts := headingsOf(body)
	wantLabels := []string{"Tema / Tajuk", "Standard Kandungan", "Standard Pembelajaran", "Objektif", "Kriteria kejayaan", "Aktiviti: permulaan", "Aktiviti: perkembangan", "Aktiviti: penutup", "BBM", "EMK", "Pentaksiran", "Refleksi"}
	wantTexts := []string{"Tema 1: Kajian Saintifik · Kemahiran Saintifik", "1.1 Memahami kemahiran saintifik", "1.1.1 Mengenal pasti kemahiran proses sains",
		testutil.FakeRPH.Objectives, testutil.FakeRPH.SuccessCriteria, testutil.FakeRPH.ActivityStart, testutil.FakeRPH.ActivityDevelopment, testutil.FakeRPH.ActivityClosing,
		testutil.FakeRPH.BBM, testutil.FakeRPH.EMK, testutil.FakeRPH.Assessment}
	if strings.Join(labels, "|") != strings.Join(wantLabels, "|") {
		t.Errorf("RPH headings are %v, want %v", labels, wantLabels)
	}
	// The reflection, last, is left empty for the Teacher to fill in after the lesson.
	if len(texts) != len(wantTexts)+1 || strings.Join(texts[:len(wantTexts)], "|") != strings.Join(wantTexts, "|") || texts[len(wantTexts)] != "" {
		t.Errorf("RPH texts are %v, want %v and an empty reflection", texts, wantTexts)
	}
	// It carries the Slot's details.
	expectAll(t, body, "Monday 2 Mar 2026", "07:30 – 08:30", "Sains", "Year 4", "5 Bestari", "32 murid")

	// The writer was told the language, subject, year, length and standards, and nothing about the class or murid.
	want := aiwriter.RPHRequest{Language: "ms", Subject: "Sains", Year: "Y4", Minutes: 60, Standards: []aiwriter.RPHStandard{
		{Theme: "Tema 1: Kajian Saintifik", Topic: "Kemahiran Saintifik", SKCode: "1.1", SKText: "Memahami kemahiran saintifik", SPCode: "1.1.1", SPText: "Mengenal pasti kemahiran proses sains"}}}
	if got := s.ai.RPHRequests(); len(got) != 1 || got[0].Language != want.Language || got[0].Subject != want.Subject || got[0].Year != want.Year ||
		got[0].Minutes != want.Minutes || len(got[0].Standards) != 1 || got[0].Standards[0] != want.Standards[0] {
		t.Errorf("the writer was asked %#v, want %#v", got, want)
	}

	// The week and the year now count it and link to it, and no Write is left.
	_, body = s.get("/teachers/week/2026-03-02")
	expectAll(t, body, `href="`+address+`"`, "Open RPH", "1 / 1 RPH")
	expectNone(t, body, address+"/write")
	if got := yearOf(t, s, "/teachers/year", "en"); !strings.Contains(strings.Join(got, "\n"), "This week 1 / 1 RPH") {
		t.Errorf("the year shows %v, want this week 1 / 1", got)
	}
	// A written Slot is not written again: no second AI call.
	res, body = s.post(address+"/write", url.Values{"sp": {"1"}})
	expectRedirect(t, res, body, address)
	res, body = s.get(address + "/write")
	expectRedirect(t, res, body, address)
	if n := len(s.ai.RPHRequests()); n != 1 {
		t.Errorf("the writer was asked %d times, want once", n)
	}
}

func TestTheSuggestedStandardFollowsOnFromTheFurthestThisClassAndSubjectReachedInDSKPOrderAndTheTeacherMayPickSeveral(t *testing.T) {
	t.Parallel()
	s := rphAdmin(t)
	// The same Slot on the next Mondays has an address of its own each.
	d1, d2, d3 := slotAddress(t, s, "2026-03-02", 0), slotAddress(t, s, "2026-03-09", 0), slotAddress(t, s, "2026-03-16", 0)

	// Written out of date order: 9 March first, with the second standard; then 2 March follows on in DSKP order, not date order.
	expectTicked(t, s, d2, "1.1.1")
	res, body := writeRPH(t, s, d2, "1.1.2")
	expectRedirect(t, res, body, d2)
	expectTicked(t, s, d1, "1.2.1")

	// A Teacher may change the suggestion and pick several: the furthest of them counts.
	res, body = writeRPH(t, s, d1, "1.1.1", "1.2.1")
	expectRedirect(t, res, body, d1)
	_, body = s.get(d1)
	_, texts := headingsOf(body)
	if len(texts) < 3 || texts[1] != "1.1 Memahami kemahiran saintifik\n1.2 Menjalankan penyiasatan" || texts[2] != "1.1.1 Mengenal pasti kemahiran proses sains\n1.2.1 Membuat hipotesis" {
		t.Errorf("several standards read %q, want both with their Standard Kandungan", texts)
	}
	if got := s.ai.RPHRequests(); len(got) != 2 || len(got[1].Standards) != 2 {
		t.Errorf("the writer was asked %#v, want the two standards picked in the second", got)
	}

	// After the DSKP's last Standard Pembelajaran there is none further: the last is suggested again.
	expectTicked(t, s, d3, "1.2.1")
}

func TestSeveralClassesTaughtTogetherAreOneClassGroupForTheNextStandardWhateverOrderTheyAreNamedIn(t *testing.T) {
	t.Parallel()
	s := rphAdmin(t)
	s.addSlot(slotForm("day", "2", "classes", "5 Bestari, 5 Cemerlang"))
	s.addSlot(slotForm("day", "3", "classes", "5 Cemerlang, 5 Bestari"))
	s.addSlot(slotForm("day", "4", "classes", "5 Cemerlang"))
	mon, tue, wed, thu := slotAddress(t, s, "2026-03-02", 0), slotAddress(t, s, "2026-03-03", 1), slotAddress(t, s, "2026-03-04", 2), slotAddress(t, s, "2026-03-05", 3)

	res, body := writeRPH(t, s, tue, "1.1.1")
	expectRedirect(t, res, body, tue)
	expectTicked(t, s, wed, "1.1.2") // the same group
	expectTicked(t, s, thu, "1.1.1") // one of its classes alone is another
	expectTicked(t, s, mon, "1.1.1") // as is another group's
}

func TestTheRPHIsInItsDSKPsLanguageAndKeepsTheSlotsDetailsWhenMySchedulePartsWithTheSlot(t *testing.T) {
	t.Parallel()
	s := myScheduleAdmin(t, "selangor", mon2)
	res, body := s.uploadDSKP("Sains", "Y4", "en", "dskp.pdf", pdfFile)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	s.application.WaitForDSKPReads()
	s.post(res.Header.Get("Location")+"/publish", nil)
	s.addSlot(slotForm("murid", "32"))
	address := slotAddress(t, s, "2026-03-02", 0)

	res, body = writeRPH(t, s, address, "1.1.1")
	expectRedirect(t, res, body, address)
	if got := s.ai.RPHRequests(); len(got) != 1 || got[0].Language != "en" {
		t.Fatalf("the writer was asked %#v, want English", got)
	}
	// Its headings are in English whatever the page's language is.
	for _, lang := range []string{"en", "ms"} {
		_, body = s.getAsking(address, lang)
		labels, _ := headingsOf(body)
		if got := strings.Join(labels, "|"); got != "Theme / Topic|Content Standard|Learning Standard|Objectives|Success criteria|Activities: start|Activities: development|Activities: closing|Teaching aids|Cross-curricular elements|Assessment|Reflection" {
			t.Errorf("in %s the headings are %s", lang, got)
		}
	}

	// The Teacher removes the Slot from this week on: its RPH stays on its day, with what it had, and the week no longer counts it.
	ref := strings.TrimPrefix(address, "/teachers/rph/2026-03-02/")
	res, body = s.post("/teachers/schedule/"+ref+"/delete", nil)
	expectRedirect(t, res, body, "/teachers/schedule")
	_, body = s.get(address)
	expectAll(t, body, "Sains", "5 Bestari", "32 murid", "07:30 – 08:30")
	_, body = s.get("/teachers/week/2026-03-02")
	expectAll(t, body, "No Slots")
	expectNone(t, body, "/ 1 RPH")
	if got := yearOf(t, s, "/teachers/year", "en"); !strings.Contains(strings.Join(got, "\n"), "This week No Slots") {
		t.Errorf("the year shows %v, want this week with no Slots", got)
	}
	// but a Slot that is no longer there cannot be written for on another day.
	expectNotFound(t, s, "/teachers/rph/2026-03-09/"+ref+"/write")
}

func TestAFailedWriteShowsAnErrorStoresNothingAndLeavesTheSlotEmptyToWriteAgain(t *testing.T) {
	t.Parallel()
	s := rphAdmin(t)
	address := slotAddress(t, s, "2026-03-02", 0)

	for name, replies := range map[string][]testutil.FakeRPHReply{
		"an outage":     {{Err: aiwriter.ErrUnavailable}},
		"a wrong shape": {{}, {}}, // blank headings twice
		"a spent limit": {{Err: aiwriter.ErrOverLimit}},
		"no AI":         {{Err: aiwriter.ErrNotConfigured}},
		"a bad reply":   {{Err: aiwriter.ErrBadShape}, {Err: aiwriter.ErrBadShape}},
	} {
		s.ai.ReplyRPHs(replies...)
		res, body := writeRPH(t, s, address, "1.1.1")
		expectStatus(t, res, body, http.StatusServiceUnavailable, "CAVELMS could not write this RPH")
		expectAll(t, body, "Nothing was kept", `name="sp"`)
		_, body = s.get("/teachers/week/2026-03-02")
		expectAll(t, body, "0 / 1 RPH", address+"/write")
		if res, _ := s.get(address); res.StatusCode != http.StatusNotFound {
			t.Errorf("after %s the Slot has an RPH", name)
		}
	}
	// The page ticks again what the Teacher had ticked.
	s.ai.ReplyRPHs(testutil.FakeRPHReply{Err: aiwriter.ErrUnavailable})
	res, body := writeRPH(t, s, address, "1.1.2")
	expectStatus(t, res, body, http.StatusServiceUnavailable, "")
	if _, ticked := spBoxes(body); strings.Join(ticked, ",") != "1.1.2" {
		t.Errorf("after a failure the page ticks %v, want what was ticked", ticked)
	}

	// Written again, it is written.
	res, body = writeRPH(t, s, address, "1.1.1")
	expectRedirect(t, res, body, address)
}

func TestAWriteNeedsOneToTenStandardsOfTheSlotsDSKPAndASchoolDayWithThatSlot(t *testing.T) {
	t.Parallel()
	s := rphAdmin(t)
	address := slotAddress(t, s, "2026-03-02", 0)
	_, form := s.get(address + "/write")
	ids, _ := spBoxes(form)

	for _, v := range []url.Values{{}, {"sp": {"999999"}}, {"sp": {"x"}}} {
		res, body := s.post(address+"/write", v)
		expectStatus(t, res, body, http.StatusUnprocessableEntity, "Pick at least one Standard Pembelajaran")
		if _, ticked := spBoxes(body); len(ticked) != 1 || ticked[0] != "1.1.1" {
			t.Errorf("the page ticks %v after %v, want the suggestion", ticked, v)
		}
	}
	// A Standard Pembelajaran of another DSKP is not this Slot's.
	var sps []aiwriter.SP
	for i := 1; i <= 11; i++ {
		sps = append(sps, aiwriter.SP{Code: "1.1." + strconv.Itoa(i), Text: "Standard " + strconv.Itoa(i)})
	}
	s.ai.ReplyDSKPs(testutil.FakeDSKPReply{SKs: []aiwriter.SK{{Grouping: "Tema", Topic: "Nombor", Code: "1.1", Text: "Nombor bulat", SPs: sps}}})
	s.publishedDSKP("Matematik", "Y5")
	s.addSlot(slotForm("day", "2", "subject", "Matematik", "year", "Y5", "classes", "5 Dinamik"))
	maths := slotAddress(t, s, "2026-03-03", 1)
	_, form = s.get(maths + "/write")
	mathsIDs, _ := spBoxes(form)
	res, body := s.post(address+"/write", url.Values{"sp": {ids["1.1.1"], mathsIDs["1.1.1"]}})
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Pick at least one Standard Pembelajaran")
	// And no more than ten.
	every := url.Values{}
	for _, id := range mathsIDs {
		every.Add("sp", id)
	}
	res, body = s.post(maths+"/write", every)
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "no more than 10")
	if n := len(s.ai.RPHRequests()); n != 0 {
		t.Errorf("the writer was asked %d times for refused writes, want none", n)
	}
	delete(mathsIDs, "1.1.11")
	every = url.Values{}
	for _, id := range mathsIDs {
		every.Add("sp", id)
	}
	res, body = s.post(maths+"/write", every)
	expectRedirect(t, res, body, maths)
	if got := s.ai.RPHRequests(); len(got) != 1 || len(got[0].Standards) != 10 {
		t.Errorf("the writer was asked %#v, want ten standards", got)
	}

	// Another day of the Slot's week, an unknown Slot, a bad date, a weekend and a bad Slot: not found.
	ref := strings.TrimPrefix(address, "/teachers/rph/2026-03-02/")
	for _, path := range []string{"/teachers/rph/2026-03-03/" + ref, "/teachers/rph/2026-03-02/999999", "/teachers/rph/soon/" + ref, "/teachers/rph/2026-03-07/" + ref, "/teachers/rph/2026-03-02/x", "/teachers/rph/2026-02-30/" + ref} {
		expectNotFound(t, s, path)
		expectNotFound(t, s, path+"/write")
		if res, _ := s.post(path+"/write", url.Values{"sp": {ids["1.1.1"]}}); res.StatusCode != http.StatusNotFound {
			t.Errorf("POST %s/write got %d, want 404", path, res.StatusCode)
		}
	}
	// A public holiday of the Teacher's state has no Slot to write for, as the week shows.
	res, body = s.post("/admin/takwim/2026/B", yearTakwim())
	expectStatus(t, res, body, http.StatusSeeOther, "")
	expectNotFound(t, s, "/teachers/rph/2026-03-09/"+ref+"/write")
	expectTicked(t, s, "/teachers/rph/2026-03-16/"+ref, "1.1.1")
}

func TestASlotWithNoDSKPSaysNoDSKPYetAndWritesNothing(t *testing.T) {
	t.Parallel()
	s := rphAdmin(t)
	s.addSlot(slotForm("day", "2", "subject", "Matematik", "year", "Y5", "classes", "5 Dinamik"))
	address := slotAddress(t, s, "2026-03-03", 1)

	// The Admin may upload a DSKP, so the page links to uploading it.
	res, body := s.get(address + "/write")
	expectStatus(t, res, body, http.StatusOK, "No DSKP yet")
	expectAll(t, body, "Matematik", "Year 5", `href="/teachers#dskps"`, "Upload your own DSKP")
	expectNone(t, body, `name="sp"`, "Write the RPH")
	res, body = s.post(address+"/write", url.Values{"sp": {"1"}})
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "No DSKP yet")
	if n := len(s.ai.RPHRequests()); n != 0 {
		t.Errorf("the writer was asked %d times for a Slot with no DSKP, want none", n)
	}
	_, body = s.getAsking(address+"/write", "ms")
	expectAll(t, body, "Belum ada DSKP")

	// The week says so on the Slot itself, with the way to upload it, while the Slot with a DSKP still offers Write.
	_, body = s.get("/teachers/week/2026-03-02")
	expectAll(t, body, "No DSKP yet", `href="/teachers#dskps"`, slotAddress(t, s, "2026-03-02", 0)+"/write")
	expectNone(t, body, address+"/write")
}

func TestATeacherOnTheTrialIsToldTheDSKPIsMissingAndAProTeacherLinkedToUploadingItAndTheAdminSeesItOnTheMissingList(t *testing.T) {
	t.Parallel()
	admin := myScheduleAdmin(t, "selangor", mon2)
	admin.application.OpenPreview()
	teacher := newDSKPTeacher(admin) // Ada, on the trial
	res, body := teacher.post("/teachers/profile", url.Values{"subjects": {"Sains, Matematik"}, "years": {"Y4", "Y5"}, "state": {"selangor"}})
	expectRedirect(t, res, body, "/teachers")
	teacher.addSlot(slotForm("subject", "Matematik", "year", "Y5", "classes", "5 Dinamik"))
	address := slotAddress(t, teacher, "2026-03-02", 0)

	res, body = teacher.get(address + "/write")
	expectStatus(t, res, body, http.StatusOK, "No DSKP yet")
	expectAll(t, body, "Uploading a DSKP needs Teachers Portal Pro")
	expectNone(t, body, `href="/teachers#dskps"`)

	// Her Slot is on the Admin's missing list, once.
	_, body = teacher.get("/teachers/week/2026-03-02")
	expectAll(t, body, "No DSKP yet", "Uploading a DSKP needs Teachers Portal Pro")
	expectNone(t, body, `href="/teachers#dskps"`, address+"/write")
	_, body = admin.get("/admin/dskps/teacher-uploads")
	expectAll(t, body, "Matematik", "Year 5")

	// With Teachers Portal Pro the page links to uploading it.
	admin.ageTrial(20)
	admin.giveTeacherPro("ada@example.com", "month")
	_, body = teacher.get(address + "/write")
	expectAll(t, body, "No DSKP yet", `href="/teachers#dskps"`)
	expectNone(t, body, "needs Teachers Portal Pro")
	_, body = teacher.get("/teachers/week/2026-03-02")
	expectAll(t, body, "No DSKP yet", `href="/teachers#dskps"`)

	// The library getting it takes it off the list, and the Teacher writes.
	admin.publishedDSKP("Matematik", "Y5")
	_, body = admin.get("/admin/dskps/teacher-uploads")
	expectNone(t, body, "Matematik")
	res, body = writeRPH(t, teacher, address, "1.1.1")
	expectRedirect(t, res, body, address)
}

func TestWritingNeedsARunningTrialOrProAndOtherTeachersCannotReadOurRPHs(t *testing.T) {
	t.Parallel()
	admin := rphAdmin(t)
	admin.application.OpenPreview()
	teacher := newDSKPTeacher(admin)
	res, body := teacher.post("/teachers/profile", url.Values{"subjects": {"Sains"}, "years": {"Y4"}, "state": {"selangor"}})
	expectRedirect(t, res, body, "/teachers")
	teacher.addSlot(slotForm())
	address := slotAddress(t, teacher, "2026-03-02", 0)

	// On the trial she writes; the Admin has no RPH at her Slot's address.
	res, body = writeRPH(t, teacher, address, "1.1.1")
	expectRedirect(t, res, body, address)
	_, body = teacher.get(address)
	expectAll(t, body, "Objektif")
	expectNotFound(t, admin, address)

	// Once the trial and Pro have ended she can no longer write, and is sent to the portal's pay page.
	next := slotAddress(t, teacher, "2026-03-09", 0)
	admin.ageTrial(20)
	res, body = teacher.get(next + "/write")
	expectRedirect(t, res, body, "/teachers")
	res, body = teacher.post(next+"/write", url.Values{"sp": {"1"}})
	expectRedirect(t, res, body, "/teachers")
	// Nor can she rewrite, which asks the AI too.
	res, body = teacher.post(address+"/rewrite", url.Values{})
	expectRedirect(t, res, body, "/teachers")
	if n := len(admin.ai.RPHRequests()); n != 1 {
		t.Errorf("the writer was asked %d times, want only the write on her trial", n)
	}
}

func TestTheNewPortalsRPHPagesAreAnAdminPreviewUntilItsRelease(t *testing.T) {
	t.Parallel()
	admin := rphAdmin(t)
	address := slotAddress(t, admin, "2026-03-02", 0)
	other := admin.second()
	other.loginAsNewLearner("Bea", "bea@example.com", teachersPassword)
	other.saveTeacherProfile("Sains", "Y4")
	for _, suffix := range []string{"", "/write", "/copy"} {
		expectNotFound(t, other, address+suffix)
	}
	for _, suffix := range []string{"/write", "", "/delete", "/copy", "/rewrite"} {
		if res, _ := other.post(address+suffix, url.Values{"sp": {"1"}}); res.StatusCode != http.StatusNotFound {
			t.Errorf("POST %s%s got %d for a Teacher, want 404", address, suffix, res.StatusCode)
		}
	}
}

func TestTheWriteLinkAndTheRPHPagesAreInMalayWhenTheLanguageIsMalay(t *testing.T) {
	t.Parallel()
	s := rphAdmin(t)
	address := slotAddress(t, s, "2026-03-02", 0)
	_, body := s.getAsking("/teachers/week/2026-03-02", "ms")
	expectAll(t, body, "Tulis", "0 / 1 RPH")
	_, body = s.getAsking(address+"/write", "ms")
	expectAll(t, body, "Tulis RPH", "Standard Pembelajaran", "1.1.1", "Cadangan")
	res, body := writeRPH(t, s, address, "1.1.1")
	expectRedirect(t, res, body, address)
	_, body = s.getAsking("/teachers/week/2026-03-02", "ms")
	expectAll(t, body, "Buka RPH")
	_, body = s.getAsking(address, "ms")
	expectAll(t, body, "Isnin 2 Mac 2026", "Ditulis")
	s.ai.ReplyRPHs(testutil.FakeRPHReply{Err: aiwriter.ErrUnavailable})
	s.switchLanguage("ms", "/teachers")
	res, body = writeRPH(t, s, slotAddress(t, s, "2026-03-09", 0), "1.1.1")
	expectStatus(t, res, body, http.StatusServiceUnavailable, "CAVELMS tidak dapat menulis RPH ini")
}

func TestTheWeeksRPHCountFollowsTheDaysItShowsSoAHolidayOverAnRPHsDayTakesItOutOfTheCount(t *testing.T) {
	t.Parallel()
	s := rphAdmin(t)
	s.addSlot(slotForm("day", "3"))
	monday := slotAddress(t, s, "2026-03-09", 0)
	res, body := writeRPH(t, s, monday, "1.1.1")
	expectRedirect(t, res, body, monday)
	expectWeekPage(t, s, "/teachers/week/2026-03-09", "en", "Monday 9 Mar: 07:30 – 08:30 Sains · Year 4 5 Bestari 32 murid", "Tuesday 10 Mar: No Slots",
		"Wednesday 11 Mar: 07:30 – 08:30 Sains · Year 4 5 Bestari", "Thursday 12 Mar: No Slots", "Friday 13 Mar: No Slots")
	_, body = s.get("/teachers/week/2026-03-09")
	expectAll(t, body, "1 / 2 RPH")

	// The Takwim then gives Monday the 9th a public holiday of Selangor: the week has one Slot, still empty.
	res, body = s.post("/admin/takwim/2026/B", yearTakwim())
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = s.get("/teachers/week/2026-03-09")
	expectAll(t, body, "0 / 1 RPH", `href="`+monday+`"`) // the RPH is still listed under its day, now a holiday
	if got := yearOf(t, s, "/teachers/year", "en"); !slices.Contains(got, "M10 9 Mar – 13 Mar 0 / 1 RPH") {
		t.Errorf("the year shows %v, want M10 0 / 1", got)
	}
	res, body = s.get(monday) // what was written is still there
	expectStatus(t, res, body, http.StatusOK, "Sains")
}

func TestADayOffsSlotsOfferNoWriteAndTheirRPHsLeaveTheWeeksCount(t *testing.T) {
	t.Parallel()
	s := rphAdmin(t)
	s.addSlot(slotForm("day", "3"))
	monday, wednesday := slotAddress(t, s, "2026-03-09", 0), slotAddress(t, s, "2026-03-11", 1)
	res, body := writeRPH(t, s, monday, "1.1.1")
	expectRedirect(t, res, body, monday)

	// Monday, already written, becomes a Day off: its Slot and its RPH both leave the week's count.
	s.dayOff("2026-03-09")
	_, body = s.get("/teachers/week/2026-03-09")
	expectAll(t, body, "0 / 1 RPH")
	res, body = s.get(monday) // what was written before the Day off is still there
	expectStatus(t, res, body, http.StatusOK, "Sains")

	// Wednesday, empty, becomes a Day off: it offers no Write and refuses one.
	s.dayOff("2026-03-11")
	_, body = s.get("/teachers/week/2026-03-09")
	if strings.Contains(body, wednesday+"/write") {
		t.Error("a Day off's Slot offers Write")
	}
	expectNotFound(t, s, wednesday+"/write")
	if res, _ := s.post(wednesday+"/write", url.Values{"sp": {"1"}}); res.StatusCode != http.StatusNotFound {
		t.Errorf("POST write on a Day off got %d, want 404", res.StatusCode)
	}
}

func TestAnRPHOnADayTheWeekDoesNotShowIsStillListedOnItAsKeptFromThisWeek(t *testing.T) {
	t.Parallel()
	// The week turns into a school holiday week after the RPH was written: the page has no days, and lists the RPH.
	s := rphAdmin(t)
	monday := slotAddress(t, s, "2026-03-09", 0)
	res, body := writeRPH(t, s, monday, "1.1.1")
	expectRedirect(t, res, body, monday)
	form := groupBYear()
	form["holiday_start"], form["holiday_end"] = []string{"2026-03-09", "2026-03-21"}, []string{"2026-03-13", "2026-03-29"}
	res, body = s.post("/admin/takwim/2026/B", withDo(form, "save"))
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = s.get("/teachers/week/2026-03-09")
	expectAll(t, body, "School holiday: no school this week.", "Kept from this week", "Sains", "5 Bestari", `href="`+monday+`"`)

	// A Teacher who moves from Selangor (Monday to Friday) to Kedah (Sunday to Thursday) loses Friday from the week; its RPH is kept.
	s = rphAdmin(t)
	s.addSlot(slotForm("day", "5"))
	friday := slotAddress(t, s, "2026-03-13", 1)
	res, body = writeRPH(t, s, friday, "1.1.1")
	expectRedirect(t, res, body, friday)
	_, body = s.get("/teachers/week/2026-03-09")
	expectNone(t, body, "Kept from this week")
	res, body = s.post("/teachers/profile", url.Values{"subjects": {"Sains, Matematik"}, "years": {"Y4", "Y5"}, "state": {"kedah"}})
	expectRedirect(t, res, body, "/teachers")
	_, body = s.get("/teachers/week/2026-03-09")
	expectAll(t, body, "Kept from this week", "Friday 13 Mar", `href="`+friday+`"`)
	expectAll(t, body, "0 / 1 RPH") // Monday's Slot is the week's only one: the kept RPH does not count
}

func TestARPHOnADayThatBecamePublicHolidayIsStillListedUnderIt(t *testing.T) {
	t.Parallel()
	s := rphAdmin(t)
	monday := slotAddress(t, s, "2026-03-09", 0)
	res, body := writeRPH(t, s, monday, "1.1.1")
	expectRedirect(t, res, body, monday)
	res, body = s.post("/admin/takwim/2026/B", yearTakwim()) // Hari Contoh, 9 March, in Selangor
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = s.get("/teachers/week/2026-03-09")
	expectAll(t, body, "Public holiday: Hari Contoh", "Sains", `href="`+monday+`"`)
}
