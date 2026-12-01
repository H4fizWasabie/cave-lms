package app_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"maps"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"testing"
)

// a4Artwork is a blank A4 portrait artwork (210 by 297 mm, at 1 pixel to the mm), as a PNG: w by h so a test can tell
// which artwork a PDF carries.
func a4Artwork(t *testing.T, scale int) []byte { return pngOfSize(t, 210*scale, 297*scale) }

var designEditLink = regexp.MustCompile(`/admin/organisations/\d+/designs/(\d+)/edit`)

// saveDesign posts the Design form to path as multipart, with artwork as its file when not nil.
func (s *site) saveDesign(path string, fields map[string]string, artwork []byte) (*http.Response, string) {
	s.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for name, value := range fields {
		if err := mw.WriteField(name, value); err != nil {
			s.t.Fatal(err)
		}
	}
	if artwork != nil {
		fw, err := mw.CreateFormFile("artwork", "artwork")
		if err != nil {
			s.t.Fatal(err)
		}
		if _, err := fw.Write(artwork); err != nil {
			s.t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		s.t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, s.server.URL+path, &buf)
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return s.do(req)
}

// addDesign adds a Design called name to the Organisation with its name at x, y mm, size pt and width mm, and returns
// its ID. A zero size leaves the placement to its defaults.
func (s *site) addDesign(org, name string, artwork []byte, x, y, size, width float64) string {
	return s.addDesignWith(org, name, artwork, x, y, size, width, nil)
}

// addDesignWith is addDesign with extra form fields, such as "ic_on": "1" to switch the IC on.
func (s *site) addDesignWith(org, name string, artwork []byte, x, y, size, width float64, extra map[string]string) string {
	s.t.Helper()
	fields := map[string]string{"name": name, "name_on": "1", "name_bold": "1"}
	maps.Copy(fields, extra)
	if size > 0 {
		fields["name_x"], fields["name_y"] = fmt.Sprint(x), fmt.Sprint(y)
		fields["name_size"], fields["name_width"] = fmt.Sprint(size), fmt.Sprint(width)
	}
	res, body := s.saveDesign("/admin/organisations/"+org+"/designs", fields, artwork)
	expectStatus(s.t, res, body, http.StatusSeeOther, "")
	_, body = s.get("/admin/organisations/" + org + "/edit")
	m := designEditLink.FindAllStringSubmatch(body, -1)
	if m == nil {
		s.t.Fatalf("no Design on the Organisation's page: %s", body)
	}
	newest := 0 // the page lists Designs by name, so the one just added is the highest ID
	for _, l := range m {
		if id, _ := strconv.Atoi(l[1]); id > newest {
			newest = id
		}
	}
	return strconv.Itoa(newest)
}

// pickDesign sets the Course's Organisation and Design, keeping the rest of the Live Course as liveCourse made it.
func (s *site) pickDesign(courseID, org, design string) (*http.Response, string) {
	s.t.Helper()
	start, end := liveDates()
	return s.post("/admin/courses/"+courseID, url.Values{"title": {"Go for Acme"}, "description": {"For Acme."},
		"start_date": {start}, "end_date": {end}, "days": {"2"}, "organisation_id": {org}, "design_id": {design}})
}

func TestAnAdminAddsACertificateDesignToAnOrganisationWithItsArtworkAndWherePrintsTheName(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAdmin()
	org := s.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	_, body := s.get("/admin/organisations/" + org + "/edit")
	expectAll(t, body, "Certificate Designs", "No Designs yet.", `name="artwork"`, `name="name_x"`)

	design := s.addDesign(org, "Adam only", a4Artwork(t, 1), 105, 120, 24, 150)
	_, body = s.get("/admin/organisations/" + org + "/edit")
	expectAll(t, body, "Adam only")

	_, body = s.get("/admin/organisations/" + org + "/designs/" + design + "/edit")
	expectAll(t, body, `value="Adam only"`, `name="name_x" `, `value="105"`, `value="120"`, `value="24"`, `value="150"`)

	res, body := s.saveDesign("/admin/organisations/"+org+"/designs/"+design, map[string]string{"name": "Adam and Dinor",
		"name_x": "100", "name_y": "130", "name_size": "20", "name_width": "140"}, nil)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = s.get("/admin/organisations/" + org + "/designs/" + design + "/edit")
	expectAll(t, body, `value="Adam and Dinor"`, `value="100"`, `value="130"`, `value="20"`, `value="140"`)
}

func TestACertificateDesignRefusesArtworkThatIsNotAnA4PortraitJPEGOrPNGWithTheReason(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAdmin()
	org := s.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	for _, c := range []struct {
		name    string
		artwork []byte
		want    map[string]string
	}{
		{"landscape", pngOfSize(t, 297, 210), map[string]string{"en": "A4 portrait", "ms": "A4 potret"}},
		{"square", pngOfSize(t, 200, 200), map[string]string{"en": "A4 portrait", "ms": "A4 potret"}},
		{"text", []byte("not an image"), map[string]string{"en": "JPEG or PNG", "ms": "JPEG atau PNG"}},
		{"none", nil, map[string]string{"en": "Upload the artwork", "ms": "Muat naik karya seni"}},
	} {
		for lang, want := range c.want {
			s.switchLanguage(lang, "/")
			res, body := s.saveDesign("/admin/organisations/"+org+"/designs", map[string]string{"name": c.name}, c.artwork)
			expectStatus(t, res, body, http.StatusUnprocessableEntity, want)
		}
	}
	s.switchLanguage("en", "/")
	res, body := s.saveDesign("/admin/organisations/"+org+"/designs", map[string]string{"name": " "}, a4Artwork(t, 1))
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Enter a name for the Design.")
	res, body = s.saveDesign("/admin/organisations/"+org+"/designs", map[string]string{"name": "Wild", "name_x": "500", "name_size": "24", "name_width": "100", "name_y": "50"}, a4Artwork(t, 1))
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "within the A4 page")
	_, body = s.get("/admin/organisations/" + org + "/edit")
	expectAll(t, body, "No Designs yet.")

	huge := bytes.Repeat([]byte{0}, 21<<20)
	res, body = s.saveDesign("/admin/organisations/"+org+"/designs", map[string]string{"name": "Huge"}, huge)
	expectStatus(t, res, body, http.StatusRequestEntityTooLarge, "20 MB")
}

