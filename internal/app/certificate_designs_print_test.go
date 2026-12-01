package app_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/app"
	"github.com/go-pdf/fpdf"
)

// capHeight is Times Bold's capital height as a fraction of its size, from the font's own metrics.
const capHeight = 0.676

// baselineOnPDF finds str printed in pdf and returns the y of its baseline in mm from the top of the A4 page.
func baselineOnPDF(t *testing.T, pdf, str string) float64 {
	t.Helper()
	at := strings.Index(pdf, " Td ("+str+") Tj")
	if at < 0 {
		t.Fatalf("the PDF does not print %q", str)
	}
	var y float64
	line := pdf[strings.LastIndex(pdf[:at], "BT ")+3 : at]
	if _, err := fmt.Sscanf(line, "%f %f", new(float64), &y); err != nil {
		t.Fatalf("read the baseline of %q from %q: %v", str, line, err)
	}
	return 297 - y/72*25.4
}

// namePlacedOnPDF finds name printed in pdf in Times Bold and returns its size in points, the x of its centre in mm
// and the y of the middle of its capitals in mm from the top of the A4 page.
func namePlacedOnPDF(t *testing.T, pdf, name string) (size, x, y float64) {
	t.Helper()
	size, left := nameOnPDF(t, pdf, name)
	measure := fpdf.New("P", "mm", "A4", "")
	measure.SetFont("Times", "B", size)
	return size, left + measure.GetStringWidth(name)/2, baselineOnPDF(t, pdf, name) - capHeight*size*25.4/72/2
}

func within1mm(got, want float64) bool { return got > want-1 && got < want+1 }

// designCert is a Live Course run for an Organisation with a Design, picked by the Course, and Ada's Certificate for it.
type designCert struct {
	admin, ada                *site
	course, org, design, cert string
}

// designCertificate has Ada pass a 2-day Live Course run for an Organisation whose Design, artwork of the given
// scale, centres the name at 105, 120 mm at 24 pt within 150 mm.
func designCertificate(t *testing.T, scale int) designCert {
	return designCertificateWith(t, scale, nil)
}

// designCertificateWith is designCertificate with the Design form's extra fields, which set the other details.
func designCertificateWith(t *testing.T, scale int, fields map[string]string) designCert {
	t.Helper()
	admin, ada, id, qids := liveCourse(t, "2")
	d := designCert{admin: admin, ada: ada, course: id}
	d.org = admin.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	d.design = admin.addDesignWith(d.org, "Adam only", a4Artwork(t, scale), 105, 120, 24, 150, fields)
	res, body := admin.pickDesign(id, d.org, d.design)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	res, _ = ada.startExam(id)
	ada.submitExam(res.Header.Get("Location"), map[string]string{qids[0]: "0"})
	ada.releaseResults()
	_, body = ada.get("/my-certificates")
	d.cert = certificateIDs(body)[0]
	return d
}

func (d designCert) pdf() string { return d.ada.pdfBody("/certificates/" + d.cert + "/pdf") }

func TestACertificateIssuedForACourseWithADesignPrintsItsArtworkAndOnlyTheNameAtItsPlacement(t *testing.T) {
	t.Parallel()
	d := designCertificate(t, 1)
	pdf := d.pdf()
	expectAll(t, pdf, imageSize(210, 297), "ADA")
	size, x, y := namePlacedOnPDF(t, pdf, "ADA")
	if size != 24 || !within1mm(x, 105) || !within1mm(y, 120) {
		t.Fatalf("the name prints at %v pt centred on %.1f, %.1f mm, want 24 pt on 105, 120", size, x, y)
	}
	// Nothing else of CAVELMS's own design: no number, QR, logo, badge, IC, title or issue date, and no built-in artwork.
	expectNone(t, pdf, append(builtInArtwork, "PCC-LMS-", "CERTIFICATE NO.", "951206-08-5555", "Go for Acme", "Issued on",
		"cave.example.invalid", imageSize(11, 13), imageSize(904, 1280))...)
	if n := strings.Count(pdf, "/Subtype /Image"); n != 2 {
		t.Fatalf("the PDF has %d images, want only the artwork and its transparency mask", n)
	}
}

