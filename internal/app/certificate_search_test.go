package app_test

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// passedLiveCourse has Ada (IC 951206-08-5555) pass a 2-day Live Course and returns its ID and her Certificate's.
// Ada is logged out afterwards.
func passedLiveCourse(t *testing.T) (admin, ada *site, id, certID string) {
	t.Helper()
	admin, ada, id, qids := liveCourse(t, "2")
	res, body := ada.startExam(id)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	ada.submitExam(res.Header.Get("Location"), map[string]string{qids[0]: "0"})
	ada.releaseResults()
	_, body = ada.get("/my-certificates")
	ids := certificateIDs(body)
	if len(ids) != 1 {
		t.Fatalf("Ada has %d Certificates, want 1: %s", len(ids), body)
	}
	ada.logOut()
	return admin, ada, id, ids[0]
}

// searchAsking posts q and the holder's name, Ada, to the check page's search form, as a browser asking for lang does,
// so the IC is never in a URL.
func searchAsking(s *site, q, lang string) (*http.Response, string) {
	s.t.Helper()
	req, err := http.NewRequest(http.MethodPost, s.server.URL+"/certificates", strings.NewReader(url.Values{"q": {q}, "name": {"Ada"}}.Encode()))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept-Language", lang)
	return s.do(req)
}

// search is searchAsking in English, so it too posts the name Ada.
func search(s *site, q string) (*http.Response, string) { return searchAsking(s, q, "en") }

// searchNamed posts q with the holder's name, as the check page's two search fields do.
func searchNamed(s *site, q, name string) (*http.Response, string) {
	s.t.Helper()
	req, err := http.NewRequest(http.MethodPost, s.server.URL+"/certificates", strings.NewReader(url.Values{"q": {q}, "name": {name}}.Encode()))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return s.do(req)
}

func TestTheSearchFormPostsAndAnICInTheURLSearchesNothing(t *testing.T) {
	t.Parallel()
	_, ada, _, certID := passedLiveCourse(t)
	res, body := ada.get("/certificates")
	expectStatus(t, res, body, http.StatusOK, `<form class="verify-card" method="post" action="/certificates">`)
	res, body = ada.get("/certificates?q=951206085555")
	expectStatus(t, res, body, http.StatusOK, "Check a Certificate")
	expectNone(t, body, certID, "951206-08-****")
}

func TestAFullICFindsTheCertificateWithTheICMasked(t *testing.T) {
	t.Parallel()
	_, ada, _, certID := passedLiveCourse(t)
	for _, q := range []string{"951206-08-5555", "951206085555", " 951206 08 5555 "} {
		res, body := search(ada, q)
		expectStatus(t, res, body, http.StatusOK, "951206-08-****")
		expectAll(t, body, "Ada", "Go for Acme", "PCC Level: Foundation", `alt="PCC Foundation badge"`, "Certificate No. PCC-", "Issued ", "Status: Valid", `href="/certificates/`+certID+`"`)
		expectNone(t, content(body), "5555")
	}
}

// An IC alone lists nothing, so knowing a birth date and state is not enough to recover the rest of an IC, and a search
// without a name is not counted against the address's budget.
func TestAnICWithoutTheHoldersNameFindsNothingAndIsNotCounted(t *testing.T) {
	t.Parallel()
	_, ada, _, certID := passedLiveCourse(t)
	for range 31 {
		res, body := searchNamed(ada, "951206085555", "  ")
		expectStatus(t, res, body, http.StatusOK, "No Certificate matches.")
		expectNone(t, body, certID, "951206-08-****")
	}
	res, body := search(ada, "951206085555")
	expectStatus(t, res, body, http.StatusOK, `href="/certificates/`+certID+`"`)
}

// A name past the 200 bytes a Learner's can be lists nothing and is not counted, which also keeps long keys out of the
// limiter.
func TestANameOver200BytesFindsNothingAndIsNotCounted(t *testing.T) {
	t.Parallel()
	_, ada, _, certID := passedLiveCourse(t)
	long := strings.Repeat("a", 201)
	for range 31 {
		res, body := searchNamed(ada, "951206085555", long)
		expectStatus(t, res, body, http.StatusOK, "No Certificate matches.")
		expectNone(t, body, certID, "951206-08-****")
	}
	res, body := search(ada, "951206085555")
	expectStatus(t, res, body, http.StatusOK, `href="/certificates/`+certID+`"`)
}

