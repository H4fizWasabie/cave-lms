package app_test

import (
	"archive/zip"
	"bytes"
	"image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// previewText is a text detail of a Certificate's web preview: where its baseline and centre are and its size, in mm.
type previewText struct {
	Text    string
	X, Y, S float64
}

var previewTextEl = regexp.MustCompile(`<text class="cert-d [^"]*" style="[^"]*" x="([\d.]+)" y="([\d.]+)" font-size="([\d.]+)">([^<]*)</text>`)

// previewTexts lists the text details the preview art draws, in order.
func previewTexts(t *testing.T, art string) []previewText {
	t.Helper()
	var list []previewText
	for _, m := range previewTextEl.FindAllStringSubmatch(art, -1) {
		x, _ := strconv.ParseFloat(m[1], 64)
		y, _ := strconv.ParseFloat(m[2], 64)
		s, _ := strconv.ParseFloat(m[3], 64)
		list = append(list, previewText{m[4], x, y, s})
	}
	return list
}

// previewOf is the preview of Certificate id on the page body, or fails the test.
func previewOf(t *testing.T, body, id string) string {
	t.Helper()
	for _, chunk := range strings.Split(body, `<svg class="cert-art"`)[1:] {
		if art, _, _ := strings.Cut(chunk, "</svg>"); strings.Contains(art, `id="cert-art-`+id+`-badge-edge"`) {
			return art
		}
	}
	t.Fatalf("the page shows no preview of Certificate %s: %s", id, body)
	return ""
}

// expectPreviewMatchesPDF fails the test unless every text the preview draws is printed by the PDF at the same centre,
// baseline and size, and returns the texts.
func expectPreviewMatchesPDF(t *testing.T, art, pdf string) []previewText {
	t.Helper()
	list := previewTexts(t, art)
	for _, p := range list {
		got := textOnPDF(t, pdf, p.Text)
		if math.Abs(got.X-p.X) > .05 || math.Abs(got.baseline-p.Y) > .05 || math.Abs(got.Size*25.4/72-p.S) > .01 {
			t.Errorf("%q: the preview draws it %.2f mm tall centred on %.2f with its baseline on %.2f mm; the PDF prints %.2f pt centred on %.2f with its baseline on %.2f mm",
				p.Text, p.S, p.X, p.Y, got.Size, got.X, got.baseline)
		}
	}
	return list
}

func texts(list []previewText) (got []string) {
	for _, p := range list {
		got = append(got, p.Text)
	}
	return got
}

// everyDetail switches every detail of a Design on, at places of its own.
var everyDetail = map[string]string{
	"title_on": "1", "title_x": "105", "title_y": "150", "title_size": "16", "title_width": "150", "title_font": "serif", "title_bold": "1",
	"dates_on": "1", "dates_x": "105", "dates_y": "160", "dates_size": "12", "dates_width": "150", "dates_font": "serif",
	"issued_on": "1", "issued_x": "60", "issued_y": "270", "issued_size": "10", "issued_width": "80", "issued_font": "sans",
	"number_on": "1", "number_x": "105", "number_y": "285", "number_size": "10", "number_width": "80", "number_font": "sans", "number_color": "#444444",
	"ic_on": "1", "ic_x": "105", "ic_y": "140",
	"logo_on": "1", "logo_x": "50", "logo_y": "40", "logo_size": "40",
	"badge_on": "1", "badge_x": "40", "badge_y": "240", "badge_size": "30",
	"qr_on": "1", "qr_x": "170", "qr_y": "250", "qr_size": "25",
}

func TestThePreviewOfACertificateOnADesignShowsItsArtworkAndEachSwitchedOnDetailAtThePDFsPlacementAndNeverTheIC(t *testing.T) {
	t.Parallel()
	d := designCertificateWith(t, 1, everyDetail)
	pdf := d.pdf()
	_, body := d.ada.get("/my-certificates")
	art := previewOf(t, body, d.cert)

	expectAll(t, art, `<image href="/certificate-designs/`+d.design+`/artwork" x="0" y="0" width="210" height="297"`)
	expectNone(t, art, "OF COMPETENCY", "THIS IS TO CERTIFY THAT", "cert-corner", "CERTIFICATE NO.", "951206-08-5555", "951206") // never the IC, nor CAVELMS's own design
	list := expectPreviewMatchesPDF(t, art, pdf)
	if got := texts(list); len(got) != 5 || got[0] != "ADA" || got[1] != "Go for Acme" || !strings.HasPrefix(got[3], "PCC-LMS-") {
		t.Fatalf("the preview draws %q, want the name, title, dates, number and issue date in that order (and no IC)", got)
	}
	if math.Abs(list[0].S-ptMMOf(24)) > .001 || list[0].X != 105 {
		t.Fatalf("the name is drawn %v mm tall centred on %v, want 24 pt on 105", list[0].S, list[0].X)
	}

	// The logo, badge and QR sketch sit in the boxes the PDF draws them in.
	images := otherImages(t, pdf)
	boxes := regexp.MustCompile(`<image [^>]*?href="(/certificate-logo/[^"]+|/static/pcc-[^"?]+)[^"]*"[^>]*? x="([\d.]+)" y="([\d.]+)" width="([\d.]+)" height="([\d.]+)"`).FindAllStringSubmatch(art, -1)
	if len(boxes) != 2 || len(images) != 3 {
		t.Fatalf("the preview draws %d images and the PDF %d besides the artwork, want the logo and badge, and with the QR code three: %v", len(boxes), len(images), boxes)
	}
	for i, m := range boxes {
		x, _ := strconv.ParseFloat(m[2], 64)
		y, _ := strconv.ParseFloat(m[3], 64)
		w, _ := strconv.ParseFloat(m[4], 64)
		h, _ := strconv.ParseFloat(m[5], 64)
		if img := images[i]; math.Abs(x+w/2-img.X) > 1 || math.Abs(y+h/2-img.Y) > 1 {
			t.Errorf("%s is centred on %.1f, %.1f mm in the preview and %.1f, %.1f in the PDF", m[1], x+w/2, y+h/2, img.X, img.Y)
		}
	}
	qr := regexp.MustCompile(`<g class="cert-art-qr" transform="translate\(([\d.]+) ([\d.]+)\) scale\(([\d.]+)\)"`).FindStringSubmatch(art)
	if qr == nil {
		t.Fatalf("the preview draws no QR code: %s", art)
	}
	x, _ := strconv.ParseFloat(qr[1], 64)
	y, _ := strconv.ParseFloat(qr[2], 64)
	scale, _ := strconv.ParseFloat(qr[3], 64)
	if side := 19.3 * scale; math.Abs(side-25) > .1 || math.Abs(x+side/2-170) > .1 || math.Abs(y+side/2-250) > .1 {
		t.Errorf("the QR code is %.1f mm square centred on %.1f, %.1f, want 25 mm on 170, 250", side, x+side/2, y+side/2)
	}

	// The same Certificate on the Exam result page.
	var attempt string
	if err := d.admin.db.QueryRow(`SELECT id FROM exam_attempts LIMIT 1`).Scan(&attempt); err != nil {
		t.Fatal(err)
	}
	_, body = d.ada.get("/courses/" + d.course + "/exam/attempts/" + attempt)
	expectAll(t, certArt(t, body), `href="/certificate-designs/`+d.design+`/artwork"`, ">ADA<")
	expectNone(t, certArt(t, body), "951206")
}

func ptMMOf(pt float64) float64 { return math.Round(pt*25.4/72*1000) / 1000 }

func TestTheNamesAndTitlesOfThePreviewShrinkAndWrapAsThePDFDoes(t *testing.T) {
	t.Parallel()
	d := designCertificateWith(t, 1, map[string]string{"title_on": "1", "title_x": "105", "title_y": "150", "title_size": "16", "title_width": "50", "title_font": "serif", "title_bold": "1"})
	long := "Puteri Nur Aisyah Humaira binti Mohd Shahrizal Abdul Wahhabi Al-Haddad Syed Zainal Abidin"
	if _, err := d.admin.db.Exec(`UPDATE certificates SET learner_name = $2, course_title = $3 WHERE id = $1`, d.cert, long,
		"Professional Competency in Advanced Applied Cybersecurity Operations for Government Bodies"); err != nil {
		t.Fatal(err)
	}
	_, body := d.ada.get("/my-certificates")
	list := expectPreviewMatchesPDF(t, previewOf(t, body, d.cert), d.pdf())
	if len(list) < 3 || list[0].Text != strings.ToUpper(long) || list[0].S >= ptMMOf(24) {
		t.Fatalf("the preview draws %+v, want the name shrunk and the title on several lines", list)
	}
}

func TestACertificateWithNoDesignKeepsItsBuiltInPreviewAndLinksNoArtwork(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.adaEarns()
	_, body := s.get("/my-certificates")
	expectAll(t, certArt(t, body), "THIS IS TO CERTIFY THAT", "CERTIFICATE NO.")
	expectNone(t, body, "/certificate-designs/")
}

func TestADesignsArtworkIsServedToTheAdminAndToTheLearnersWithACertificateOnItOnly(t *testing.T) {
	t.Parallel()
	d := designCertificate(t, 1)
	unused := d.admin.addDesign(d.org, "Not yet used", a4Artwork(t, 1), 105, 120, 24, 150)
	path := "/certificate-designs/" + d.design + "/artwork"
	for name, s := range map[string]*site{"Ada": d.ada, "the Admin": d.admin} {
		res, body := s.get(path)
		cfg, err := png.DecodeConfig(strings.NewReader(body))
		if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "image/png" || err != nil || cfg.Width != 210 || cfg.Height != 297 {
			t.Errorf("GET %s as %s = %d %q %v, want the artwork", path, name, res.StatusCode, res.Header.Get("Content-Type"), err)
		}
	}
	// An unused Design's artwork can be replaced on edit under the same address, so browsers check before reusing it.
	if res, _ := d.admin.get(path); res.Header.Get("Cache-Control") != "private, no-cache" {
		t.Errorf("the artwork is cached as %q, want private, no-cache", res.Header.Get("Cache-Control"))
	}
	if res, body := d.admin.get("/certificate-designs/" + unused + "/artwork"); res.StatusCode != http.StatusOK {
		t.Errorf("the Admin gets %d for a Design no Certificate uses: %s", res.StatusCode, body)
	}

	bea := d.ada.second()
	bea.loginAsNewLearner("Bea", "bea@example.com", certPassword)
	for name, s := range map[string]*site{"another Learner": bea, "a visitor": d.ada.second()} {
		res, body := s.get(path)
		expectStatus(t, res, body, http.StatusNotFound, "")
		if strings.HasPrefix(body, "\x89PNG") {
			t.Errorf("%s was served the artwork", name)
		}
	}
	for _, p := range []string{"/certificate-designs/" + unused + "/artwork", "/certificate-designs/9999/artwork", "/certificate-designs/x/artwork"} {
		res, body := d.ada.get(p)
		expectStatus(t, res, body, http.StatusNotFound, "")
	}
}

func TestAReissuedCertificatePreviewsOnTheCoursesCurrentDesignAndTheRevokedOneOnItsOwn(t *testing.T) {
	t.Parallel()
	d := designCertificate(t, 1)
	second := d.admin.addDesign(d.org, "Adam and Dinor", a4Artwork(t, 2), 60, 200, 30, 100)
	res, body := d.admin.pickDesign(d.course, d.org, second)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	d.admin.post("/admin/certificates/"+d.cert+"/revoke", confirming)
	res, body = d.admin.post("/admin/certificates/"+d.cert+"/reissue", url.Values{"learner_name": {"Ada Lovelace"}})
	expectStatus(t, res, body, http.StatusSeeOther, "")

	_, body = d.ada.get("/my-certificates")
	ids := certificateIDs(body)
	if len(ids) != 2 {
		t.Fatalf("Ada has %d Certificates, want the revoked one and its reissue", len(ids))
	}
	old, fresh := previewOf(t, body, d.cert), previewOf(t, body, ids[len(ids)-1])
	expectAll(t, old, `href="/certificate-designs/`+d.design+`/artwork"`, ">ADA<")
	expectAll(t, fresh, `href="/certificate-designs/`+second+`/artwork"`, ">ADA LOVELACE<")
	if got := previewTexts(t, fresh); len(got) != 1 || got[0].X != 60 || math.Abs(got[0].S-ptMMOf(30)) > .001 {
		t.Fatalf("the reissued name is drawn %+v, want 30 pt on 60", got)
	}
}

// pageContent is what a one-page PDF draws, its content stream. Two PDFs of one Certificate differ in their creation
// date and in the order fpdf writes its objects, but not in this.
func pageContent(t *testing.T, pdf string) string {
	t.Helper()
	_, rest, ok := strings.Cut(pdf, "\nstream\n")
	content, _, closed := strings.Cut(rest, "\nendstream")
	if !ok || !closed {
		t.Fatalf("the PDF has no content stream: %.200q", pdf)
	}
	return content
}

func TestTheCertificateEmailAttachesTheSamePDFAsTheDownloadForACertificateOnADesign(t *testing.T) {
	t.Parallel()
	d := designCertificateWith(t, 1, everyDetail)
	var attached string
	for _, m := range d.ada.emailsTo("ada@example.com") {
		if len(m.Attachments) == 1 && strings.HasPrefix(m.Attachments[0].Filename, "certificate-") {
			attached = string(m.Attachments[0].Content)
		}
	}
	if attached == "" {
		t.Fatal("Ada was emailed no Certificate")
	}
	expectAll(t, attached, imageSize(210, 297), "ADA", "(https://cave.example.invalid/certificates/"+d.cert+")")
	if a, b := pageContent(t, attached), pageContent(t, d.pdf()); a != b {
		t.Fatalf("the emailed PDF draws %q, the downloaded one %q", a, b)
	}
}

// manualOnDesigns has Ada's Certificate on the first Design, then the Course pick the second and a Manual Certificate
// for Siti on it. The first Design's name is 24 pt on 105, 120 mm, the second's 30 pt on 60, 200.
func manualOnDesigns(t *testing.T) designCert {
	t.Helper()
	d := designCertificate(t, 1)
	second := d.admin.addDesign(d.org, "Adam and Dinor", a4Artwork(t, 2), 60, 200, 30, 100)
	res, body := d.admin.pickDesign(d.course, d.org, second)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	res, body = d.admin.issueManual(d.course, "Siti Aminah, A1234567")
	expectStatus(t, res, body, http.StatusSeeOther, "")
	return d
}

func TestPrintAllOfAManualCertificatesPrintsEachPageOnItsOwnDesign(t *testing.T) {
	t.Parallel()
	d := manualOnDesigns(t)
	// Move the first Design's Certificate to a Manual one so Print all carries one page on each Design.
	if _, err := d.admin.db.Exec(`UPDATE certificates SET learner_id = NULL, learner_name = 'Budi Hartono', learner_ic = 'B7654321' WHERE id = $1`, d.cert); err != nil {
		t.Fatal(err)
	}
	pdf := d.admin.pdfBody("/admin/courses/" + d.course + "/manual-certificates.pdf")
	if n := strings.Count(pdf, "/Type /Page\n"); n != 2 {
		t.Fatalf("Print all prints %d pages, want 2", n)
	}
	expectAll(t, pdf, imageSize(210, 297), imageSize(420, 594))
	expectText(t, pdf, "BUDI HARTONO", "Times-Bold", 24, 105, 120, "0.000 0.000 0.000") // on the Design it was issued with
	expectText(t, pdf, "SITI AMINAH", "Times-Bold", 30, 60, 200, "0.000 0.000 0.000")   // on the Course's current Design
}

func TestTheCourseCertificatesZipDrawsEachCertificateOnItsOwnDesign(t *testing.T) {
	t.Parallel()
	d := manualOnDesigns(t)
	res, raw := d.admin.get("/admin/courses/" + d.course + "/certificates.zip")
	expectStatus(t, res, raw, http.StatusOK, "")
	zr, err := zip.NewReader(strings.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	pdfs := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		pdfs[f.Name[strings.LastIndex(f.Name, "-")+1:]] = string(bytes.Clone(b))
	}
	if len(pdfs) != 2 {
		t.Fatalf("the ZIP holds %d PDFs, want Ada's and Siti's: %v", len(pdfs), len(raw))
	}
	ada, siti := pdfs["Ada.pdf"], pdfs["Aminah.pdf"]
	expectAll(t, ada, imageSize(210, 297))
	expectText(t, ada, "ADA", "Times-Bold", 24, 105, 120, "0.000 0.000 0.000")
	expectAll(t, siti, imageSize(420, 594))
	expectText(t, siti, "SITI AMINAH", "Times-Bold", 30, 60, 200, "0.000 0.000 0.000")
}
