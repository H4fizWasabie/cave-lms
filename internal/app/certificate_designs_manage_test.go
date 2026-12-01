package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// designAction posts a Design's action (default, retire, unretire, duplicate) and returns the response.
func (s *site) designAction(org, design, action string) (*http.Response, string) {
	s.t.Helper()
	return s.post("/admin/organisations/"+org+"/designs/"+design+"/"+action, nil)
}

// adaPasses has Ada pass the Live Course liveCourse made and returns her newest Certificate's ID.
func adaPasses(t *testing.T, ada *site, course string, qids []string) string {
	t.Helper()
	res, _ := ada.startExam(course)
	ada.submitExam(res.Header.Get("Location"), map[string]string{qids[0]: "0"})
	ada.releaseResults()
	ids := adaCertificates(t, ada)
	return ids[len(ids)-1]
}

func adaCertificates(t *testing.T, ada *site) []string {
	t.Helper()
	_, body := ada.get("/my-certificates")
	return certificateIDs(body)
}

// listed is the Organisation's page row of the Design called name.
func listed(t *testing.T, s *site, org, name string) string {
	t.Helper()
	_, body := s.get("/admin/organisations/" + org + "/edit")
	_, rest, found := strings.Cut(body, `<li class="design-row">`+name+" ")
	if !found {
		t.Fatalf("no row for the Design %q on the Organisation's page: %s", name, body)
	}
	row, _, _ := strings.Cut(rest, "</li>")
	return row
}

func TestAnOrganisationsPageListsEachDesignWithItsMarkersCertificateCountAndActions(t *testing.T) {
	t.Parallel()
	d := designCertificate(t, 1) // "Adam only", picked by the Course, on Ada's Certificate
	spare := d.admin.addDesign(d.org, "Spare", a4Artwork(t, 1), 105, 120, 24, 150)

	used := listed(t, d.admin, d.org, "Adam only")
	expectAll(t, used, "Certificates: 1", "Duplicate", "Retire", "Make default")
	expectNone(t, used, "Default</", "Retired</", "/edit", "/delete")

	free := listed(t, d.admin, d.org, "Spare")
	expectAll(t, free, "Certificates: 0", "/designs/"+spare+"/edit", "/designs/"+spare+"/delete", "Duplicate", "Retire", "Make default")

	d.admin.designAction(d.org, spare, "default")
	d.admin.designAction(d.org, d.design, "retire")
	expectAll(t, listed(t, d.admin, d.org, "Spare"), "Default</")
	expectAll(t, listed(t, d.admin, d.org, "Adam only"), "Retired</", "Unretire")
}

func TestAnOrganisationHasAtMostOneDefaultDesignAndMakingAnotherDefaultMovesIt(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAdmin()
	org := s.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	other := s.addOrganisation("KPM", pngOfSize(t, 11, 13))
	a := s.addDesign(org, "Alpha", a4Artwork(t, 1), 105, 120, 24, 150)
	b := s.addDesign(org, "Beta", a4Artwork(t, 1), 105, 120, 24, 150)
	k := s.addDesign(other, "Kappa", a4Artwork(t, 1), 105, 120, 24, 150)
	for _, c := range [][2]string{{org, a}, {other, k}, {org, b}} {
		res, body := s.designAction(c[0], c[1], "default")
		expectStatus(t, res, body, http.StatusSeeOther, "")
	}
	_, body := s.get("/admin/organisations/" + org + "/edit")
	if n := strings.Count(body, "Default</"); n != 1 {
		t.Fatalf("the page marks %d Designs default, want 1: %s", n, body)
	}
	expectNone(t, listed(t, s, org, "Alpha"), "Default</")
	expectAll(t, listed(t, s, org, "Beta"), "Default</")
	expectAll(t, listed(t, s, other, "Kappa"), "Default</") // another Organisation's default stays

	s.designAction(org, b, "retire") // retiring the default clears it
	_, body = s.get("/admin/organisations/" + org + "/edit")
	expectNone(t, body, "Default</")
	res, body := s.designAction(org, b, "default") // a retired Design cannot be the default
	expectStatus(t, res, body, http.StatusConflict, "retired")
	_, body = s.get("/admin/organisations/" + org + "/edit")
	expectNone(t, body, "Default</")
}

