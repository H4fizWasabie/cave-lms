package app_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/aiwriter"
	"github.com/H4fizWasabie/cave-lms/internal/testutil"
)

const adaFolder = "/my-folder/ada-example-com"

func TestAFolderWithNoUploadedDSKPHasNoDSKPsSection(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	teacher := newProDSKPTeacher(s)
	_, body := teacher.get(adaFolder)
	expectNone(t, body, `id="dskps"`, "/teachers/upload")

	bea := s.second()
	bea.loginAsNewLearner("Bea", "bea@example.com", "correct horse battery")
	_, body = bea.get("/my-folder/bea-example-com")
	expectNone(t, body, `id="dskps"`)

	// Another Teacher's upload is not Ada's.
	bob := s.second()
	bob.loginAsNewLearner("Bob", "bob@example.com", teachersPassword)
	bob.saveTeacherProfile("Sejarah", "Y4")
	s.giveTeacherPro("bob@example.com", "month")
	bob.uploadOwnDSKP("Sejarah", "Y4", "ms", pdfFile)
	s.application.WaitForDSKPReads()
	_, body = teacher.get(adaFolder)
	expectNone(t, body, `id="dskps"`, "Sejarah")
}

func TestTheFolderListsTheTeachersUploadedDSKPsWithTheirStateAndMakeAnRPHOnReadyOnes(t *testing.T) {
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

	_, body := teacher.get(adaFolder)
	expectAll(t, body, `id="dskps"`, `href="/teachers/upload"`, "Upload a DSKP")
	expectInOrder(t, body, `id="dskps"`, "Geografi", "Year 5", "Malay", "Reading", "Sejarah", "Year 4", "Malay", "Ready", "Fizik", "Form 4", "English",
		"The AI could not read this DSKP: the AI service is unavailable.")
	expectAll(t, body, `href="/teachers?dskp=`+ready+`"`)
	expectNone(t, body, `href="/teachers?dskp=`+reading+`"`, `href="/teachers?dskp=`+failed+`"`)
	for _, id := range []string{ready, reading, failed} {
		expectAll(t, body, `action="/teachers/dskps/`+id+`/delete"`)
	}
	release()
	s.application.WaitForDSKPReads()
	_, body = teacher.get(adaFolder)
	expectAll(t, body, `href="/teachers?dskp=`+reading+`"`)
	expectNone(t, body, "Reading</span>")
}

func TestDeletingADSKPInTheFolderReturnsToTheFolderAndElsewhereKeepsItsOwnReturn(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	teacher := newProDSKPTeacher(s)
	teacher.uploadOwnDSKP("Sejarah", "Y4", "ms", pdfFile)
	s.application.WaitForDSKPReads()
	first := teacher.ownDSKPID()
	teacher.uploadOwnDSKP("Geografi", "Y5", "ms", pdfFile)
	s.application.WaitForDSKPReads()
	second := teacher.ownDSKPID()

	_, body := teacher.get(adaFolder)
	expectAll(t, body, `<input type="hidden" name="next" value="`+adaFolder+`">`)

	res, body := teacher.post("/teachers/dskps/"+first+"/delete", url.Values{"next": {adaFolder}})
	expectRedirect(t, res, body, adaFolder)
	_, body = teacher.get(adaFolder)
	expectAll(t, body, "Geografi")
	expectNone(t, body, "Sejarah")

	res, body = teacher.post("/teachers/dskps/"+second+"/delete", url.Values{"next": {"https://evil.example/"}})
	expectRedirect(t, res, body, "/teachers/upload")
	_, body = teacher.get(adaFolder)
	expectNone(t, body, `id="dskps"`)
}

func TestATeacherWhoseProHasEndedStillDeletesAnUploadedDSKPFromTheFolder(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	teacher := newProDSKPTeacher(s)
	teacher.uploadOwnDSKP("Sejarah", "Y4", "ms", pdfFile)
	s.application.WaitForDSKPReads()
	id := teacher.ownDSKPID()
	if _, err := s.db.Exec(`UPDATE teacher_pro_periods SET starts_at = starts_at - interval '60 days', ends_at = ends_at - interval '60 days'`); err != nil {
		t.Fatal(err)
	}
	res, body := teacher.post("/teachers/dskps/"+id+"/delete", url.Values{"next": {adaFolder}})
	expectRedirect(t, res, body, adaFolder)
	_, body = teacher.get(adaFolder)
	expectNone(t, body, `id="dskps"`)
}

func TestTheAdminSeesALearnersUploadedDSKPsInTheirFolderButCannotMakeOrDelete(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	teacher := newProDSKPTeacher(s)
	teacher.uploadOwnDSKP("Sejarah", "Y4", "ms", pdfFile)
	s.application.WaitForDSKPReads()
	id := teacher.ownDSKPID()

	res, body := s.get(adaFolder)
	expectStatus(t, res, body, http.StatusOK, `id="dskps"`)
	expectInOrder(t, body, `id="dskps"`, "Sejarah", "Year 4", "Malay", "Ready")
	expectNone(t, body, `href="/teachers?dskp=`+id+`"`, "/delete", `href="/teachers/upload"`)
}

func TestTheFolderDSKPsSectionIsInMalayAndEnglish(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	teacher := newProDSKPTeacher(s)
	teacher.uploadOwnDSKP("Sejarah", "Y4", "en", pdfFile)
	s.application.WaitForDSKPReads()

	_, body := teacher.getFolderAsking("en")
	expectLanguage(t, body, "en", "Make an RPH prompt")
	expectAll(t, body, "DSKPs", "Ready", "Year 4", "English", "Delete", "Upload a DSKP")
	_, body = teacher.getFolderAsking("ms")
	expectLanguage(t, body, "ms", "Buat prompt RPH")
	expectAll(t, body, "DSKP", "Sedia", "Tahun 4", "Bahasa Inggeris", "Padam", "Muat naik DSKP")
	expectNone(t, body, "Make an RPH prompt", "Ready")
}

func TestTheUploadPageLinksToTheFolderInsteadOfListingUploadsAndSaysItIsReading(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	teacher := newProDSKPTeacher(s)
	_, body := teacher.get("/teachers/upload")
	expectAll(t, body, `href="`+adaFolder+`"`)
	expectNone(t, body, "Reading your DSKP")

	release := s.ai.HoldDSKPs()
	teacher.uploadOwnDSKP("Sejarah", "Y4", "ms", pdfFile)
	_, body = teacher.get("/teachers/upload")
	expectAll(t, body, "Reading your DSKP; it will appear in My folder.", `href="`+adaFolder+`"`)
	expectNone(t, body, "Your uploads", "Sejarah", "/delete")
	release()
	s.application.WaitForDSKPReads()
	_, body = teacher.get("/teachers/upload")
	expectNone(t, body, "Reading your DSKP", "Your uploads", "Sejarah")

	_, body = teacher.getAsking("/teachers/upload", "ms")
	expectLanguage(t, body, "ms", `href="`+adaFolder+`"`)
	expectAll(t, body, "Folder saya")
}