func TestOnlyTheAdminManagesCertificateDesigns(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAdmin()
	org := s.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	design := s.addDesign(org, "Adam only", a4Artwork(t, 1), 105, 96, 24, 150)
	s.logOut()
	s.loginAsNewLearner("Ada", "ada@example.com", certPassword)
	res, body := s.saveDesign("/admin/organisations/"+org+"/designs", map[string]string{"name": "Mine"}, a4Artwork(t, 1))
	expectStatus(t, res, body, http.StatusForbidden, "")
	res, body = s.get("/admin/organisations/" + org + "/designs/" + design + "/edit")
	expectStatus(t, res, body, http.StatusForbidden, "")
	res, body = s.saveDesign("/admin/organisations/"+org+"/designs/"+design, map[string]string{"name": "Mine"}, nil)
	expectStatus(t, res, body, http.StatusForbidden, "")
}

// pngHeaderOfSize is a PNG that declares w by h pixels and carries none: enough for its size to be read, as an
// image too large to decode is refused before any of its pixels are.
func pngHeaderOfSize(w, h uint32) []byte {
	ihdr := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, w), h)
	ihdr = append(ihdr, 8, 6, 0, 0, 0) // 8 bits, RGBA
	chunk := binary.BigEndian.AppendUint32(nil, uint32(len(ihdr)))
	chunk = append(chunk, "IHDR"...)
	chunk = append(chunk, ihdr...)
	return append(append([]byte("\x89PNG\r\n\x1a\n"), chunk...), binary.BigEndian.AppendUint32(nil, crc32.ChecksumIEEE(chunk[4:]))...)
}

