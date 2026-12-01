package app_test

import (
	"bytes"
	"fmt"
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
	s.t.Helper()
	fields := map[string]string{"name": name}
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
