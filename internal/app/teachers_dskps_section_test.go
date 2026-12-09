package app_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/aiwriter"
	"github.com/H4fizWasabie/cave-lms/internal/testutil"
)

func TestTheUploadPageIsGoneAndItsAddressLeadsToTheYourDSKPsSection(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	teacher := newProDSKPTeacher(s)
	for _, who := range []*site{teacher, s, s.second()} { // a Visitor is shown the public page at the portal
		res, body := who.get("/teachers/upload")
		expectRedirect(t, res, body, "/teachers#dskps")
	}
	_, body := teacher.get("/teachers")
	expectNone(t, body, `href="/teachers/upload"`)
	expectAll(t, body, `id="dskps"`, `href="#dskp-subject"`) // the picker's link to the section's form
}

func TestARefusedUploadComesBackAsTheRPHPageWithTheSectionSayingWhyAndTheFormAsPosted(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	s.publishedDSKP("Matematik", "Y5")
	teacher := newProDSKPTeacher(s)
	res, body := teacher.uploadOwnDSKP("Sains Tahun 4", "Y5", "en", jpegFile)
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Upload the DSKP as a PDF file.")
	expectAll(t, body, "SK 1.1", `id="dskps"`, `value="Sains Tahun 4"`, `value="Y5" selected`, `value="en" selected`) // the whole page
	expectInOrder(t, body, `id="dskps"`, "Upload the DSKP as a PDF file.", `name="file"`)
	if n := strings.Count(body, "Upload the DSKP as a PDF file."); n != 1 {
		t.Errorf("the refusal is shown %d times, want once", n)
	}
}

func TestTheSectionListsEachUploadWithItsStateAndDeleteInBothLanguages(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	teacher := newProDSKPTeacher(s)
	s.ai.ReplyDSKPs(testutil.FakeDSKPReply{Err: aiwriter.ErrUnavailable})
	teacher.uploadOwnDSKP("Fizik", "F4", "en", pdfFile)
	s.application.WaitForDSKPReads()
	failed := teacher.ownDSKPID()
	teacher.uploadOwnDSKP("Sejarah", "Y4", "ms", pdfFile)
	s.application.WaitForDSKPReads()
	ready := teacher.ownDSKPID()
	release := s.ai.HoldDSKPs()
	teacher.uploadOwnDSKP("Geografi", "Y5", "ms", pdfFile)
	reading := teacher.ownDSKPID()

	_, body := teacher.getAsking("/teachers", "en")
	expectInOrder(t, body, `id="dskps"`, "Geografi", "Year 5", "Reading</span>", "Sejarah", "Year 4", "Ready", "Fizik", "Form 4", "English",
		"The AI could not read this DSKP: the AI service is unavailable.", "Failed")
	for _, id := range []string{failed, ready, reading} {
		expectAll(t, body, `action="/teachers/dskps/`+id+`/delete"`)
	}
	_, body = teacher.getAsking("/teachers", "ms")
	expectLanguage(t, body, "ms", "DSKP anda")
	expectAll(t, body, "Sedang membaca DSKP anda; ia akan muncul dalam senarai apabila sedia.", "Sedang dibaca", "Sedia", "Gagal", "Tahun 4", "Padam", "2 daripada 5")
	release()
	s.application.WaitForDSKPReads()

	// Deleting from the section returns to it.
	res, body := teacher.post("/teachers/dskps/"+ready+"/delete", nil)
	expectRedirect(t, res, body, "/teachers#dskps")
	_, body = teacher.get("/teachers")
	expectNone(t, body, `action="/teachers/dskps/`+ready+`/delete"`)
	expectAll(t, body, `action="/teachers/dskps/`+failed+`/delete"`)
}

func TestTheSectionRulesAreInMalayToo(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	teacher := newProDSKPTeacher(s)
	_, body := teacher.getAsking("/teachers", "ms")
	expectLanguage(t, body, "ms", "DSKP anda")
	expectAll(t, body, `name="file"`, "Muat naik dan baca", "5 daripada 5 muat naik tinggal bulan ini.")
}
