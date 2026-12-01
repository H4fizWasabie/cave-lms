package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// venueOf reads the Venue stored on Course id, "" for none.
func (s *site) venueOf(id string) string {
	s.t.Helper()
	var v string
	if err := s.db.QueryRow(`SELECT COALESCE(venue, '') FROM courses WHERE id = $1`, id).Scan(&v); err != nil {
		s.t.Fatal(err)
	}
	return v
}

// liveForm is the Live Course form: the one liveCourse makes, run for org on design, with the Venue.
func liveForm(org, design, venue string) url.Values {
	start, end := liveDates()
	return url.Values{"title": {"Go for Acme"}, "description": {"For Acme."}, "start_date": {start}, "end_date": {end},
		"days": {"2"}, "organisation_id": {org}, "design_id": {design}, "venue": {venue}}
}

// venueCert is designCertificateWith for a Course that has the Venue when Ada earns her Certificate.
func venueCert(t *testing.T, venue string, fields map[string]string) designCert {
	t.Helper()
	admin, ada, id, qids := liveCourse(t, "2")
	d := designCert{admin: admin, ada: ada, course: id}
	d.org = admin.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	d.design = admin.addDesignWith(d.org, "Venue", a4Artwork(t, 1), 105, 120, 24, 150, fields)
	res, body := admin.post("/admin/courses/"+id, liveForm(d.org, d.design, venue))
	expectStatus(t, res, body, http.StatusSeeOther, "")
	res, _ = ada.startExam(id)
	ada.submitExam(res.Header.Get("Location"), map[string]string{qids[0]: "0"})
	ada.releaseResults()
	_, body = ada.get("/my-certificates")
	d.cert = certificateIDs(body)[0]
	return d
}

var venueDetail = map[string]string{"venue_on": "1", "venue_x": "105", "venue_y": "175", "venue_size": "14", "venue_width": "150", "venue_font": "sans", "venue_bold": "1"}

func TestNewCourseAndTheEditFormSetALiveCoursesVenueAndASelfPacedCourseHasNone(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAdmin()
	_, body := s.get("/admin/courses/new")
	expectAll(t, body, `name="venue"`, "Venue")

	res, body := s.post("/admin/courses", url.Values{"title": {"Go for PDRM"}, "description": {"For PDRM."}, "kind": {"live"},
		"start_date": {"2027-02-01"}, "end_date": {"2027-02-03"}, "days": {"3"}, "venue": {"  GIATMARA Kuala Lumpur "}})
	expectStatus(t, res, body, http.StatusSeeOther, "")
	live := s.onlyCourseID()
	if got := s.venueOf(live); got != "GIATMARA Kuala Lumpur" {
		t.Fatalf("New Course stored the Venue %q, want GIATMARA Kuala Lumpur", got)
	}
	_, body = s.get("/admin/courses/" + live + "/edit")
	expectAll(t, body, `name="venue"`, `value="GIATMARA Kuala Lumpur"`)

	form := liveForm("", "", "GIATMARA Johor Bahru")
	form.Set("title", "Go for PDRM")
	res, body = s.post("/admin/courses/"+live, form)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	if got := s.venueOf(live); got != "GIATMARA Johor Bahru" {
		t.Fatalf("the edit stored the Venue %q, want GIATMARA Johor Bahru", got)
	}
	form.Set("venue", "")
	s.post("/admin/courses/"+live, form)
	if got := s.venueOf(live); got != "" {
		t.Fatalf("clearing the Venue stored %q, want none", got)
	}

	// A self-paced Course has none: the field is not on its edit form and a posted Venue is ignored.
	res, body = s.post("/admin/courses", url.Values{"title": {"Go Basics"}, "description": {"Learn Go."}, "venue": {"GIATMARA Kuala Lumpur"}})
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = s.get("/admin/courses")
	var self string
	for _, m := range courseEditLink.FindAllStringSubmatch(body, -1) {
		if m[1] != live {
			self = m[1]
		}
	}
	if got := s.venueOf(self); got != "" {
		t.Fatalf("a self-paced Course stored the Venue %q, want none", got)
	}
	_, body = s.get("/admin/courses/" + self + "/edit")
	expectNone(t, body, `name="venue"`)
	s.post("/admin/courses/"+self, url.Values{"title": {"Go Basics"}, "description": {"Learn Go."}, "venue": {"GIATMARA Kuala Lumpur"}})
	if got := s.venueOf(self); got != "" {
		t.Fatalf("editing a self-paced Course stored the Venue %q, want none", got)
	}
}

