package app_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// portalSide is the portal's sidebar, the part of the page a Teacher must not see while the redesign is an Admin preview (#665).
var portalSide = regexp.MustCompile(`(?s)<aside class="portal-side".*?</aside>`)

// sideLinks reads the sidebar's links as "label|href", in order, with "|current" after the one marked as the current page.
func sideLinks(t *testing.T, body string) []string {
	t.Helper()
	side := portalSide.FindString(body)
	if side == "" {
		t.Fatalf("page has no portal sidebar; body:\n%s", body)
	}
	var links []string
	for _, m := range regexp.MustCompile(`(?s)<a ([^>]*)>(.*?)</a>`).FindAllStringSubmatch(side, -1) {
		href := regexp.MustCompile(`href="([^"]*)"`).FindStringSubmatch(m[1])[1]
		label := strings.TrimSpace(regexp.MustCompile(`(?s)<[^>]*>`).ReplaceAllString(m[2], ""))
		current := ""
		if strings.Contains(m[1], `aria-current="page"`) {
			current = "|current"
		}
		links = append(links, label+"|"+href+current)
	}
	return links
}

func expectLinks(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("sidebar links:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestTheAdminSeesTheNewPortalSidebarWithRPHCurrent(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	_, body := s.getAsking("/teachers", "en")
	expectLinks(t, sideLinks(t, body),
		"RPH|/teachers|current", "My schedule|/teachers/schedule", "OPR|/teachers/opr", "Your DSKPs|/teachers#dskps",
		"Teacher profile|/teachers/profile", "My membership|/my-membership", "CAVELMS|/")
	// The phone's Menu lists the same links, and the header keeps no section links of its own.
	expectAll(t, body, `<details class="portal-menu">`)
	expectNone(t, body, `class="hdr-link"`)
	expectAll(t, body, `class="brand"`, `class="lang-switch"`, `action="/logout"`)

	_, body = s.getAsking("/teachers/opr", "en")
	expectLinks(t, sideLinks(t, body),
		"RPH|/teachers", "My schedule|/teachers/schedule", "OPR|/teachers/opr|current", "Your DSKPs|/teachers#dskps",
		"Teacher profile|/teachers/profile", "My membership|/my-membership", "CAVELMS|/")
	_, body = s.getAsking("/teachers/profile", "en")
	expectAll(t, portalSide.FindString(body), `href="/teachers/profile" aria-current="page"`)
}

func TestATeacherKeepsTodaysPortalHeaderAndGetsNoSidebar(t *testing.T) {
	t.Parallel()
	admin := newDSKPAdmin(t)
	trial := admin.second()
	trial.loginAsNewLearner("Ada", "ada@example.com", teachersPassword)
	trial.saveTeacherProfile("Sains", "Y4")
	pro := admin.second()
	pro.loginAsNewLearner("Bob", "bob@example.com", teachersPassword)
	pro.saveTeacherProfile("Sains", "Y4")
	admin.giveTeacherPro("bob@example.com", "month")

	for name, teacher := range map[string]*site{"trial": trial, "pro": pro} {
		_, body := teacher.getAsking("/teachers", "en")
		expectAll(t, body, `class="hdr-link" href="/teachers" aria-current="page">RPH prompt`, `href="/teachers/opr"`, `href="/my-membership"`)
		expectNone(t, body, `class="portal-side"`, `class="portal-menu"`)
		if t.Failed() {
			t.Fatalf("%s Teacher's portal changed", name)
		}
	}
	_, body := admin.second().getAsking("/teachers", "en") // a Visitor
	expectNone(t, body, `class="portal-side"`, `class="portal-menu"`)
}

func TestTheAdminSeesTheSchedulePlaceholderAndATeacherGets404(t *testing.T) {
	t.Parallel()
	admin := newDSKPAdmin(t)
	res, body := admin.getAsking("/teachers/schedule", "en")
	expectStatus(t, res, body, http.StatusOK, "My schedule")
	expectAll(t, body, "coming soon")
	expectAll(t, portalSide.FindString(body), `href="/teachers/schedule" aria-current="page"`)
	expectNone(t, portalSide.FindString(body), `href="/teachers" aria-current="page"`)

	teacher := admin.second()
	teacher.loginAsNewLearner("Ada", "ada@example.com", teachersPassword)
	teacher.saveTeacherProfile("Sains", "Y4")
	res, body = teacher.get("/teachers/schedule")
	expectStatus(t, res, body, http.StatusNotFound, "")
	res, body = admin.second().get("/teachers/schedule") // a Visitor is sent to log in, as on every portal page
	if res.StatusCode == http.StatusOK {
		t.Fatalf("a Visitor sees the schedule: %s", body)
	}
}

func TestThePortalSidebarIsInMalayWhenTheLanguageIsMalay(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	_, body := s.getAsking("/teachers", "ms")
	expectLinks(t, sideLinks(t, body),
		"RPH|/teachers|current", "Jadual saya|/teachers/schedule", "OPR|/teachers/opr", "DSKP anda|/teachers#dskps",
		"Profil guru|/teachers/profile", "Keahlian saya|/my-membership", "CAVELMS|/")
	_, body = s.getAsking("/teachers/schedule", "ms")
	expectAll(t, body, "tidak lama lagi")
}