func TestACourseWithNoDesignPickedIssuesLearnerAndManualCertificatesOnItsOrganisationsDefault(t *testing.T) {
	t.Parallel()
	admin, ada, id, qids := liveCourse(t, "2")
	org := admin.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	first := admin.addDesign(org, "First", a4Artwork(t, 1), 105, 120, 24, 150)
	second := admin.addDesign(org, "Second", a4Artwork(t, 2), 60, 200, 30, 100)
	res, body := admin.pickDesign(id, org, "")
	expectStatus(t, res, body, http.StatusSeeOther, "")

	admin.designAction(org, first, "default")
	cert := adaPasses(t, ada, id, qids)
	pdf := ada.pdfBody("/certificates/" + cert + "/pdf")
	expectAll(t, pdf, imageSize(210, 297))
	expectNone(t, pdf, "PCC-LMS-")

	admin.designAction(org, second, "default") // a new default does not move the Certificate already given
	expectAll(t, ada.pdfBody("/certificates/"+cert+"/pdf"), imageSize(210, 297))
	res, body = admin.issueManual(id, "Siti Aminah, A1234567")
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = admin.get("/admin/certificates?q=Siti")
	pdf = admin.pdfBody("/certificates/" + certificateIDs(body)[0] + "/pdf")
	expectAll(t, pdf, imageSize(420, 594))
	if size, x, y := namePlacedOnPDF(t, pdf, "SITI AMINAH"); size != 30 || !within1mm(x, 60) || !within1mm(y, 200) {
		t.Fatalf("the Manual Certificate's name prints at %v pt centred on %.1f, %.1f mm, want 30 pt on 60, 200", size, x, y)
	}

	// Reissuing takes the default too.
	admin.post("/admin/certificates/"+cert+"/revoke", confirming)
	res, body = admin.post("/admin/certificates/"+cert+"/reissue", url.Values{"learner_name": {"Ada Lovelace"}})
	expectStatus(t, res, body, http.StatusSeeOther, "")
	again := adaCertificates(t, ada)
	expectAll(t, ada.pdfBody("/certificates/"+again[len(again)-1]+"/pdf"), imageSize(420, 594))

	// With the default retired the Course falls back to CAVELMS's own design.
	admin.designAction(org, second, "retire")
	res, body = admin.issueManual(id, "Hadi Ismail, B7654321")
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = admin.get("/admin/certificates?q=Hadi")
	pdf = admin.pdfBody("/certificates/" + certificateIDs(body)[0] + "/pdf")
	expectAll(t, pdf, append(builtInArtwork, "PCC-LMS-")...)
}

func TestADesignAnyCertificateOrCourseUsesRefusesDeletionWithTheReasonAndAFreeOneIsDeleted(t *testing.T) {
	t.Parallel()
	d := designCertificate(t, 1)
	free := d.admin.addDesign(d.org, "Free", a4Artwork(t, 1), 105, 120, 24, 150)
	for lang, want := range map[string]string{"en": "cannot be deleted", "ms": "tidak boleh dipadam"} {
		d.admin.switchLanguage(lang, "/")
		res, body := d.admin.get("/admin/organisations/" + d.org + "/designs/" + d.design + "/delete")
		expectStatus(t, res, body, http.StatusOK, "")
		res, body = d.admin.post("/admin/organisations/"+d.org+"/designs/"+d.design+"/delete", confirming)
		expectStatus(t, res, body, http.StatusConflict, want)
	}
	d.admin.switchLanguage("en", "/")
	expectAll(t, listed(t, d.admin, d.org, "Adam only"), "Certificates: 1")
	expectAll(t, d.pdf(), imageSize(210, 297)) // still there, and still printing

	// A Design only a Course picked has no Certificate, yet is refused too.
	res, body := d.admin.pickDesign(d.course, d.org, free)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	res, body = d.admin.post("/admin/organisations/"+d.org+"/designs/"+free+"/delete", confirming)
	expectStatus(t, res, body, http.StatusConflict, "cannot be deleted")

	// A Design nothing uses is deleted, once confirmed.
	spare := d.admin.addDesign(d.org, "Spare", a4Artwork(t, 1), 105, 120, 24, 150)
	res, body = d.admin.post("/admin/organisations/"+d.org+"/designs/"+spare+"/delete", nil)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	expectAll(t, listed(t, d.admin, d.org, "Spare"), "Certificates: 0")
	res, body = d.admin.post("/admin/organisations/"+d.org+"/designs/"+spare+"/delete", confirming)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = d.admin.get("/admin/organisations/" + d.org + "/edit")
	expectNone(t, body, "Spare")
	expectAll(t, body, "Adam only")
}