func TestADuplicateCarriesTheVenueOfTheCourseItCopies(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAdmin()
	s.post("/admin/courses", url.Values{"title": {"Go for PDRM"}, "description": {"For PDRM."}, "kind": {"live"},
		"start_date": {"2027-02-01"}, "end_date": {"2027-02-03"}, "days": {"3"}, "venue": {"GIATMARA Kuala Lumpur"}})
	live := s.onlyCourseID()
	_, body := s.get("/admin/courses/" + live + "/duplicate")
	expectAll(t, body, `name="venue"`, `value="GIATMARA Kuala Lumpur"`)

	// The form posts back the Venue it was given, which the copy keeps; the Admin may change it.
	for _, venue := range []string{"GIATMARA Kuala Lumpur", "GIATMARA Ipoh"} {
		form := url.Values{"title": {"Go for PDRM again"}, "description": {"For PDRM."}, "start_date": {"2027-03-01"},
			"end_date": {"2027-03-03"}, "days": {"3"}, "venue": {venue}}
		res, body := s.post("/admin/courses/"+live+"/duplicate", form)
		expectStatus(t, res, body, http.StatusSeeOther, "")
		copyID := strings.TrimSuffix(strings.TrimPrefix(res.Header.Get("Location"), "/admin/courses/"), "/edit")
		if got := s.venueOf(copyID); got != venue {
			t.Fatalf("the copy has the Venue %q, want %q", got, venue)
		}
	}
}

func TestACoursesVenueLongerThan200CharactersIsRefusedWithTheReasonInMalayAndEnglish(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAdmin()
	for lang, want := range map[string]string{"en": "Enter the venue in 200 characters or fewer.", "ms": "Masukkan tempat dalam 200 aksara atau kurang."} {
		form := url.Values{"title": {"Go for PDRM"}, "description": {"For PDRM."}, "kind": {"live"},
			"start_date": {"2027-02-01"}, "end_date": {"2027-02-03"}, "days": {"3"}, "venue": {strings.Repeat("a", 201)}}
		res, body := s.postAsking("/admin/courses", lang, form)
		expectStatus(t, res, body, http.StatusUnprocessableEntity, want)
	}
	form := url.Values{"title": {"Go for PDRM"}, "description": {"For PDRM."}, "kind": {"live"},
		"start_date": {"2027-02-01"}, "end_date": {"2027-02-03"}, "days": {"3"}, "venue": {strings.Repeat("é", 200)}}
	res, body := s.post("/admin/courses", form) // 200 characters, however many bytes
	expectStatus(t, res, body, http.StatusSeeOther, "")
}

func TestTheVenueIsLabelledInMalayAndEnglishOnTheCourseFormAndTheDesignForm(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAdmin()
	org := s.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	for lang, want := range map[string]string{"en": "Venue", "ms": "Tempat"} {
		_, body := s.getAsking("/admin/courses/new", lang)
		expectAll(t, body, `<label for="venue">`+want)
		_, body = s.getAsking("/admin/organisations/"+org+"/edit", lang)
		expectAll(t, body, `name="venue_on"`, `>`+want+`<`)
	}
}

func TestADesignWithTheVenueOnPrintsTheCoursesVenueAtItsPlacementAndNothingWithoutOne(t *testing.T) {
	t.Parallel()
	d := venueCert(t, "GIATMARA Kuala Lumpur", venueDetail)
	pdf := d.pdf()
	expectText(t, pdf, "GIATMARA Kuala Lumpur", "Helvetica-Bold", 14, 105, 175, "0.000 0.000 0.000")
	expectText(t, pdf, "ADA", "Times-Bold", 24, 105, 120, "0.000 0.000 0.000")

	none := venueCert(t, "", venueDetail)
	if n := strings.Count(none.pdf(), " Td ("); n != 1 {
		t.Fatalf("a Certificate whose Course has no Venue prints %d texts, want only the name", n)
	}

	off := venueCert(t, "GIATMARA Kuala Lumpur", nil)
	expectNone(t, off.pdf(), "GIATMARA Kuala Lumpur")
}

func TestACertificateKeepsTheVenueItWasIssuedWithWhenTheCoursesVenueChanges(t *testing.T) {
	t.Parallel()
	d := venueCert(t, "GIATMARA Kuala Lumpur", venueDetail)
	res, body := d.admin.post("/admin/courses/"+d.course, liveForm(d.org, d.design, "GIATMARA Ipoh"))
	expectStatus(t, res, body, http.StatusSeeOther, "")
	pdf := d.pdf()
	expectText(t, pdf, "GIATMARA Kuala Lumpur", "Helvetica-Bold", 14, 105, 175, "0.000 0.000 0.000")
	expectNone(t, pdf, "GIATMARA Ipoh")
}
