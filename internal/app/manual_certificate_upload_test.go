package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/testutil"
)

func TestAManualPasteMaySeparateNameAndICWithATabAsCopiedFromExcel(t *testing.T) {
	t.Parallel()
	admin, _, id, _ := liveCourse(t, "1")
	// With a tab in the line the split is on the last tab, so a comma stays in the name.
	res, body := admin.issueManual(id, "Siti Aminah\t951206-08-5555\nAli, Bin Abu\tA1234567")
	expectStatus(t, res, body, http.StatusSeeOther, "")
	expectAll(t, bodyOf(admin, "/admin/certificates"), "Siti Aminah", "Ali, Bin Abu")

	// Copied from Excel, a MyKad IC stored as a number has lost its leading zero; a typed comma line keeps the strict check.
	res, body = admin.issueManual(id, "Lim Wei\t10203141111")
	expectStatus(t, res, body, http.StatusSeeOther, "")
	expectAll(t, bodyOf(admin, "/admin/certificates"), "Lim Wei")

	res, body = admin.issueManual(id, "Nobody 951206-08-6666")
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "")
	expectAll(t, body, "Line 1:", "comma or a tab")
}

func TestAManualCertificatesICIsCheckedStrictly(t *testing.T) {
	t.Parallel()
	admin, _, id, _ := liveCourse(t, "1")
	paste := strings.Join([]string{
		"Bad Month, 951306085555",
		"Not Leap, 010229085555",
		"Bad PB, 951206965555",
		"Eleven, 95120608555",
		"Short Passport, A1234",
		"Leap, 000229085555", // fine
	}, "\n")
	res, body := admin.issueManual(id, paste)
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "")
	expectAll(t, body, "Line 1: 951306085555 is not a valid", "Line 2:", "Line 3:", "Line 4:", "Line 5:")
	expectNone(t, body, "Line 6:")
	if _, body = admin.get("/admin/certificates"); len(certificateIDs(body)) != 0 {
		t.Fatalf("a refused paste issued Certificates: %s", body)
	}
	res, body = admin.issueManual(id, "Leap, 000229085555")
	expectStatus(t, res, body, http.StatusSeeOther, "")
}

// issueManualFile posts an .xlsx file, and any pasted text, to the Live Course's Manual Certificates box.
func (s *site) issueManualFile(courseID, filename string, file []byte, paste string) (*http.Response, string) {
	s.t.Helper()
	return s.postFile("/admin/courses/"+courseID+"/manual-certificates", filename, file, url.Values{"people": {paste}})
}

func TestAdminIssuesManualCertificatesFromAnExcelFileOfNamesAndICs(t *testing.T) {
	t.Parallel()
	admin, _, id, _ := liveCourse(t, "1")
	file := testutil.XLSX(t, []string{"Nama", "No. KP", "Catatan"},
		[]any{"Siti Aminah", "951206-08-5555", "ignored"},
		[]any{},
		[]any{"Lim Wei", int64(10203141111)}, // Excel kept the number and lost the leading zero
		[]any{"Ali Bin Abu", "a1234567"},
		[]any{"Chan Mei", int64(960101015555)}, // twelve digits stored as a number must not show as 9.51206E+11
	)
	res, body := admin.issueManualFile(id, "peserta.xlsx", file, "Pasted Person, 970202025555") // the file wins over the paste
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = admin.get("/admin/certificates")
	if len(certificateIDs(body)) != 4 {
		t.Fatalf("the Admin Certificates list has %d Certificates, want 4: %s", len(certificateIDs(body)), body)
	}
	expectAll(t, body, "Siti Aminah", "Lim Wei", "Ali Bin Abu", "Chan Mei")
	expectNone(t, body, "Pasted Person", "ignored", "Nama")
	for _, cid := range certificateIDs(body) {
		switch {
		case strings.Contains(bodyOf(admin, "/certificates/"+cid), "Lim Wei"):
			expectAll(t, admin.pdfBody("/certificates/"+cid+"/pdf"), "010203-14-1111")
		case strings.Contains(bodyOf(admin, "/certificates/"+cid), "Chan Mei"):
			expectAll(t, admin.pdfBody("/certificates/"+cid+"/pdf"), "960101-01-5555")
		}
	}
}