func TestDuplicatingADesignMakesAnUnlockedCopyWithTheSameArtworkAndPlacementsAndLeavesTheOriginalLocked(t *testing.T) {
	t.Parallel()
	d := designCertificate(t, 1)
	d.admin.designAction(d.org, d.design, "default")
	res, body := d.admin.designAction(d.org, d.design, "duplicate")
	expectStatus(t, res, body, http.StatusSeeOther, "")
	copyEdit := res.Header.Get("Location")
	m := designEditLink.FindStringSubmatch(copyEdit)
	if m == nil || m[1] == d.design {
		t.Fatalf("Duplicate goes to %q, want the edit page of a new Design", copyEdit)
	}
	copyID := m[1]
	_, body = d.admin.get(copyEdit)
	expectAll(t, body, `value="Adam only (copy)"`, `name="name_x"`, `value="105"`, `value="120"`, `value="24"`, `value="150"`)

	row := listed(t, d.admin, d.org, "Adam only (copy)")
	expectAll(t, row, "Certificates: 0", "/edit", "/delete")
	expectNone(t, row, "Default</", "Retired</")
	expectAll(t, listed(t, d.admin, d.org, "Adam only"), "Default</", "Certificates: 1") // the original keeps its flag and lock

	res, body = d.admin.saveDesign("/admin/organisations/"+d.org+"/designs/"+copyID, map[string]string{"name": "Edited copy", "name_on": "1", "name_bold": "1", "name_x": "105", "name_y": "60", "name_size": "20", "name_width": "100"}, nil)
	expectStatus(t, res, body, http.StatusSeeOther, "")

	// The copy prints the original's artwork; the Certificate already given is unchanged.
	res, body = d.admin.pickDesign(d.course, d.org, copyID)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	res, body = d.admin.issueManual(d.course, "Siti Aminah, A1234567")
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = d.admin.get("/admin/certificates?q=Siti")
	pdf := d.admin.pdfBody("/certificates/" + certificateIDs(body)[0] + "/pdf")
	expectAll(t, pdf, imageSize(210, 297))
	if size, x, y := namePlacedOnPDF(t, pdf, "SITI AMINAH"); size != 20 || !within1mm(x, 105) || !within1mm(y, 60) {
		t.Fatalf("the copy prints the name at %v pt centred on %.1f, %.1f mm, want 20 pt on 105, 60", size, x, y)
	}
	if size, x, y := namePlacedOnPDF(t, d.pdf(), "ADA"); size != 24 || !within1mm(x, 105) || !within1mm(y, 120) {
		t.Fatalf("the original's Certificate prints at %v pt on %.1f, %.1f mm after Duplicate, want 24 pt on 105, 120", size, x, y)
	}
}

func TestARetiredDesignIsNotOfferedByTheCourseFormButItsCertificatesAndItsCourseKeepPrintingWithIt(t *testing.T) {
	t.Parallel()
	d := designCertificate(t, 1)
	other := d.admin.addDesign(d.org, "Other", a4Artwork(t, 2), 60, 200, 30, 100)
	res, body := d.admin.designAction(d.org, d.design, "retire")
	expectStatus(t, res, body, http.StatusSeeOther, "")

	_, body = d.admin.get("/admin/courses/" + d.course + "/edit")
	expectAll(t, body, `<option value="`+d.design+`" selected>Adam only`, `<option value="`+other+`">Other`) // the Course that picked it still shows it
	expectAll(t, d.pdf(), imageSize(210, 297))

	res, body = d.admin.issueManual(d.course, "Siti Aminah, A1234567") // a Course that picked it keeps issuing with it
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = d.admin.get("/admin/certificates?q=Siti")
	expectAll(t, d.admin.pdfBody("/certificates/"+certificateIDs(body)[0]+"/pdf"), imageSize(210, 297))

	res, body = d.admin.pickDesign(d.course, d.org, other) // once another is picked, the retired one is gone from the form
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = d.admin.get("/admin/courses/" + d.course + "/edit")
	expectNone(t, body, "Adam only")
	expectAll(t, d.pdf(), imageSize(210, 297)) // the Certificate keeps it

	d.admin.designAction(d.org, d.design, "unretire")
	_, body = d.admin.get("/admin/courses/" + d.course + "/edit")
	expectAll(t, body, `<option value="`+d.design+`">Adam only`)
}