func TestAnICWithAWrongNameFindsNothingAndShowsNoIC(t *testing.T) {
	t.Parallel()
	_, ada, _, certID := passedLiveCourse(t)
	for _, name := range []string{"Bob", "Ad", "Ada Lovelace"} {
		res, body := searchNamed(ada, "951206085555", name)
		expectStatus(t, res, body, http.StatusOK, "No Certificate matches.")
		expectNone(t, body, certID, "951206")
	}
}

// A Certificate No. search shows no IC, since the numbers run in order, and lists nothing unless the holder's name
// matches too, so the register can't be listed by stepping through the numbers.
func TestACertificateNoFindsThatCertificateOnlyWithTheHoldersNameAndAPartialICFindsNothing(t *testing.T) {
	t.Parallel()
	_, ada, _, certID := passedLiveCourse(t)
	_, body := ada.get("/certificates/" + certID)
	number := regexp.MustCompile(`PCC-LMS-\d{6}`).FindString(body)

	for _, q := range []string{number, strings.ToLower(number)} {
		res, body := searchNamed(ada, q, "")
		expectStatus(t, res, body, http.StatusOK, "No Certificate matches.")
		expectNone(t, body, certID, "Status: ")
		for _, name := range []string{"Bob", "Ad", "Ada Lovelace"} {
			res, body = searchNamed(ada, q, name)
			expectStatus(t, res, body, http.StatusOK, "No Certificate matches.")
			expectNone(t, body, certID, "Status: ")
		}
		for _, name := range []string{"ada", "  ADA "} { // few, as one name may be searched 10 times a day
			res, body = searchNamed(ada, q, name)
			expectStatus(t, res, body, http.StatusOK, `href="/certificates/`+certID+`"`)
			expectNone(t, body, "951206", "IC or passport No.")
		}
	}
	for _, q := range []string{"5555", "08-5555", "95120608555", "9512060855555", number[:len(number)-1]} {
		res, body := searchNamed(ada, q, "Ada")
		expectStatus(t, res, body, http.StatusOK, "No Certificate matches.")
		expectNone(t, body, certID)
	}
}

// A name with inner spaces matches however the spaces and case were typed.
func TestTheHoldersNameIsComparedIgnoringCaseAndCollapsingWhitespace(t *testing.T) {
	t.Parallel()
	_, ada, _, certID := passedLiveCourse(t)
	if _, err := ada.db.Exec(`UPDATE certificates SET learner_name = 'Ada  Binti   Lovelace'`); err != nil {
		t.Fatal(err)
	}
	_, body := ada.get("/certificates/" + certID)
	number := regexp.MustCompile(`PCC-LMS-\d{6}`).FindString(body)
	for _, name := range []string{"ada binti lovelace", " ADA   BINTI LOVELACE ", "Ada Binti\tLovelace"} {
		_, body = searchNamed(ada, number, name)
		expectAll(t, body, `href="/certificates/`+certID+`"`)
	}
	_, body = searchNamed(ada, number, "Ada Lovelace")
	expectAll(t, body, "No Certificate matches.")
}

// A printed Certificate from before PCC-LMS carries its number in the old form, which still finds it.
func TestACertificateIsStillFoundByItsNumberAsCertificatesShowedItBeforePCCLMS(t *testing.T) {
	t.Parallel()
	_, ada, _, certID := passedLiveCourse(t)
	_, body := ada.get("/certificates/" + certID)
	shown := regexp.MustCompile(`PCC-LMS-(\d\d)0001`).FindStringSubmatch(body) // Ada's is the first of this year
	if shown == nil {
		t.Fatalf("page lacks the year's first number: %s", body)
	}
	yy := shown[1]
	for _, q := range []string{"PCC-20" + yy + "-00001", "pcc 20" + yy + " 00001"} {
		res, body := searchNamed(ada, q, "Ada")
		expectStatus(t, res, body, http.StatusOK, `href="/certificates/`+certID+`"`)
	}
	res, body := searchNamed(ada, "PCC-LMS-"+yy+"00001", "Ada") // the shown number with a zero too many
	expectStatus(t, res, body, http.StatusOK, "No Certificate matches.")
}

// The search matches the IC the Certificate was issued with, not the Learner's IC now.
func TestSearchMatchesTheICTheCertificateWasIssuedWith(t *testing.T) {
	t.Parallel()
	admin, ada, id, certID := passedLiveCourse(t)
	_, body := admin.get("/admin/courses/" + id)
	correct := correctICLink.FindStringSubmatch(adminCourseRow(t, body, "ada@example.com"))[1]
	admin.post(correct, url.Values{"ic": {"951206-08-5556"}})

	_, body = search(ada, "951206085555")
	expectAll(t, body, `href="/certificates/`+certID+`"`)
	_, body = search(ada, "951206085556")
	expectAll(t, body, "No Certificate matches.")
}

