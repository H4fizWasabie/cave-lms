package app_test

import (
	"bytes"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// keptDSKPPDFs lists the files the app holds for kept DSKP PDFs, wherever it keeps files.
func (s *site) keptDSKPPDFs() []string {
	s.t.Helper()
	files, err := filepath.Glob(filepath.Join(s.storageDir, "dskp-*"))
	if err != nil {
		s.t.Fatal(err)
	}
	return files
}

// markedPDF is a PDF that no other test file has, so a stored copy is told apart by its bytes.
func markedPDF(mark string) []byte {
	return append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte(mark+"\n"), 500)...)
}

func TestATeachersUploadedDSKPPDFIsKeptAndTheAdminsOwnAreNot(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	teacher := newProDSKPTeacher(s)
	pdf := markedPDF("ada's dskp")

	res, body := teacher.uploadOwnDSKP("Sejarah", "Y4", "ms", pdf)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	s.application.WaitForDSKPReads()
	kept := teacher.keptDSKPPDFs()
	if len(kept) != 1 {
		t.Fatalf("%d DSKP PDFs are kept after a Teacher's upload, want 1", len(kept))
	}
	if got, _ := os.ReadFile(kept[0]); !bytes.Equal(got, pdf) {
		t.Fatalf("the kept file is not the uploaded PDF")
	}
	if got := s.ai.DSKPRequests(); len(got) != 1 || !bytes.Equal(got[0].PDF, pdf) {
		t.Fatalf("the AI was not handed the PDF as well: %d requests", len(got))
	}

	// The Admin's own uploads, at the portal or in the library, are not kept.
	res, body = s.uploadOwnDSKP("Sains", "Y4", "ms", markedPDF("admin portal"))
	expectStatus(t, res, body, http.StatusSeeOther, "")
	res, body = s.uploadDSKP("Matematik", "Y5", "ms", "matematik.pdf", markedPDF("admin library"))
	expectStatus(t, res, body, http.StatusSeeOther, "")
	s.application.WaitForDSKPReads()
	if got := len(s.keptDSKPPDFs()); got != 1 {
		t.Fatalf("%d DSKP PDFs are kept after the Admin's uploads, want only the Teacher's", got)
	}
}

func TestATeachersRefusedUploadKeepsNoPDF(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	teacher := newProDSKPTeacher(s)
	for i := 0; i < 5; i++ {
		res, body := teacher.uploadOwnDSKP("Sains", "Y4", "ms", pdfFile)
		expectStatus(t, res, body, http.StatusSeeOther, "")
	}
	s.application.WaitForDSKPReads()
	res, body := teacher.uploadOwnDSKP("Sains 6", "Y4", "ms", pdfFile) // over the monthly limit
	expectStatus(t, res, body, http.StatusTooManyRequests, "")
	res, body = teacher.uploadOwnDSKP("Sains 7", "Y4", "ms", jpegFile) // not a PDF
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "")
	if got := len(teacher.keptDSKPPDFs()); got != 5 {
		t.Fatalf("%d DSKP PDFs are kept, want the 5 uploads that were taken", got)
	}
}

func TestOnlyTheOwnerAndTheAdminDownloadAKeptDSKPPDF(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	teacher := newProDSKPTeacher(s)
	pdf := markedPDF("ada's dskp")
	res, body := teacher.uploadOwnDSKP("Sejarah", "Y4", "ms", pdf)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	s.application.WaitForDSKPReads()
	download := "/teachers/dskps/" + teacher.ownDSKPID() + "/pdf"

	for _, who := range []struct {
		name string
		site *site
	}{{"the owner", teacher}, {"the Admin", s}} {
		res, body = who.site.get(download)
		expectStatus(t, res, body, http.StatusOK, "")
		if got := res.Header.Get("Content-Type"); got != "application/pdf" {
			t.Errorf("%s gets Content-Type %q", who.name, got)
		}
		if got := res.Header.Get("Content-Disposition"); !strings.HasPrefix(got, "attachment") {
			t.Errorf("%s gets Content-Disposition %q, want an attachment", who.name, got)
		}
		if body != string(pdf) {
			t.Errorf("%s gets other bytes than were uploaded", who.name)
		}
	}

	bob := s.second()
	bob.loginAsNewLearner("Bob", "bob@example.com", teachersPassword)
	res, body = bob.get(download)
	expectStatus(t, res, body, http.StatusNotFound, "")
	res, body = s.second().get(download) // a Visitor
	expectRedirect(t, res, body, "/login?next=%2Fteachers%2Fdskps%2F"+path.Base(strings.TrimSuffix(download, "/pdf"))+"%2Fpdf")
	res, body = teacher.get("/teachers/dskps/999/pdf")
	expectStatus(t, res, body, http.StatusNotFound, "")
}