func TestACertificateKeepsTheDesignItWasIssuedWithWhenTheCoursePicksAnotherUntilItIsReissued(t *testing.T) {
	t.Parallel()
	d := designCertificate(t, 1)
	second := d.admin.addDesign(d.org, "Adam and Dinor", a4Artwork(t, 2), 60, 200, 30, 100)
	res, body := d.admin.pickDesign(d.course, d.org, second)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	pdf := d.pdf()
	expectAll(t, pdf, imageSize(210, 297))
	expectNone(t, pdf, imageSize(420, 594))

	d.admin.post("/admin/certificates/"+d.cert+"/revoke", confirming)
	res, body = d.admin.post("/admin/certificates/"+d.cert+"/reissue", url.Values{"learner_name": {"Ada Lovelace"}})
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = d.ada.get("/my-certificates")
	ids := certificateIDs(body)
	pdf = d.ada.pdfBody("/certificates/" + ids[len(ids)-1] + "/pdf")
	expectAll(t, pdf, imageSize(420, 594)) // the reissue takes the Course's current Design
	size, x, y := namePlacedOnPDF(t, pdf, "ADA LOVELACE")
	if size != 30 || !within1mm(x, 60) || !within1mm(y, 200) {
		t.Fatalf("the reissued name prints at %v pt centred on %.1f, %.1f mm, want 30 pt on 60, 200", size, x, y)
	}
}

func TestALongNameShrinksToTheWidthOfItsPlacement(t *testing.T) {
	t.Parallel()
	d := designCertificate(t, 1)
	long := "Puteri Nur Aisyah Humaira binti Mohd Shahrizal Abdul Wahhabi Al-Haddad Syed Zainal Abidin" // 89 characters
	d.admin.post("/admin/certificates/"+d.cert+"/revoke", confirming)
	res, body := d.admin.post("/admin/certificates/"+d.cert+"/reissue", url.Values{"learner_name": {long}})
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = d.ada.get("/my-certificates")
	ids := certificateIDs(body)
	name := strings.ToUpper(long)
	size, x, y := namePlacedOnPDF(t, d.ada.pdfBody("/certificates/"+ids[len(ids)-1]+"/pdf"), name)
	measure := fpdf.New("P", "mm", "A4", "")
	measure.SetFont("Times", "B", size)
	if w := measure.GetStringWidth(name); size >= 24 || w > 150.1 || w < 140 {
		t.Fatalf("the name prints %.1f mm wide at %v pt, want it shrunk to fit 150 mm", w, size)
	}
	if !within1mm(x, 105) || !within1mm(y, 120) {
		t.Fatalf("the shrunk name is centred on %.1f, %.1f mm, want 105, 120", x, y)
	}
}

func TestARevokedCertificateOnADesignPrintsREVOKEDOnAWhiteBandAcrossTheMiddleOfThePage(t *testing.T) {
	t.Parallel()
	d := designCertificate(t, 1)
	expectNone(t, d.pdf(), "REVOKED")
	res, body := d.admin.post("/admin/certificates/"+d.cert+"/revoke", confirming)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	pdf := d.pdf()
	expectAll(t, pdf, "REVOKED", "1.000 g", "0.784 0.000 0.000 rg") // white band, red text
	if y := baselineOnPDF(t, pdf, "REVOKED"); y < 140 || y > 160 {
		t.Fatalf("REVOKED prints at %.1f mm from the top, want across the middle of the 297 mm page", y)
	}
	expectNone(t, pdf, "PCC-LMS-", "CERTIFICATE NO.")
}

func TestACertificateOfACourseWithoutADesignPrintsCAVELMSsOwnDesignEvenWhenItsOrganisationHasDesigns(t *testing.T) {
	t.Parallel()
	admin, ada, org, certID := orgCertificate(t, pngOfSize(t, 11, 13))
	admin.addDesign(org, "Unused", a4Artwork(t, 1), 105, 120, 24, 150)
	pdf := ada.pdfBody("/certificates/" + certID + "/pdf")
	expectAll(t, pdf, append(builtInArtwork, "CERTIFICATE NO.", "PCC-LMS-", "Go for Acme", imageSize(11, 13))...)
	expectNone(t, pdf, imageSize(210, 297))
}