func TestARevokedCertificateShowsAsRevokedInTheResults(t *testing.T) {
	t.Parallel()
	admin, ada, _, certID := passedLiveCourse(t)
	admin.post("/admin/certificates/"+certID+"/revoke", confirming)
	_, body := search(ada, "951206085555")
	expectAll(t, body, `href="/certificates/`+certID+`"`, "Status: Revoked")
}

func TestTooManySearchesFromOneAddressAreRefused(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for i := range 30 { // a new name each time, so only the address's budget is spent
		res, body := searchNamed(s, "951206085555", fmt.Sprintf("Holder %d", i))
		expectStatus(t, res, body, http.StatusOK, "No Certificate matches.")
	}
	res, body := searchNamed(s, "951206085555", "Holder 30")
	expectStatus(t, res, body, http.StatusTooManyRequests, "Too many attempts")
	res, body = searchAsking(s, "PCC-LMS-260001", "ms")
	expectStatus(t, res, body, http.StatusTooManyRequests, "Terlalu banyak cubaan")

	res, body = s.get("/certificates") // the plain check page and ID box are not searches
	expectStatus(t, res, body, http.StatusOK, "Check a Certificate")
}

// Guessing ICs under one name from many addresses stops at the per-name limit, hit or miss, without refusing another
// name.
func TestTooManySearchesForOneNameFromManyAddressesAreRefused(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for i := 1; i <= 10; i++ {
		res, body := s.postVia(fmt.Sprintf("198.51.100.%d", i), "/certificates", url.Values{"q": {"951206085555"}, "name": {"Ada"}})
		expectStatus(t, res, body, http.StatusOK, "No Certificate matches.")
	}
	res, body := s.postVia("198.51.100.11", "/certificates", url.Values{"q": {"951206085556"}, "name": {" ADA "}})
	expectStatus(t, res, body, http.StatusTooManyRequests, "Too many searches for this name today.")
	expectNone(t, body, "from your address", "15 minutes")
	res, body = s.postVia("198.51.100.11", "/certificates", url.Values{"q": {"951206085556"}, "name": {"Bob"}})
	expectStatus(t, res, body, http.StatusOK, "No Certificate matches.")
}

// A search that finds the Certificate spends the name's budget like one that does not.
func TestASearchThatFindsACertificateCountsTowardTheName(t *testing.T) {
	t.Parallel()
	_, ada, _, certID := passedLiveCourse(t)
	for i := 1; i <= 10; i++ {
		res, body := ada.postVia(fmt.Sprintf("198.51.100.%d", i), "/certificates", url.Values{"q": {"951206085555"}, "name": {"Ada"}})
		expectStatus(t, res, body, http.StatusOK, `href="/certificates/`+certID+`"`)
	}
	res, body := ada.postVia("198.51.100.11", "/certificates", url.Values{"q": {"951206085555"}, "name": {"Ada"}})
	expectStatus(t, res, body, http.StatusTooManyRequests, "Too many searches for this name today.")
	expectNone(t, body, certID)
}

// An address past its budget spends none of a name's, so it cannot hold a holder's searches back for nothing.
func TestAnAddressPastItsBudgetDoesNotSpendTheName(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for i := range 30 {
		res, body := s.postVia("198.51.100.1", "/certificates", url.Values{"q": {"951206085555"}, "name": {fmt.Sprintf("Holder %d", i)}})
		expectStatus(t, res, body, http.StatusOK, "No Certificate matches.")
	}
	for range 10 {
		res, body := s.postVia("198.51.100.1", "/certificates", url.Values{"q": {"951206085555"}, "name": {"Ada"}})
		expectStatus(t, res, body, http.StatusTooManyRequests, "Too many attempts from your address")
	}
	for i := 2; i <= 11; i++ {
		res, body := s.postVia(fmt.Sprintf("198.51.100.%d", i), "/certificates", url.Values{"q": {"951206085555"}, "name": {"Ada"}})
		expectStatus(t, res, body, http.StatusOK, "No Certificate matches.")
	}
}

func TestTheSearchIsInMalay(t *testing.T) {
	t.Parallel()
	_, ada, _, _ := passedLiveCourse(t)
	res, body := searchAsking(ada, "951206085555", "ms")
	expectStatus(t, res, body, http.StatusOK, "No. KP atau pasport 951206-08-****")
	expectAll(t, body, "Atau cari dengan No. KP atau pasport penuh", "Status: Sah", `alt="Lencana PCC Foundation"`)
	_, body = searchAsking(ada, "5555", "ms")
	expectAll(t, body, "Tiada Sijil yang sepadan.")
}