func TestACertificateDesignRefusesArtworkTooLargeToDecodeWithASizeReasonNotATypeReason(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAdmin()
	org := s.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	for lang, want := range map[string]string{"en": "too large", "ms": "terlalu besar"} {
		s.switchLanguage(lang, "/")
		res, body := s.saveDesign("/admin/organisations/"+org+"/designs", map[string]string{"name": "Huge pixels"}, pngHeaderOfSize(10000, 14000))
		expectStatus(t, res, body, http.StatusUnprocessableEntity, want)
		expectNone(t, body, "must be a JPEG or PNG", "mestilah imej JPEG atau PNG")

		res, body = s.saveDesign("/admin/organisations/"+org+"/designs", map[string]string{"name": "Huge file"}, bytes.Repeat([]byte{0}, 21<<20))
		expectStatus(t, res, body, http.StatusRequestEntityTooLarge, "20 MB")
		expectNone(t, body, "must be a JPEG or PNG", "mestilah imej JPEG atau PNG")
	}
	_, body := s.get("/admin/organisations/" + org + "/edit")
	expectNone(t, body, "Huge")
}

func TestACertificateDesignAnyCertificateUsesCannotBeEdited(t *testing.T) {
	t.Parallel()
	d := designCertificate(t, 1)
	edit := "/admin/organisations/" + d.org + "/designs/" + d.design
	for lang, want := range map[string]string{"en": "cannot be changed", "ms": "tidak boleh diubah"} {
		d.admin.switchLanguage(lang, "/")
		res, body := d.admin.get(edit + "/edit")
		expectStatus(t, res, body, http.StatusOK, want)
		expectNone(t, body, `name="name_x"`, `name="artwork"`)

		res, body = d.admin.saveDesign(edit, map[string]string{"name": "Changed", "name_x": "10", "name_y": "10", "name_size": "12", "name_width": "50"}, a4Artwork(t, 2))
		expectStatus(t, res, body, http.StatusConflict, want)
	}
	d.admin.switchLanguage("en", "/")
	_, body := d.admin.get(edit + "/edit")
	expectNone(t, body, "Changed")
	size, x, y := namePlacedOnPDF(t, d.pdf(), "ADA")
	if size != 24 || !within1mm(x, 105) || !within1mm(y, 120) {
		t.Fatalf("the name prints at %v pt centred on %.1f, %.1f mm after a refused edit, want 24 pt on 105, 120", size, x, y)
	}
	expectAll(t, d.pdf(), imageSize(210, 297))

	unused := d.admin.addDesign(d.org, "Not yet used", a4Artwork(t, 1), 105, 120, 24, 150)
	res, body := d.admin.saveDesign("/admin/organisations/"+d.org+"/designs/"+unused, map[string]string{"name": "Still editable"}, nil)
	expectStatus(t, res, body, http.StatusSeeOther, "")
}

func TestAnOrganisationWithCertificateDesignsIsNotDeletedAndSaysSoInsteadOfBlamingALiveCourse(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAdmin()
	org := s.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	s.addDesign(org, "Adam only", a4Artwork(t, 1), 105, 120, 24, 150)
	for lang, want := range map[string]string{"en": "has Certificate Designs", "ms": "mempunyai Reka Bentuk Sijil"} {
		s.switchLanguage(lang, "/")
		res, body := s.post("/admin/organisations/"+org+"/delete", confirming)
		expectStatus(t, res, body, http.StatusConflict, want)
		expectNone(t, body, "A Live Course uses", "Kursus Langsung menggunakan")
	}
	_, body := s.get("/admin/organisations")
	expectAll(t, body, "GIATMARA")
}