func TestTheOwnerStillDownloadsTheirKeptDSKPPDFAfterTheirProHasEnded(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	teacher := newProDSKPTeacher(s)
	teacher.uploadOwnDSKP("Sejarah", "Y4", "ms", pdfFile)
	s.application.WaitForDSKPReads()
	if _, err := s.db.Exec(`UPDATE teacher_pro_periods SET starts_at = starts_at - interval '60 days', ends_at = ends_at - interval '60 days'`); err != nil {
		t.Fatal(err)
	}
	res, body := teacher.get("/teachers/dskps/" + teacher.ownDSKPID() + "/pdf")
	expectStatus(t, res, body, http.StatusOK, "")
}

func TestTheFolderLinksToAKeptPDFOnlyForDSKPsThatHaveOne(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	teacher := newProDSKPTeacher(s)
	teacher.uploadOwnDSKP("Sejarah", "Y4", "ms", pdfFile)
	s.application.WaitForDSKPReads()
	kept := teacher.ownDSKPID()
	// One uploaded before PDFs were kept has none.
	if _, err := s.db.Exec(`INSERT INTO dskps (subject, year, language, state, owner_id) SELECT 'Geografi', 'Y5', 'ms', 'draft', owner_id FROM dskps WHERE id = $1`, kept); err != nil {
		t.Fatal(err)
	}
	old := teacher.ownDSKPID()
	if old == kept {
		t.Fatal("the old DSKP was not made")
	}

	for _, who := range []*site{teacher, s} { // the owner, and the Admin in their Folder
		_, body := who.get(adaFolder)
		expectInOrder(t, body, `id="dskps"`, "Geografi", "Sejarah", `href="/teachers/dskps/`+kept+`/pdf"`, "Download")
		expectNone(t, body, `/teachers/dskps/`+old+`/pdf`)
	}
	// The Your DSKPs section of the RPH prompt page lists them the same way.
	_, body := teacher.get("/teachers")
	expectInOrder(t, body, `id="dskps"`, "Geografi", "Sejarah", `href="/teachers/dskps/`+kept+`/pdf"`, "Download")
	expectNone(t, body, `/teachers/dskps/`+old+`/pdf`)
	res, body := teacher.get("/teachers/dskps/" + old + "/pdf")
	expectStatus(t, res, body, http.StatusNotFound, "")

	_, body = teacher.getFolderAsking("ms")
	expectAll(t, body, `href="/teachers/dskps/`+kept+`/pdf"`, "Muat turun")
}

func TestDeletingADSKPDeletesItsKeptPDF(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	teacher := newProDSKPTeacher(s)
	teacher.uploadOwnDSKP("Sejarah", "Y4", "ms", markedPDF("one"))
	s.application.WaitForDSKPReads()
	first := teacher.ownDSKPID()
	teacher.uploadOwnDSKP("Geografi", "Y5", "ms", markedPDF("two"))
	s.application.WaitForDSKPReads()
	if got := len(teacher.keptDSKPPDFs()); got != 2 {
		t.Fatalf("%d DSKP PDFs are kept, want 2", got)
	}

	res, body := teacher.post("/teachers/dskps/"+first+"/delete", nil)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	kept := teacher.keptDSKPPDFs()
	if len(kept) != 1 {
		t.Fatalf("%d DSKP PDFs are kept after deleting one DSKP, want 1", len(kept))
	}
	if got, _ := os.ReadFile(kept[0]); !bytes.Contains(got, []byte("two")) {
		t.Errorf("the PDF of the DSKP that was kept is gone")
	}
	res, body = teacher.get("/teachers/dskps/" + first + "/pdf")
	expectStatus(t, res, body, http.StatusNotFound, "")
}

func TestKeptDSKPPDFsDoNotCountTowardsTheStorageAllowance(t *testing.T) {
	t.Parallel()
	admin, ada, planID, _ := labSetup(t)
	admin.assignPlan("ada@example.com", planID)
	res, body := ada.saveTeacherProfile("Sejarah", "Y4")
	expectRedirect(t, res, body, "/teachers")
	admin.ageTrial(20)
	admin.giveTeacherPro("ada@example.com", "month")

	big := append([]byte("%PDF-1.7\n"), make([]byte, 3<<20)...)
	res, body = ada.uploadOwnDSKP("Sejarah", "Y4", "ms", big)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	admin.application.WaitForDSKPReads()
	if got := len(ada.keptDSKPPDFs()); got != 1 {
		t.Fatalf("%d DSKP PDFs are kept, want 1", got)
	}
	res, body = ada.get("/lab")
	expectStatus(t, res, body, http.StatusOK, "0 KB of 1 GB")
}

func TestThePDFIsKeptForATeacherAndSaidSoInBothLanguages(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	teacher := newProDSKPTeacher(s)
	_, body := teacher.getAsking("/teachers", "en")
	expectAll(t, body, "Your PDF is kept in My folder until you delete the DSKP.")
	_, body = teacher.getAsking("/teachers", "ms")
	expectAll(t, body, "PDF anda disimpan dalam Folder saya sehingga anda memadam DSKP itu.")
	_, body = s.getAsking("/teachers", "en") // the Admin's are not kept
	expectAll(t, body, "The PDF is not kept.")
	expectNone(t, body, "Your PDF is kept")
}
