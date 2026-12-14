package app_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/aiwriter"
	"github.com/H4fizWasabie/cave-lms/internal/testutil"
)

// bulkUpload posts the library's many-at-once upload as the logged-in Admin and returns the page it leads to,
// /admin/dskps-bulk/<token>.
func (s *site) bulkUpload(files ...upload) string {
	s.t.Helper()
	res, body := s.postFiles("/admin/dskps-bulk", files...)
	expectStatus(s.t, res, body, http.StatusSeeOther, "")
	if !strings.HasPrefix(res.Header.Get("Location"), "/admin/dskps-bulk/") {
		s.t.Fatalf("the upload led to %q, want a page under /admin/dskps-bulk/", res.Header.Get("Location"))
	}
	return res.Header.Get("Location")
}

// confirmBulk posts the bulk page's form: each of the DSKPs of ids confirmed with the subject, year and language given
// for it, and a DSKP given no subject left out.
func (s *site) confirmBulk(page string, confirmed map[int][3]string, leftOut ...int) (*http.Response, string) {
	s.t.Helper()
	form := url.Values{}
	for id, c := range confirmed {
		form.Set(fmt.Sprintf("subject-%d", id), c[0])
		form.Set(fmt.Sprintf("year-%d", id), c[1])
		form.Set(fmt.Sprintf("language-%d", id), c[2])
	}
	for _, id := range leftOut {
		form.Set(fmt.Sprintf("year-%d", id), "Y4")
		form.Set(fmt.Sprintf("skip-%d", id), "on")
	}
	return s.post(page, form)
}

func TestTheDSKPLibraryTakesManyPDFsInOneUpload(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	_, body := s.get("/admin/dskps")
	expectAll(t, body, `action="/admin/dskps-bulk"`, `multiple`, "Upload many DSKPs")
	s.ai.DSKPOff()
	_, body = s.get("/admin/dskps")
	expectNone(t, body, `action="/admin/dskps-bulk"`)
	res, body := s.postFiles("/admin/dskps-bulk", upload{"sains.pdf", pdfFile})
	expectStatus(t, res, body, http.StatusServiceUnavailable, "DSKP reading is off")
	if got := s.ai.CoverRequests(); len(got) != 0 {
		t.Fatalf("an upload while reading is off was read: %d requests", len(got))
	}
}

func TestOnlyTheAdminUploadsManyDSKPs(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	res, body := s.postFiles("/admin/dskps-bulk", upload{"sains.pdf", pdfFile})
	expectRedirect(t, res, body, "/login")
	teacher := newDSKPTeacher(s)
	res, body = teacher.postFiles("/admin/dskps-bulk", upload{"sains.pdf", pdfFile})
	expectStatus(t, res, body, http.StatusForbidden, "")
	res, body = teacher.get("/admin/dskps-bulk/abc")
	expectStatus(t, res, body, http.StatusForbidden, "")
	if got := s.ai.CoverRequests(); len(got) != 0 {
		t.Fatalf("a Teacher's upload was read: %d requests", len(got))
	}
}

func TestEachPDFOfABulkUploadHasItsCoverReadAndWaitsForTheAdminToConfirmItBeforeAnyStandardIsRead(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	s.ai.ReplyCovers(
		testutil.FakeCoverReply{Cover: aiwriter.Cover{Subject: "Sains", Year: "Y4", Language: "ms"}},
		testutil.FakeCoverReply{Cover: aiwriter.Cover{Subject: "English Language", Year: "F2", Language: "en"}},
	)
	release := s.ai.HoldCovers()

	page := s.bulkUpload(upload{"sains-tahun-4.pdf", pdfFile}, upload{"english-form-2.pdf", pdfFile}) // answers without waiting
	_, body := s.get(page)
	expectAll(t, body, "sains-tahun-4.pdf", "english-form-2.pdf", "Reading the cover")
	expectNone(t, body, `name="subject-1"`, "Confirm and read")

	release()
	s.application.WaitForDSKPReads()
	_, body = s.get(page)
	expectAll(t, body, "sains-tahun-4.pdf", "english-form-2.pdf", "Confirm and read", `action="`+page+`"`,
		`name="subject-1" value="Sains"`, `name="subject-2" value="English Language"`,
		`<option value="Y4" selected>`, `<option value="F2" selected>`, `<option value="ms" selected>`, `<option value="en" selected>`)
	expectNone(t, body, "Reading the cover")
	if got := s.ai.CoverRequests(); len(got) != 2 {
		t.Fatalf("%d covers were read, want 2", len(got))
	}

	// Nothing is in the library, and no standard was read, until the Admin confirms.
	_, body = s.get("/admin/dskps")
	expectAll(t, body, "No DSKP has been uploaded yet.")
	if got := s.ai.DSKPRequests(); len(got) != 0 {
		t.Fatalf("%d DSKPs were read before the Admin confirmed", len(got))
	}
}