func TestAManualExcelFileWithAnyBadRowIssuesNothingAndNamesTheRows(t *testing.T) {
	t.Parallel()
	admin, _, id, _ := liveCourse(t, "1")
	file := testutil.XLSX(t, []string{"Name", "IC"}, // row 1
		[]any{"Siti Aminah", "951206-08-5555"}, // row 2, fine but not issued with the rest
		[]any{},                                // row 3
		[]any{"Bad Month", "951306085555"},     // row 4
		[]any{"No IC"},                         // row 5
		[]any{"Twice One", "B7654321"},         // row 6
		[]any{"Twice Two", "B7654321"},         // row 7
	)
	res, body := admin.issueManualFile(id, "peserta.xlsx", file, "")
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Nothing was issued")
	expectAll(t, body, "Row 4: 951306085555 is not a valid", "Row 5:", "Row 7: B7654321 is typed more than once",
		"Siti Aminah, 951206-08-5555", "Bad Month, 951306085555") // the textarea holds the lines to fix
	expectNone(t, body, "Line 4", "Row 2:", "Row 6:")
	if _, body = admin.get("/admin/certificates"); len(certificateIDs(body)) != 0 {
		t.Fatalf("a refused file issued Certificates: %s", body)
	}
}

func TestAFirstRowWithAMistypedICIsAPersonNotAHeader(t *testing.T) {
	t.Parallel()
	admin, _, id, _ := liveCourse(t, "1")
	file := testutil.XLSX(t, []string{"Ahmad Kamil", "AIC12"}, []any{"Siti Aminah", "951206-08-5555"})
	res, body := admin.issueManualFile(id, "peserta.xlsx", file, "")
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Row 1: AIC12 is not a valid")
}

func TestAManualFileThatIsNotAReadableExcelFileOrHasNoOneInItIssuesNothing(t *testing.T) {
	t.Parallel()
	admin, _, id, _ := liveCourse(t, "1")
	res, body := admin.issueManualFile(id, "peserta.csv", []byte("Siti Aminah,951206085555"), "")
	expectStatus(t, res, body, http.StatusUnprocessableEntity, ".xlsx")
	res, body = admin.issueManualFile(id, "peserta.xlsx", []byte("not a workbook"), "")
	expectStatus(t, res, body, http.StatusUnprocessableEntity, ".xlsx")
	res, body = admin.issueManualFile(id, "peserta.xlsx", testutil.XLSX(t, []string{"Name", "IC"}), "")
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "at least one person")
	if _, body = admin.get("/admin/certificates"); len(certificateIDs(body)) != 0 {
		t.Fatalf("a refused file issued Certificates: %s", body)
	}
}

func TestTheManualCertificatesBoxOffersAnExcelUploadInBothLanguages(t *testing.T) {
	t.Parallel()
	admin, _, id, _ := liveCourse(t, "1")
	_, body := admin.get("/admin/courses/" + id)
	expectAll(t, body, `enctype="multipart/form-data"`, `type="file"`, `accept=".xlsx"`, "comma or tab", "column A")
	_, body = admin.getAsking("/admin/courses/"+id, "ms")
	expectAll(t, body, "koma atau tab", "lajur A")
}

func TestAManualExcelFileMayHaveATitleAndBlankRowsAboveItsHeader(t *testing.T) {
	t.Parallel()
	admin, _, id, _ := liveCourse(t, "1")
	// As the coach's own lists come: the programme's title, a blank row, then the header and the people.
	file := testutil.XLSX(t, []string{"PROGRAM PEMANTAPAN KEPIMPINAN STRATEGIK", ""},
		[]any{},
		[]any{"NAMA PENUH", "NO IC"},
		[]any{"Siti Aminah", int64(951206085555)},
		[]any{"Lim Wei", int64(10203141111)},
	)
	res, body := admin.issueManualFile(id, "peserta.xlsx", file, "")
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = admin.get("/admin/certificates")
	if len(certificateIDs(body)) != 2 {
		t.Fatalf("the Admin Certificates list has %d Certificates, want 2: %s", len(certificateIDs(body)), body)
	}
	expectNone(t, body, "PROGRAM PEMANTAPAN", "NAMA PENUH")

	// A person above a header is still a person, so a file whose header comes after someone keeps the rows as they are.
	file = testutil.XLSX(t, []string{"Ahmad Kamil", "870805145979"}, []any{"Nama", "No. KP"}, []any{"Chan Mei", "960101015555"})
	res, body = admin.issueManualFile(id, "peserta.xlsx", file, "")
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Row 2:")
}
