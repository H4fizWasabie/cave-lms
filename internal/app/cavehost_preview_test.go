package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/config"
)

// previewCSP is the policy a Dashboard's preview is served under; the CaveHost page's preview is the same.
const previewCSP = "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; font-src data:; frame-ancestors 'self'"

// caveHostView is the address the page's Preview iframe loads.
func caveHostView(name string) string { return "/cavehost/" + name + "/view/" }

// previewSection is where the Preview's first section reads its rows, read from the preview page itself.
func previewSection(s *site, name string) string {
	s.t.Helper()
	_, body := s.get(caveHostView(name))
	m := sectionRows.FindStringSubmatch(body)
	if m == nil {
		s.t.Fatalf("the Preview has no section address: %s", body)
	}
	return caveHostView(name) + "sections/" + m[1] + ".json"
}

// changeTheme picks the Theme called theme on the Deployment called name, at phone width if phone.
func (s *site) changeTheme(name, theme string, phone bool) (*http.Response, string) {
	s.t.Helper()
	form := url.Values{"theme": {theme}}
	if phone {
		form.Set("phone", "1")
	}
	return s.post("/cavehost/"+name+"/theme", form)
}

func TestTheCaveHostPagePreviewsTheBuiltPageAtDesktopWidthUntilThePhoneToggle(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, salesSheet(t))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil)

	res, body := ada.get("/cavehost/jualan-ada")
	expectStatus(t, res, body, http.StatusOK, `class="pv-frame" src="/cavehost/jualan-ada/view/"`)
	expectAll(t, body, `class="pv-stage"`, `id="theme"`, `<option value="corporate" selected>`, `>Desktop<`, `>Phone<`)
	if strings.Contains(body, "is-phone") {
		t.Errorf("the preview is not at desktop width by default: %s", body)
	}

	res, body = ada.get("/cavehost/jualan-ada?phone")
	expectStatus(t, res, body, http.StatusOK, `class="pv-stage is-phone"`)
	expectAll(t, body, `href="/cavehost/jualan-ada?phone" aria-current="page"`, `class="pv-frame"`)

	// The iframe serves the page Cave built, in its Theme, with its chart script and its rows.
	res, page := ada.get(caveHostView("jualan-ada"))
	expectStatus(t, res, page, http.StatusOK, `"theme": "corporate"`)
	expectAll(t, page, "charts.js", `"sections/`)
	if csp := res.Header.Get("Content-Security-Policy"); csp != previewCSP {
		t.Errorf("the preview page's Content-Security-Policy is %q, want the preview's", csp)
	}
	res, script := ada.get(caveHostView("jualan-ada") + "charts.js")
	expectStatus(t, res, script, http.StatusOK, "function drawDashboard")
	res, data := ada.get(previewSection(ada, "jualan-ada"))
	expectStatus(t, res, data, http.StatusOK, `"Item": "Pen"`)
}

func TestChangingTheThemeSavesItReturnsToThePreviewAndTheLinkServesIt(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, salesSheet(t))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil)
	link := ada.caveHostLink("jualan-ada")
	if _, page := ada.second().get(link); strings.Contains(page, `"theme": "midnight"`) {
		t.Fatalf("the page is already Midnight Intelligence before the change: %s", page)
	}

	res, body := ada.changeTheme("jualan-ada", "midnight", false)
	expectRedirect(t, res, body, "/cavehost/jualan-ada")
	for _, want := range []string{`<option value="midnight" selected>`, `class="pv-stage"`} {
		if _, body := ada.get("/cavehost/jualan-ada"); !strings.Contains(body, want) {
			t.Errorf("the page after the change lacks %q: %s", want, body)
		}
	}
	if _, page := ada.get(caveHostView("jualan-ada")); !strings.Contains(page, `"theme": "midnight"`) {
		t.Errorf("the preview does not draw the new Theme: %s", page)
	}
	if _, page := ada.second().get(link); !strings.Contains(page, `"theme": "midnight"`) {
		t.Errorf("the link does not serve the new Theme: %s", page)
	}

	// The width picked is the width it returns to.
	res, body = ada.changeTheme("jualan-ada", "minimal", true)
	expectRedirect(t, res, body, "/cavehost/jualan-ada?phone")
	res, body = ada.get("/cavehost/jualan-ada?phone")
	expectStatus(t, res, body, http.StatusOK, `class="pv-stage is-phone"`)
	if !strings.Contains(body, `<option value="minimal" selected>`) {
		t.Errorf("the phone preview does not show the Theme picked: %s", body)
	}
}

func TestAThemeCaveDoesNotOfferIsRefusedAndThePageKeepsItsOwn(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, salesSheet(t))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil)
	for _, theme := range []string{"neon", "", "../corporate"} {
		if res, _ := ada.changeTheme("jualan-ada", theme, false); res.StatusCode != http.StatusBadRequest {
			t.Errorf("a Theme Cave does not offer (%q) = %d, want 400", theme, res.StatusCode)
		}
	}
	if _, page := ada.get(caveHostView("jualan-ada")); !strings.Contains(page, `"theme": "corporate"`) {
		t.Errorf("a refused Theme changed the page: %s", page)
	}
}

func TestOnlyTheOwnerReachesThePreviewOrChangesItsTheme(t *testing.T) {
	t.Parallel()
	google := newFakeGoogle(t, salesSheet(t))
	admin := newSite(t, func(c *config.Config) { c.GoogleSheetsBaseURL = google.server.URL })
	admin.loginAsNewAdmin("Abah", "admin@example.com", "correct horse battery")
	ada := admin.second()
	ada.loginAsNewLearner("Ada", "ada@example.com", "correct horse battery")
	other := admin.second()
	other.loginAsNewLearner("Bob", "bob@example.com", "correct horse battery")
	for _, email := range []string{"ada@example.com", "bob@example.com"} { // both have the CaveHost Plan
		res, body := admin.assignCaveHost(email, 30)
		expectStatus(t, res, body, http.StatusSeeOther, "")
	}
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil)
	for _, path := range []string{caveHostView("jualan-ada"), caveHostView("jualan-ada") + "data.json"} {
		if res, body := other.get(path); res.StatusCode != http.StatusNotFound {
			t.Errorf("another Learner's GET %s = %d, want 404: %s", path, res.StatusCode, body)
		}
	}
	if res, _ := other.changeTheme("jualan-ada", "midnight", false); res.StatusCode != http.StatusNotFound {
		t.Errorf("another Learner's Theme change = %d, want 404", res.StatusCode)
	}
	if _, page := ada.get(caveHostView("jualan-ada")); !strings.Contains(page, `"theme": "corporate"`) {
		t.Errorf("another Learner changed the Theme: %s", page)
	}
}