func TestTheAdminCorrectsACoverReadingAndConfirmsAndEachDSKPIsReadInTheBackgroundAndLeftADraft(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	s.ai.ReplyCovers(
		testutil.FakeCoverReply{Cover: aiwriter.Cover{Subject: "Sains", Year: "Y4", Language: "ms"}},
		testutil.FakeCoverReply{Cover: aiwriter.Cover{Subject: "Matematik", Year: "Y5", Language: "ms"}},
	)
	page := s.bulkUpload(upload{"a.pdf", pdfFile}, upload{"b.pdf", pdfFile})
	s.application.WaitForDSKPReads()
	release := s.ai.HoldDSKPs()

	res, body := s.confirmBulk(page, map[int][3]string{1: {"Sains", "Y4", "ms"}, 2: {"Mathematics", "Y6", "en"}})
	expectRedirect(t, res, body, "/admin/dskps")
	_, body = s.get("/admin/dskps")
	expectAll(t, body, "Sains", "Mathematics", "Year 4", "Year 6", "English", "Reading")
	expectNone(t, body, "Matematik")

	release()
	s.application.WaitForDSKPReads()
	_, body = s.get("/admin/dskps")
	expectAll(t, body, "Sains", "Mathematics", "Draft", "2 SK, 3 SP")
	expectNone(t, body, "Reading", "Published")
	languages := map[string]bool{}
	for _, r := range s.ai.DSKPRequests() {
		languages[r.Language] = true
	}
	if got := s.ai.DSKPRequests(); len(got) != 2 || !languages["ms"] || !languages["en"] {
		t.Fatalf("DSKP reads = %d in languages %v, want 2: one Malay and one in the corrected English", len(got), languages)
	}
	// Each is a draft the Admin publishes as today; the page is gone once nothing waits on it.
	_, body = s.get("/admin/dskps/1")
	expectAll(t, body, "Sains", "This DSKP is a draft: Teachers cannot see it.", "/publish")
	res, body = s.get(page)
	expectStatus(t, res, body, http.StatusNotFound, "")
	// Confirming again starts nothing more.
	res, body = s.confirmBulk(page, map[int][3]string{1: {"Sains", "Y4", "ms"}})
	expectStatus(t, res, body, http.StatusNotFound, "")
	s.application.WaitForDSKPReads()
	if got := s.ai.DSKPRequests(); len(got) != 2 {
		t.Fatalf("%d DSKP reads after confirming twice, want 2", len(got))
	}
}

func TestAConfirmationWithoutASubjectYearOrLanguageStartsNothingAndGivesTheFormBack(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	page := s.bulkUpload(upload{"a.pdf", pdfFile}, upload{"b.pdf", pdfFile})
	s.application.WaitForDSKPReads()
	for _, c := range []struct {
		name string
		do   [3]string
		want string
	}{
		{"no subject", [3]string{" ", "Y4", "ms"}, "Enter the subject"},
		{"a long subject", [3]string{strings.Repeat("x", 101), "Y4", "ms"}, "Enter the subject"},
		{"a year nobody teaches", [3]string{"Sains", "Y7", "ms"}, "Pick the year."},
		{"another language", [3]string{"Sains", "Y4", "fr"}, "Pick the language of the DSKP."},
	} {
		res, body := s.confirmBulk(page, map[int][3]string{1: {"Matematik", "Y5", "ms"}, 2: c.do})
		expectStatus(t, res, body, http.StatusUnprocessableEntity, c.want)
		expectAll(t, body, "b.pdf", `name="subject-1" value="Matematik"`) // the other one is not lost, nor started
	}
	s.application.WaitForDSKPReads()
	if got := s.ai.DSKPRequests(); len(got) != 0 {
		t.Fatalf("%d DSKPs were read after refused confirmations", len(got))
	}
	_, body := s.get("/admin/dskps")
	expectAll(t, body, "No DSKP has been uploaded yet.")
	_, body = s.get(page)
	expectAll(t, body, "Confirm and read", "a.pdf", "b.pdf")
}

