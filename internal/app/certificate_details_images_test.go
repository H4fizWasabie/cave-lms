package app_test

import (
	"math"
	"net/http"
	"net/url"
	"regexp"
	"testing"
)

// otherImages are the images the PDF draws besides the artwork, which covers the whole page.
func otherImages(t *testing.T, pdf string) []drawnImage {
	t.Helper()
	all := imagesOnPDF(t, pdf)
	if len(all) == 0 || all[0].W < 209 {
		t.Fatalf("the PDF does not start with its artwork: %+v", all)
	}
	return all[1:]
}

func TestALogoBadgeAndQRCodePrintAtTheirPointsInTheirBoxesAndOnlyWhenSwitchedOn(t *testing.T) {
	t.Parallel()
	d := designCertificateWith(t, 1, map[string]string{
		"logo_on": "1", "logo_x": "50", "logo_y": "40", "logo_size": "40",
		"badge_on": "1", "badge_x": "40", "badge_y": "240", "badge_size": "30",
		"qr_on": "1", "qr_x": "170", "qr_y": "250", "qr_size": "25"})
	pdf := d.pdf()
	images := otherImages(t, pdf)
	if len(images) != 3 {
		t.Fatalf("the PDF draws %d images besides the artwork, want the logo, badge and QR code: %+v", len(images), images)
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 1 }
	logo, badge, qr := images[0], images[1], images[2]
	if !near(logo.X, 50) || !near(logo.Y, 40) || !near(logo.H, 40) || !near(logo.W, 40*11/13.0) { // the 11 by 13 logo, in a 40 mm box
		t.Fatalf("the logo is %.1f by %.1f mm centred on %.1f, %.1f, want 40 mm tall, in proportion, on 50, 40", logo.W, logo.H, logo.X, logo.Y)
	}
	if !near(badge.X, 40) || !near(badge.Y, 240) || !near(max(badge.W, badge.H), 30) || min(badge.W, badge.H) <= 0 {
		t.Fatalf("the badge is %.1f by %.1f mm centred on %.1f, %.1f, want 30 mm at most, on 40, 240", badge.W, badge.H, badge.X, badge.Y)
	}
	if !near(qr.X, 170) || !near(qr.Y, 250) || !near(qr.W, 25) || !near(qr.H, 25) {
		t.Fatalf("the QR code is %.1f by %.1f mm centred on %.1f, %.1f, want 25 mm square on 170, 250", qr.W, qr.H, qr.X, qr.Y)
	}
	// The QR code opens the Certificate's check page.
	expectAll(t, pdf, "/Subtype /Link", "(https://cave.example.invalid/certificates/"+d.cert+")")

	for _, off := range []string{"logo", "badge", "qr"} {
		on := map[string]string{"logo_on": "1", "badge_on": "1", "qr_on": "1"}
		delete(on, off+"_on")
		got := otherImages(t, designCertificateWith(t, 1, on).pdf())
		if len(got) != 2 {
			t.Fatalf("with the %s off the PDF draws %d images besides the artwork, want the other two", off, len(got))
		}
	}
}

func TestACertificateWithoutALogoOrBadgePrintsNoneEvenWhenSwitchedOn(t *testing.T) {
	t.Parallel()
	d := designCertificateWith(t, 1, map[string]string{"logo_on": "1", "badge_on": "1"})
	d.admin.db.Exec(`UPDATE certificates SET logo_key = NULL, days = NULL WHERE id = $1`, d.cert)
	if got := otherImages(t, d.pdf()); len(got) != 0 {
		t.Fatalf("the PDF draws %d images besides the artwork, want none: %+v", len(got), got)
	}
}

var certificateNumberOnPDF = regexp.MustCompile(`\((PCC-LMS-\d+)\)`)

func TestTheCertificateNumberPrintsAtItsPlacementOnlyWhenSwitchedOn(t *testing.T) {
	t.Parallel()
	d := designCertificateWith(t, 1, map[string]string{"number_on": "1", "number_x": "105", "number_y": "285", "number_size": "10",
		"number_width": "80", "number_font": "sans", "number_color": "#444444"})
	pdf := d.pdf()
	m := certificateNumberOnPDF.FindStringSubmatch(pdf)
	if m == nil {
		t.Fatal("the PDF prints no Certificate No.")
	}
	expectText(t, pdf, m[1], "Helvetica", 10, 105, 285, "0.267 0.267 0.267")
	expectNone(t, pdf, "CERTIFICATE NO.")
}

func TestADesignWithTheNumberAndQRCodeOffPrintsNeitherAndTheCheckPageStillFindsTheCertificateByNameAndIC(t *testing.T) {
	t.Parallel()
	d := designCertificateWith(t, 1, map[string]string{"ic_on": "1", "ic_x": "105", "ic_y": "140"})
	pdf := d.pdf()
	expectNone(t, pdf, "PCC-LMS-", "/Subtype /Link", "/certificates/"+d.cert)
	if got := otherImages(t, pdf); len(got) != 0 {
		t.Fatalf("the PDF draws %d images besides the artwork, want no QR code: %+v", len(got), got)
	}
	res, body := d.admin.post("/certificates", url.Values{"q": {"951206085555"}, "name": {"Ada"}})
	expectStatus(t, res, body, http.StatusOK, "/certificates/"+d.cert)
}
