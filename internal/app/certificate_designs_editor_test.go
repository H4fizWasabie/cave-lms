package app_test

import (
	"bytes"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// sampleName is the Learner's name the sample details print, in capitals as a Certificate prints it.
const sampleName = "NUR AISYAH BINTI MOHD ZULKIFLI ABDUL RAHMAN"

// boxOf is the editor's box for the detail key on a Design page, its opening tag and what it holds, "" for none.
func boxOf(body, key string) string {
	return regexp.MustCompile(`(?s)<div class="de-box[^>]*data-detail="` + key + `"[^>]*>.*?</div>`).FindString(body)
}

func TestTheDesignEditorShowsTheArtworkAndABoxForEachSwitchedOnDetailAtItsPlacementWithSampleDetails(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAdmin()
	org := s.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	design := s.addDesignWith(org, "Adam only", a4Artwork(t, 1), 105, 120, 24, 150, map[string]string{
		"ic_on": "1", "ic_x": "60.5", "ic_y": "140", "dates_on": "1", "qr_on": "1", "qr_x": "175", "qr_y": "255", "qr_size": "25"})
	page := "/admin/organisations/" + org + "/designs/" + design

	_, body := s.get(page + "/edit")
	expectAll(t, body, `<img src="/certificate-designs/`+design+`/artwork"`, `/static/design-editor.js`, page+"/sample.pdf")

	name := boxOf(body, "name")
	expectAll(t, name, `data-x="105"`, `data-y="120"`, `left: 50%`, sampleName)
	ic := boxOf(body, "ic")
	expectAll(t, ic, `data-x="60.5"`, `data-y="140"`, "950412-10-5678")
	expectAll(t, boxOf(body, "dates"), "30 November - 1 Disember 2026") // the Design's dates are in Malay
	qr := boxOf(body, "qr")
	expectAll(t, qr, `data-x="175"`, `data-y="255"`, `data-size="25"`, "QR code")
	expectAll(t, boxOf(body, "title"), "hidden") // off: there for the script to show when it is switched on
	expectAll(t, boxOf(body, "number"), "hidden", "PCC-LMS-260001")
	expectAll(t, body, `name="ic_x"`, `value="60.5"`) // the typed fields are still there

	s.switchLanguage("ms", "/")
	_, body = s.get(page + "/edit")
	expectAll(t, boxOf(body, "qr"), "Kod QR")
}

func TestTheDesignFormStillSavesTypedPlacementsWithoutTheScriptAndTheEditorShowsThem(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAdmin()
	org := s.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	design := s.addDesign(org, "Adam only", a4Artwork(t, 1), 105, 120, 24, 150)
	page := "/admin/organisations/" + org + "/designs/" + design

	res, body := s.saveDesign(page, map[string]string{"name": "Adam only", "ic_on": "1", "ic_x": "80.5", "ic_y": "130",
		"name_on": "1", "name_x": "100", "name_y": "110"}, nil)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = s.get(page + "/edit")
	expectAll(t, boxOf(body, "ic"), `data-x="80.5"`, `data-y="130"`)
	expectAll(t, boxOf(body, "name"), `data-x="100"`, `data-y="110"`)
}

func TestAddingADesignOpensItsEditorToPlaceTheDetails(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAdmin()
	org := s.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	res, body := s.saveDesign("/admin/organisations/"+org+"/designs", map[string]string{"name": "Adam only", "name_on": "1"}, a4Artwork(t, 1))
	expectStatus(t, res, body, http.StatusSeeOther, "")
	if got := res.Header.Get("Location"); !designEditLink.MatchString(got) {
		t.Fatalf("a new Design redirects to %q, want its edit page", got)
	}
}

func TestALockedDesignShowsItsPreviewReadOnlyBesideTheSamplePDFLink(t *testing.T) {
	t.Parallel()
	d := designCertificateWith(t, 1, map[string]string{"ic_on": "1", "ic_x": "60.5", "ic_y": "140"})
	page := "/admin/organisations/" + d.org + "/designs/" + d.design

	_, body := d.admin.get(page + "/edit")
	expectAll(t, body, "cannot be changed", `<img src="/certificate-designs/`+d.design+`/artwork"`, page+"/sample.pdf")
	expectAll(t, boxOf(body, "name"), `data-x="105"`, `data-y="120"`, sampleName)
	expectAll(t, boxOf(body, "ic"), `data-x="60.5"`)
	expectNone(t, body, `data-detail="title"`, `data-detail="qr"`, `name="ic_x"`, `design-editor.js`) // off details have no box
}

func TestTheSamplePDFDrawsAnyDesignWithTheSampleDetailsThroughTheCertificatePath(t *testing.T) {
	t.Parallel()
	d := designCertificateWith(t, 1, map[string]string{"ic_on": "1", "ic_x": "60.5", "ic_y": "140", "number_on": "1", "qr_on": "1", "dates_on": "1"})
	fresh := d.admin.addDesignWith(d.org, "Fresh", a4Artwork(t, 2), 100, 130, 20, 150, map[string]string{"ic_on": "1", "dates_on": "1", "venue_on": "1"})
	for _, design := range []string{d.design, fresh} { // locked, then new
		res, _ := d.admin.get("/admin/organisations/" + d.org + "/designs/" + design + "/sample.pdf")
		if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "application/pdf" {
			t.Fatalf("sample PDF = %d %q, want 200 application/pdf", res.StatusCode, res.Header.Get("Content-Type"))
		}
		pdf := d.admin.pdfBody("/admin/organisations/" + d.org + "/designs/" + design + "/sample.pdf")
		expectAll(t, pdf, "("+sampleName+") Tj", "(950412-10-5678) Tj", "30 November - 1 Disember 2026")
	}
	expectAll(t, d.admin.pdfBody("/admin/organisations/"+d.org+"/designs/"+fresh+"/sample.pdf"), "(Dewan Utama, Kuala Lumpur) Tj")
	_, body := d.admin.get("/admin/organisations/" + d.org + "/designs/" + fresh + "/edit")
	expectAll(t, boxOf(body, "venue"), "Dewan Utama, Kuala Lumpur")
	pdf := d.admin.pdfBody("/admin/organisations/" + d.org + "/designs/" + d.design + "/sample.pdf")
	expectAll(t, pdf, imageSize(210, 297), "(PCC-LMS-260001) Tj")
	size, x, y := namePlacedOnPDF(t, pdf, sampleName)
	if size > 24 || !within1mm(x, 105) || !within1mm(y, 120) {
		t.Fatalf("the sample name prints at %v pt centred on %.1f, %.1f mm, want at most 24 pt on 105, 120", size, x, y)
	}
}

func TestOnlyTheAdminGetsADesignsSampleAndArtworkAndOnlyThroughItsOwnOrganisation(t *testing.T) {
	t.Parallel()
	d := designCertificate(t, 1)
	other := d.admin.addOrganisation("KPM", pngOfSize(t, 11, 13))
	artwork := a4Artwork(t, 1)
	own := "/admin/organisations/" + d.org + "/designs/" + d.design

	res, body := d.admin.get("/certificate-designs/" + d.design + "/artwork")
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "image/png" || !bytes.Equal([]byte(body), artwork) {
		t.Fatalf("artwork = %d %q, %d bytes, want 200 image/png of the uploaded %d bytes", res.StatusCode, res.Header.Get("Content-Type"), len(body), len(artwork))
	}
	for _, path := range []string{"/sample.pdf"} {
		res, body = d.admin.get("/admin/organisations/" + other + "/designs/" + d.design + path)
		expectStatus(t, res, body, http.StatusNotFound, "")
		res, body = d.ada.get(own + path)
		expectStatus(t, res, body, http.StatusForbidden, "")
	}
	d.ada.logOut()
	res, body = d.ada.get(own + "/sample.pdf")
	if res.StatusCode == http.StatusOK || strings.Contains(body, sampleName) {
		t.Fatalf("a visitor gets the sample PDF: %d", res.StatusCode)
	}
}

func TestAnOrganisationsPageLinksEachDesignsSamplePDFLockedOrNot(t *testing.T) {
	t.Parallel()
	d := designCertificate(t, 1)
	spare := d.admin.addDesign(d.org, "Spare", a4Artwork(t, 1), 105, 120, 24, 150)
	expectAll(t, listed(t, d.admin, d.org, "Adam only"), "/designs/"+d.design+"/sample.pdf", "Sample PDF")
	expectAll(t, listed(t, d.admin, d.org, "Spare"), "/designs/"+spare+"/sample.pdf")
}