func TestACertificateKeepsItsDesignWhenTheDesignIsDuplicatedRetiredOrReplacedAsTheDefault(t *testing.T) {
	t.Parallel()
	admin, ada, id, qids := liveCourse(t, "2")
	org := admin.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	first := admin.addDesign(org, "First", a4Artwork(t, 1), 105, 120, 24, 150)
	second := admin.addDesign(org, "Second", a4Artwork(t, 2), 105, 120, 24, 150)
	admin.pickDesign(id, org, "")
	admin.designAction(org, first, "default")
	cert := adaPasses(t, ada, id, qids)
	for _, step := range []func(){
		func() { admin.designAction(org, first, "duplicate") },
		func() { admin.designAction(org, second, "default") },
		func() { admin.designAction(org, first, "retire") },
		func() { admin.designAction(org, first, "unretire") },
	} {
		step()
		expectAll(t, ada.pdfBody("/certificates/"+cert+"/pdf"), imageSize(210, 297))
	}
}

func TestAnotherOrganisationsDesignIsNotFoundForEveryDesignAction(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAdmin()
	mine := s.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	theirs := s.addOrganisation("KPM", pngOfSize(t, 11, 13))
	foreign := s.addDesign(theirs, "Kpm look", a4Artwork(t, 1), 105, 120, 24, 150)
	for _, action := range []string{"default", "retire", "unretire", "duplicate"} {
		res, body := s.designAction(mine, foreign, action)
		expectStatus(t, res, body, http.StatusNotFound, "")
	}
	res, body := s.get("/admin/organisations/" + mine + "/designs/" + foreign + "/delete")
	expectStatus(t, res, body, http.StatusNotFound, "")
	res, body = s.post("/admin/organisations/"+mine+"/designs/"+foreign+"/delete", confirming)
	expectStatus(t, res, body, http.StatusNotFound, "")
	row := listed(t, s, theirs, "Kpm look")
	expectNone(t, row, "Default</", "Retired</")
	expectAll(t, row, "Certificates: 0")
	_, body = s.get("/admin/organisations/" + mine + "/edit")
	expectNone(t, body, "Kpm look", "copy")
}

func TestOnlyTheAdminRunsDesignActions(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAdmin()
	org := s.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	design := s.addDesign(org, "Adam only", a4Artwork(t, 1), 105, 120, 24, 150)
	s.logOut()
	s.loginAsNewLearner("Ada", "ada@example.com", certPassword)
	for _, action := range []string{"default", "retire", "unretire", "duplicate", "delete"} {
		res, body := s.post("/admin/organisations/"+org+"/designs/"+design+"/"+action, confirming)
		expectStatus(t, res, body, http.StatusForbidden, "")
	}
}

func TestTheDesignActionsAreInMalayAndEnglish(t *testing.T) {
	t.Parallel()
	s := adminIn(t, "ms")
	org := s.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	design := s.addDesign(org, "Adam sahaja", a4Artwork(t, 1), 105, 120, 24, 150)
	s.designAction(org, design, "default")
	_, body := s.get("/admin/organisations/" + org + "/edit")
	expectLanguage(t, body, "ms", "Lalai</")
	expectAll(t, body, "Sijil: 0", "Duplikasi", "Bersarakan", "Padam")
	s.designAction(org, design, "retire")
	_, body = s.get("/admin/organisations/" + org + "/edit")
	expectAll(t, body, "Bersara</", "Buka semula")
	expectNone(t, body, "Jadikan lalai") // a retired Design cannot be made the default
	res, body := s.designAction(org, design, "default")
	expectStatus(t, res, body, http.StatusConflict, "bersara")
	s.switchLanguage("en", "/")
	_, body = s.get("/admin/organisations/" + org + "/edit")
	expectAll(t, body, "Retired</", "Unretire", "Certificates: 0")
	expectNone(t, body, "Make default")
}
