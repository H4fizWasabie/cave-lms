package app_test

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// issueManual posts a paste to the Live Course's Manual Certificates box.
func (s *site) issueManual(courseID, paste string) (*http.Response, string) {
	s.t.Helper()
	return s.post("/admin/courses/"+courseID+"/manual-certificates", url.Values{"people": {paste}})
}

func TestAdminIssuesManualCertificatesToTypedNamesAndICsOfALiveCourse(t *testing.T) {
	t.Parallel()
	admin, ada, id, _ := liveCourse(t, "2")
	mails := len(admin.mail.Messages())

	res, body := ada.issueManual(id, "Siti Aminah, 951206-08-5555")
	expectStatus(t, res, body, http.StatusForbidden, "")

	// Ada's own IC is typed here too: a Manual Certificate is not checked against Learners' ICs.
	res, body = admin.issueManual(id, "Siti Aminah, 951206-08-5555\n\n Ali Bin Abu , a1234567 \n")
	expectStatus(t, res, body, http.StatusSeeOther, "")
	if loc := res.Header.Get("Location"); loc != "/admin/courses/"+id {
		t.Fatalf("Location = %q, want the Course page", loc)
	}

	_, body = admin.get("/admin/certificates")
	ids := certificateIDs(body)
	if len(ids) != 2 {
		t.Fatalf("the Admin Certificates list has %d Certificates, want 2: %s", len(ids), body)
	}
	expectAll(t, body, "Siti Aminah", "Ali Bin Abu", "Go for Acme", "Manual")
	expectNone(t, body, "Given by Admin")

	visitor := admin.second()
	_, body = visitor.get("/certificates/" + ids[1]) // newest first: Siti is the older
	expectAll(t, body, "Status: Valid", "Siti Aminah", "PCC Level: Foundation")
	pdf := admin.pdfBody("/certificates/" + ids[1] + "/pdf")
	expectAll(t, pdf, "SITI AMINAH", "951206-08-5555", "PCC-LMS-")
	_, body = visitor.post("/certificates", url.Values{"q": {"A1234567"}, "name": {"ali bin abu"}})
	expectAll(t, body, "Ali Bin Abu", "Go for Acme")

	if _, body = ada.get("/my-certificates"); len(certificateIDs(body)) != 0 {
		t.Fatalf("a Manual Certificate shows on a Learner's list: %s", body)
	}
	if got := len(admin.mail.Messages()); got != mails {
		t.Fatalf("issuing Manual Certificates sent %d emails, want none", got-mails)
	}
	_, body = admin.get("/admin")
	expectInOrder(t, body, `<dl class="dash-counts">`, "Certificates", ">2<", "</dl>")
}

func TestManualCertificatesAreIssuedAllOrNothingAndEveryBadLineIsListed(t *testing.T) {
	t.Parallel()
	admin, _, id, _ := liveCourse(t, "1")
	res, body := admin.issueManual(id, "Siti Aminah, 951206085555")
	expectStatus(t, res, body, http.StatusSeeOther, "")

	paste := strings.Join([]string{
		"Ali Bin Abu, A1234567", // fine, but not issued with the rest
		"No Comma 123",
		", 9999",
		"No IC,",
		"Bad IC, 12/34",
		"Siti Again, 951206-08-5555", // already has a valid Certificate
		"Twice One, B7654321",
		"Twice Two, b-7654321",
	}, "\n")
	res, body = admin.issueManual(id, paste)
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Nothing was issued")
	expectAll(t, body, "Line 2:", "Line 3:", "Line 4:", "Line 5: 12/34 is not a valid IC", "Line 6: 951206-08-5555 already has a valid Certificate",
		"Line 8: b-7654321 is typed more than once", "Ali Bin Abu, A1234567", "No Comma 123")
	expectNone(t, body, "Line 1:", "Line 7:")
	if _, body = admin.get("/admin/certificates"); len(certificateIDs(body)) != 1 {
		t.Fatalf("a refused paste issued Certificates: %s", body)
	}

	res, body = admin.issueManual(id, " \n\n")
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Type or upload at least one person.")
	_, body = admin.get("/admin/courses/" + id)
	expectAll(t, body, "Manual Certificates", `name="people"`)
}

func TestAnICWhoseLearnerHoldsAValidCertificateInTheCourseGetsNoManualOne(t *testing.T) {
	t.Parallel()
	admin, _, id, _ := liveCourse(t, "1")
	_, body := admin.get("/admin/courses/" + id)
	give := giveCertificateLink.FindStringSubmatch(adminCourseRow(t, body, "ada@example.com"))
	if give == nil {
		t.Fatalf("Ada's row has no give-Certificate button: %s", body)
	}
	admin.post(give[1], nil)

	res, body := admin.issueManual(id, "Ada Again, 951206-08-5555")
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Line 1: 951206-08-5555 already has a valid Certificate")
}