func TestACourseOffersOnlyItsOrganisationsDesignsAndRefusesAnotherOrganisationsOrOneWithoutAnOrganisation(t *testing.T) {
	t.Parallel()
	admin, _, id, _ := liveCourse(t, "2")
	orgA := admin.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	orgB := admin.addOrganisation("KPM", pngOfSize(t, 11, 13))
	a := admin.addDesign(orgA, "Adam only", a4Artwork(t, 1), 105, 120, 24, 150)
	b := admin.addDesign(orgB, "Kpm look", a4Artwork(t, 1), 105, 120, 24, 150)
	refused := "Choose a Design of this Course"

	res, body := admin.pickDesign(id, orgA, "")
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = admin.get("/admin/courses/" + id + "/edit")
	expectAll(t, body, `<select id="design_id"`, "CAVELMS design", `<option value="`+a+`">Adam only`)
	expectNone(t, body, "Kpm look")

	res, body = admin.pickDesign(id, orgA, b)
	expectStatus(t, res, body, http.StatusUnprocessableEntity, refused)
	res, body = admin.pickDesign(id, "", a)
	expectStatus(t, res, body, http.StatusUnprocessableEntity, refused)
	res, body = admin.pickDesign(id, orgA, "9999")
	expectStatus(t, res, body, http.StatusUnprocessableEntity, refused)
	res, body = admin.pickDesign(id, orgA, a)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = admin.get("/admin/courses/" + id + "/edit")
	expectAll(t, body, `<option value="`+a+`" selected>Adam only`)

	// New Course and duplicating a Course take a Design the same way. With no Organisation chosen yet, every Design is offered, by Organisation.
	_, body = admin.get("/admin/courses/new")
	expectAll(t, body, "Adam only (GIATMARA)", "Kpm look (KPM)")
	res, body = admin.post("/admin/courses", url.Values{"title": {"Go Next"}, "description": {"More."}, "organisation_id": {orgA}, "design_id": {b}})
	expectStatus(t, res, body, http.StatusUnprocessableEntity, refused)
	res, body = admin.post("/admin/courses", url.Values{"title": {"Go Next"}, "description": {"More."}, "organisation_id": {orgA}, "design_id": {a}})
	expectStatus(t, res, body, http.StatusSeeOther, "")
	start, end := liveDates()
	copyOf := func(design string) (*http.Response, string) {
		return admin.post("/admin/courses/"+id+"/duplicate", url.Values{"title": {"Go Copy"}, "description": {"More."}, "start_date": {start},
			"end_date": {end}, "days": {"2"}, "organisation_id": {orgA}, "design_id": {design}})
	}
	res, body = copyOf(b)
	expectStatus(t, res, body, http.StatusUnprocessableEntity, refused)
	res, body = copyOf(a)
	expectStatus(t, res, body, http.StatusSeeOther, "")
}

func TestAManualCertificateOnALiveCourseWithADesignRecordsAndPrintsIt(t *testing.T) {
	t.Parallel()
	d := designCertificate(t, 1)
	res, body := d.admin.issueManual(d.course, "Siti Aminah, A1234567")
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = d.admin.get("/admin/certificates?q=Siti")
	ids := certificateIDs(body)
	if len(ids) != 1 {
		t.Fatalf("want Siti's Certificate on the Admin list, got %v: %s", ids, body)
	}
	pdf := d.admin.pdfBody("/certificates/" + ids[0] + "/pdf")
	expectAll(t, pdf, imageSize(210, 297))
	if size, x, y := namePlacedOnPDF(t, pdf, "SITI AMINAH"); size != 24 || !within1mm(x, 105) || !within1mm(y, 120) {
		t.Fatalf("the Manual Certificate's name prints at %v pt centred on %.1f, %.1f mm, want 24 pt on 105, 120", size, x, y)
	}
	expectNone(t, pdf, "PCC-LMS-")

	all := d.admin.pdfBody("/admin/courses/" + d.course + "/manual-certificates.pdf")
	expectAll(t, all, imageSize(210, 297), "SITI AMINAH")
}

func TestTheDesignAdminPagesAreInMalayAndEnglish(t *testing.T) {
	t.Parallel()
	s := adminIn(t, "ms")
	org := s.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	design := s.addDesign(org, "Adam sahaja", a4Artwork(t, 1), 105, 120, 24, 150)
	for path, want := range map[string]string{
		"/admin/organisations/" + org + "/edit":                        "Reka Bentuk Sijil",
		"/admin/organisations/" + org + "/designs/" + design + "/edit": "Sunting Reka Bentuk",
		"/admin/courses/new":                                           "Reka Bentuk Sijil",
	} {
		_, body := s.get(path)
		expectLanguage(t, body, "ms", want)
	}
	_, body := s.get("/admin/organisations/" + org + "/edit")
	expectAll(t, body, "Adam sahaja", "Tambah Reka Bentuk", "Karya seni")
	s.switchLanguage("en", "/")
	_, body = s.get("/admin/organisations/" + org + "/edit")
	expectLanguage(t, body, "en", "Certificate Designs")
	expectAll(t, body, "Add a Design")
}

func TestTheDesignMigrationUndoesAndRedoesLeavingCertificatesOnCAVELMSsOwnDesign(t *testing.T) {
	t.Parallel()
	d := designCertificate(t, 1)
	if err := app.MigrateDownTo(context.Background(), d.admin.db, 171); err != nil {
		t.Fatal(err)
	}
	d.admin.restart() // migrates up again
	pdf := d.pdf()
	expectAll(t, pdf, append(builtInArtwork, "PCC-LMS-")...)
	expectNone(t, pdf, imageSize(210, 297))
}