func TestTheAdminLeavesOutADSKPOfABulkUploadAndTheRestAreReadAndTheLeftOutOneIsForgotten(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	page := s.bulkUpload(upload{"a.pdf", pdfFile}, upload{"b.pdf", pdfFile})
	s.application.WaitForDSKPReads()
	res, body := s.confirmBulk(page, map[int][3]string{1: {"Sains", "Y4", "ms"}}, 2)
	expectRedirect(t, res, body, "/admin/dskps")
	s.application.WaitForDSKPReads()
	if got := s.ai.DSKPRequests(); len(got) != 1 {
		t.Fatalf("%d DSKPs were read, want the one confirmed", len(got))
	}
	_, body = s.get("/admin/dskps")
	if n := strings.Count(body, `href="/admin/dskps/`); n < 1 || strings.Contains(body, "/admin/dskps/2") {
		t.Errorf("the library links %d DSKPs, including one left out:\n%s", n, body)
	}
}

func TestUploadsThatFailAreListedWithTheirReasonAndOnlyTheOthersAreConfirmed(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	s.ai.ReplyCovers(
		testutil.FakeCoverReply{Cover: aiwriter.Cover{Subject: "Sains", Year: "Y4", Language: "ms"}},
		testutil.FakeCoverReply{Err: aiwriter.ErrUnavailable},
		testutil.FakeCoverReply{Err: aiwriter.ErrBadShape},
		testutil.FakeCoverReply{Err: aiwriter.ErrBadShape},
	)
	big := append([]byte("%PDF-"), make([]byte, 30<<20)...)
	page := s.bulkUpload(
		upload{"good.pdf", pdfFile},
		upload{"photo.pdf", jpegFile},
		upload{"huge.pdf", big},
		upload{"offline.pdf", pdfFile},
		upload{"scan.pdf", pdfFile},
	)
	s.application.WaitForDSKPReads()
	_, body := s.get(page)
	expectAll(t, body, "These uploads failed",
		"photo.pdf", "Upload the DSKP as a PDF file.",
		"huge.pdf", "This file is too large.",
		"offline.pdf", "the AI service is unavailable.",
		"scan.pdf", "could not read its subject, year and language from the cover")
	expectAll(t, body, `name="subject-1" value="Sains"`)
	expectNone(t, body, `name="subject-2"`, `name="subject-3"`, `name="subject-4"`, `name="subject-5"`)
	if got := s.ai.CoverRequests(); len(got) != 4 { // the cover of a file that is no PDF is not even sent; scan.pdf is asked twice
		t.Fatalf("%d covers were read, want 3 files, 4 asks", len(got))
	}

	res, body := s.confirmBulk(page, map[int][3]string{1: {"Sains", "Y4", "ms"}})
	expectRedirect(t, res, body, page) // the failures stay in view, to retry
	_, body = s.get(page)
	expectAll(t, body, "photo.pdf", "huge.pdf", "offline.pdf", "scan.pdf")
	expectNone(t, body, "Confirm and read", "good.pdf")
}

func TestABulkUploadNeedsAPDFAndNoMoreThanTwentyOfThem(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	res, body := s.post("/admin/dskps-bulk", url.Values{})
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Upload the DSKP as a PDF file.")
	var many []upload
	for i := range 21 {
		many = append(many, upload{fmt.Sprintf("d%d.pdf", i), pdfFile})
	}
	res, body = s.postFiles("/admin/dskps-bulk", many...)
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Pick up to 20 PDFs at once.")
	s.application.WaitForDSKPReads()
	if got := s.ai.CoverRequests(); len(got) != 0 {
		t.Fatalf("%d covers were read from refused uploads", len(got))
	}
	res, body = s.get("/admin/dskps-bulk/nothing")
	expectStatus(t, res, body, http.StatusNotFound, "")
}

func TestTheBulkUploadScreensAndTheirFailuresAreInMalay(t *testing.T) {
	t.Parallel()
	s := adminIn(t, "ms")
	_, body := s.get("/admin/dskps")
	expectLanguage(t, body, "ms", "Muat naik banyak DSKP")
	s.ai.ReplyCovers(testutil.FakeCoverReply{Err: aiwriter.ErrUnavailable})
	page := s.bulkUpload(upload{"sains.pdf", pdfFile}, upload{"gambar.pdf", jpegFile})
	s.application.WaitForDSKPReads()
	_, body = s.get(page)
	expectLanguage(t, body, "ms", "Muat naik ini gagal")
	expectAll(t, body, "sains.pdf", "perkhidmatan AI tidak tersedia.", "gambar.pdf", "Muat naik DSKP sebagai fail PDF.")
}