func TestARevokedManualCertificateLetsItsICBeIssuedAgainAndIsReissuedWithoutEmail(t *testing.T) {
	t.Parallel()
	admin, _, id, _ := liveCourse(t, "3")
	admin.issueManual(id, "Siti Aminah, 951206085555")
	old := certificateIDs(bodyOf(admin, "/admin/certificates"))[0]
	mails := len(admin.mail.Messages())
	rename := url.Values{"learner_name": {"Siti Aminah Binti Ali"}}

	res, body := admin.post("/admin/certificates/"+old+"/reissue", rename) // not revoked yet
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "")
	res, body = admin.post("/admin/certificates/"+old+"/revoke", confirming)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	expectNone(t, bodyOf(admin, "/admin/certificates"), "updates their account") // no Learner account behind it
	res, body = admin.issueManual(id, "Siti Aminah, 951206085555")               // the revoked one no longer blocks its IC
	expectStatus(t, res, body, http.StatusSeeOther, "")
	res, body = admin.post("/admin/certificates/"+old+"/reissue", rename) // a valid one exists now
	expectStatus(t, res, body, http.StatusConflict, "")

	admin.post("/admin/certificates/"+certificateIDs(bodyOf(admin, "/admin/certificates"))[0]+"/revoke", confirming)
	res, body = admin.post("/admin/certificates/"+old+"/reissue", rename)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	body = bodyOf(admin, res.Header.Get("Location"))
	fresh := certificateIDs(body)
	if len(fresh) != 1 || fresh[0] == old {
		t.Fatalf("reissue found %v, want one new Certificate", fresh)
	}
	expectAll(t, body, "Siti Aminah Binti Ali", "Valid · Manual")
	expectAll(t, admin.pdfBody("/certificates/"+fresh[0]+"/pdf"), "SITI AMINAH BINTI ALI", "951206-08-5555", "Go for Acme")
	if got := len(admin.mail.Messages()); got != mails {
		t.Fatalf("reissuing a Manual Certificate sent %d emails, want none", got-mails)
	}
	expectAll(t, bodyOf(admin, "/certificates/"+old), "Status: Revoked")
}

func bodyOf(s *site, path string) string {
	s.t.Helper()
	_, body := s.get(path)
	return body
}

func TestASelfPacedCourseHasNoManualCertificates(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.earnedCertificate()
	s.loginAdmin()
	id := s.onlyCourseID()
	expectNone(t, bodyOf(s, "/admin/courses/"+id), "Manual Certificates", "/manual-certificates")
	res, body := s.issueManual(id, "Siti Aminah, 951206085555")
	expectStatus(t, res, body, http.StatusNotFound, "")
	if res, body = s.get("/admin/courses/" + id + "/manual-certificates.pdf"); res.StatusCode != http.StatusNotFound {
		t.Fatalf("print all on a self-paced Course = %d, want 404: %s", res.StatusCode, body)
	}
}

var pdfPage = regexp.MustCompile(`/Type /Page\b`)

func TestPrintAllIsOnePDFOfTheLiveCoursesValidManualCertificatesAPageEach(t *testing.T) {
	t.Parallel()
	admin, _, id, _ := liveCourse(t, "2")
	if res, _ := admin.get("/admin/courses/" + id + "/manual-certificates.pdf"); res.StatusCode != http.StatusNotFound {
		t.Fatalf("print all with none = %d, want 404", res.StatusCode)
	}
	expectNone(t, bodyOf(admin, "/admin/courses/"+id), "Print all")

	admin.issueManual(id, "Siti Aminah, 951206085555\nAli Bin Abu, A1234567\nRevoked Rita, R1111111")
	all := certificateIDs(bodyOf(admin, "/admin/certificates"))
	var rita string
	for _, cid := range all {
		if strings.Contains(bodyOf(admin, "/certificates/"+cid), "Revoked Rita") {
			rita = cid
		}
	}
	admin.post("/admin/certificates/"+rita+"/revoke", confirming)

	expectAll(t, bodyOf(admin, "/admin/courses/"+id), "Print all", "/admin/courses/"+id+"/manual-certificates.pdf")
	pdf := admin.pdfBody("/admin/courses/" + id + "/manual-certificates.pdf")
	if n := len(pdfPage.FindAllString(pdf, -1)); n != 2 {
		t.Fatalf("print all has %d pages, want 2", n)
	}
	expectAll(t, pdf, "SITI AMINAH", "ALI BIN ABU")
	expectNone(t, pdf, "REVOKED RITA")
	one := ""
	for _, cid := range all {
		if cid != rita {
			expectAll(t, pdf, "/certificates/"+cid) // each page has its own QR link
			one = cid
		}
	}
	// fpdf keeps an image by name, so the second page's QR code is its own image only if it has its own name.
	images := regexp.MustCompile(`/Subtype /Image\b`)
	single := admin.pdfBody("/certificates/" + one + "/pdf")
	if got, want := len(images.FindAllString(pdf, -1)), len(images.FindAllString(single, -1))+1; got != want {
		t.Fatalf("print all has %d images, want %d: the single Certificate's plus the other page's QR code", got, want)
	}

	if res, _ := admin.second().get("/admin/courses/" + id + "/manual-certificates.pdf"); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("a Visitor's print all = %d, want a redirect to log in", res.StatusCode)
	}
}

func TestTheManualCertificatesBoxIsInMalayToo(t *testing.T) {
	t.Parallel()
	admin, _, id, _ := liveCourse(t, "1")
	_, body := admin.getAsking("/admin/courses/"+id, "ms")
	expectAll(t, body, "Sijil Manual", "Keluarkan")
	admin.issueManual(id, "Siti Aminah, 951206085555")
	_, body = admin.getAsking("/admin/courses/"+id, "ms")
	expectAll(t, body, "Cetak semua")
	_, body = admin.getAsking("/admin/certificates", "ms")
	expectAll(t, body, "Sah · Manual")
}
