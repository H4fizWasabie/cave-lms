package app_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// header is the part of a page above its content: the site header.
func header(t *testing.T, body string) string {
	t.Helper()
	head, _, ok := strings.Cut(body, `<main id="main">`)
	if !ok {
		t.Fatalf("page has no <main>; body:\n%s", body)
	}
	return head
}

// content is the part of a page below its header.
func content(body string) string {
	_, c, _ := strings.Cut(body, `<main id="main">`)
	return c
}

// mainOf is a page's own content: between its header and its footer.
func mainOf(body string) string {
	c, _, _ := strings.Cut(content(body), "</main>")
	return c
}

// expectFieldError fails unless the form's field with id is marked invalid and want is said once, after that field and
// before next (the field after it, or the form's button).
func expectFieldError(t *testing.T, body, id, want, next string) {
	t.Helper()
	m := mainOf(body)
	if n := strings.Count(m, want); n != 1 {
		t.Fatalf("says %q %d times, want once; body:\n%s", want, n, m)
	}
	if !regexp.MustCompile(`<(input|textarea)[^>]*\bid="` + id + `"[^>]*aria-invalid="true"`).MatchString(m) {
		t.Fatalf("field %q is not marked invalid; body:\n%s", id, m)
	}
	expectInOrder(t, m, `id="`+id+`"`, want, next)
}

// expectInOrder fails unless each of wants appears in body after the one before it.
func expectInOrder(t *testing.T, body string, wants ...string) {
	t.Helper()
	rest := body
	for _, want := range wants {
		_, after, ok := strings.Cut(rest, want)
		if !ok {
			t.Fatalf("lacks %q after the ones before it; body:\n%s", want, body)
		}
		rest = after
	}
}

var (
	mainNavOf = regexp.MustCompile(`(?s)<nav class="site-nav[^>]*>(.*?)</nav>`)
	linkText  = regexp.MustCompile(`<a [^>]*>([^<]*)</a>`)
)

// navLinks is the text of the links in the header's main navigation, in order.
func navLinks(t *testing.T, head string) []string {
	t.Helper()
	m := mainNavOf.FindStringSubmatch(head)
	if m == nil {
		t.Fatalf("header has no main navigation; header:\n%s", head)
	}
	if strings.Contains(m[1], "<details") {
		t.Errorf("the main navigation has a dropdown; navigation:\n%s", m[1])
	}
	var links []string
	for _, l := range linkText.FindAllStringSubmatch(m[1], -1) {
		links = append(links, l[1])
	}
	return links
}

func expectNavLinks(t *testing.T, s *site, path, lang string, want ...string) {
	t.Helper()
	_, body := s.getAsking(path, lang)
	if got := navLinks(t, header(t, body)); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("%s in %s: header links = %q, want %q", path, lang, got, want)
	}
}

// reader is a kind of person looking at the site, and whether the Lab and CaveHost are open to them.
type reader struct {
	name          string
	s             *site
	lab, cavehost bool
}

// readers are a Visitor, a Learner with no Plan, a Learner with only a Lab Plan, one with only CaveHost, one with both, and the Admin,
// all on one site.
func readers(t *testing.T) []reader {
	t.Helper()
	admin, ada := caveHostSite(t)
	admin.createPlan("Lab Monthly", "30", "3")
	planID := admin.onlyPlanID()
	learner := func(name, email string) *site {
		l := admin.second()
		l.loginAsNewLearner(name, email, "correct horse battery")
		return l
	}
	bea, cy, dan := learner("Bea", "bea@example.com"), learner("Cy", "cy@example.com"), learner("Dan", "dan@example.com")
	admin.assignPlan("bea@example.com", planID)
	admin.assignCaveHost("cy@example.com", 30)
	admin.assignPlan("dan@example.com", planID)
	admin.assignCaveHost("dan@example.com", 30)
	return []reader{
		{"a Visitor", admin.second(), false, false},
		{"a Learner with no Plan", ada, false, false},
		{"a Learner with a Lab Plan", bea, true, false},
		{"a Learner with CaveHost only", cy, false, true},
		{"a Learner with a Pro Plan", dan, true, true},
		{"the Admin", admin, true, true},
	}
}

// goesTo is where a link to path goes for a reader it is open to or not: the page itself, or Pricing, where it is sold.
func goesTo(open bool, path string) string {
	if open {
		return path
	}
	return "/pricing"
}

// The header has six plain links, named the same wherever the reader is and whoever they are; Teachers Portal keeps its English
// name in Malay.
func TestTheHeaderHasSixPlainLinksInMalayAndEnglish(t *testing.T) {
	t.Parallel()
	_, s := caveHostSite(t)
	for _, path := range []string{"/", "/courses", "/certificates"} {
		expectNavLinks(t, s, path, "en", "Lab", "CaveHost", "CaveText", "Courses", "Teachers Portal", "Pricing")
		expectNavLinks(t, s, path, "ms", "Lab", "CaveHost", "CaveText", "Kursus", "Teachers Portal", "Harga")
	}
	expectNavLinks(t, newSite(t), "/", "en", "Lab", "CaveHost", "CaveText", "Courses", "Teachers Portal", "Pricing")
}

// Lab and CaveHost are always in the header, wide and in the Menu; they go to their pages for those they are open to and to
// Pricing, where they are sold, for everyone else.
func TestTheLabAndCaveHostAreInTheHeaderForEveryoneAndGoWhereTheReaderCanGo(t *testing.T) {
	t.Parallel()
	for _, r := range readers(t) {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			for _, lang := range []string{"en", "ms"} {
				_, body := r.s.getAsking("/", lang)
				head := header(t, body)
				for _, l := range []struct {
					path, name string
					open       bool
				}{{"/lab", "Lab", r.lab}, {"/cavehost", "CaveHost", r.cavehost}} {
					want := `<a class="hdr-link" href="` + goesTo(l.open, l.path) + `">` + l.name + `</a>`
					if n := strings.Count(head, want); n != 2 {
						t.Errorf("%s in %s: header has %d of %s, want 2 (wide and Menu)", r.name, lang, n, want)
					}
					if !l.open {
						expectNone(t, head, `href="`+l.path+`"`)
					}
				}
			}
		})
	}
}

// The links point where their names say.
func TestTheHeaderLinksGoToTheirPages(t *testing.T) {
	t.Parallel()
	_, s := labLearner(t)
	_, body := s.getAsking("/gallery", "en")
	m := mainNavOf.FindStringSubmatch(header(t, body))
	if m == nil {
		t.Fatal("header has no main navigation")
	}
	expectInOrder(t, m[1], `href="/lab">Lab<`, `href="/cavetext">CaveText<`, `href="/courses">Courses<`, `href="/teachers">Teachers Portal<`, `href="/pricing">Pricing<`)
}

var (
	tryItFree   = regexp.MustCompile(`<a [^>]*href="/register"[^>]*>(Try it free|Cuba percuma)</a>`)
	logIn       = regexp.MustCompile(`<a [^>]*href="/login"[^>]*>(Log in|Log masuk)</a>`)
	myCoursesBn = regexp.MustCompile(`<a [^>]*href="/my-courses"[^>]*>(My courses|Kursus saya)</a>`)
	avatarMenu  = regexp.MustCompile(`(?s)<details class="hdr-drop" name="hdr">(.*?)</details>`)
	menuNav     = regexp.MustCompile(`(?s)hdr-narrow.*?<nav[^>]*>(.*?)</nav>`)
)

// A Visitor's header ends with Log in and one primary button, Try it free, which goes to Register; the Menu holds both too.
func TestAVisitorsHeaderOffersLogInAndTryItFreeToRegister(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for _, lang := range []string{"en", "ms"} {
		_, body := s.getAsking("/", lang)
		head := header(t, body)
		if n := len(tryItFree.FindAllString(head, -1)); n != 2 {
			t.Errorf("%s: header has %d Try it free buttons to Register, want 2 (wide and Menu); header:\n%s", lang, n, head)
		}
		if n := len(logIn.FindAllString(head, -1)); n != 2 {
			t.Errorf("%s: header has %d Log in links, want 2 (wide and Menu)", lang, n)
		}
		expectNone(t, head, ">Register<", ">Daftar<", `href="/my-courses"`)
	}
}

// A Learner's primary button is My courses; Try it free and Log in go, and the avatar menu holds their own pages.
func TestALearnersHeaderHasMyCoursesInPlaceOfTryItFreeAndAnAvatarMenu(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAsNewLearner("Ada", "ada@example.com", certPassword)
	_, body := s.getAsking("/", "en")
	head := header(t, body)
	expectNone(t, head, "Try it free", `href="/register"`, `href="/login"`, `href="/admin"`)
	m := avatarMenu.FindStringSubmatch(head)
	if m == nil {
		t.Fatalf("header has no avatar menu; header:\n%s", head)
	}
	expectInOrder(t, m[1], `href="/my-courses">My courses<`, `href="/my-exams">My exams<`, `href="/my-folder">My folder<`,
		`href="/my-profile">My profile<`, `href="/my-certificates">My certificates<`, `href="/my-membership">My membership<`,
		`href="/teachers">Teachers Portal<`, "Log out<")
	if n := len(myCoursesBn.FindAllString(head, -1)); n != 3 { // the button, the avatar menu and the Menu
		t.Errorf("header has %d My courses links, want 3; header:\n%s", n, head)
	}

	_, body = s.getAsking("/", "ms")
	expectInOrder(t, avatarMenu.FindStringSubmatch(header(t, body))[1], `>Kursus saya<`, `>Peperiksaan saya<`, `>Folder saya<`, `>Profil saya<`,
		`>Sijil saya<`, `>Keahlian saya<`, `>Teachers Portal<`, `>Log keluar<`)
}

// The Admin area is in the Admin's avatar menu, on any page.
func TestTheAdminAreaIsInTheAdminsAvatarMenuOnly(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAsNewAdmin("Abah", "admin@example.com", certPassword)
	_, body := s.getAsking("/courses", "en")
	expectInOrder(t, avatarMenu.FindStringSubmatch(header(t, body))[1], `href="/teachers">Teachers Portal<`, `href="/admin">Admin area<`, "Log out<")
}

// The narrow-screen Menu holds the same links as the wide header, then the account links.
func TestTheNarrowMenuHoldsTheSameLinksAndTheAccountLinks(t *testing.T) {
	t.Parallel()
	_, ada := labLearner(t)
	visitor := newSite(t)
	for _, s := range []*site{visitor, ada} {
		_, body := s.getAsking("/", "en")
		head := header(t, body)
		m := menuNav.FindStringSubmatch(head)
		if m == nil {
			t.Fatalf("header has no Menu; header:\n%s", head)
		}
		var got []string
		for _, l := range linkText.FindAllStringSubmatch(m[1], -1) {
			got = append(got, l[1])
		}
		if want := navLinks(t, head); strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("the Menu has the links %q, want %q", got, want)
		}
		_, menu, _ := strings.Cut(head, "hdr-narrow")
		if s == visitor {
			expectInOrder(t, menu, `href="/login">Log in<`, `href="/register">Try it free<`)
		} else {
			expectInOrder(t, menu, `href="/my-courses">My courses<`, `href="/my-certificates">My certificates<`, `href="/teachers">Teachers Portal<`, "Log out<")
		}
	}
}

// footerOf is the site footer of a page.
func footerOf(body string) string {
	_, foot, _ := strings.Cut(content(body), "</main>")
	return foot
}

// The footer has the logo and three columns, Learn, About and Certificates; Lab and CaveHost are always in Learn.
func TestTheFooterHasTheLearnAboutAndCertificatesColumnsForAVisitor(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	_, body := s.getAsking("/courses", "en")
	foot := footerOf(body)
	expectInOrder(t, foot, `<img src="/static/cavelms-logo-light.webp`, ">Learn<", `href="/courses">All courses<`, `href="/pricing">Lab<`, `href="/pricing">CaveHost<`,
		`href="/cavetext">CaveText<`, `href="/gallery">Gallery<`,
		">About<", `href="/about">About CAVELMS<`, `href="/#coach">Coach Adam<`, `href="/programmes">Past programmes<`, `href="/community">Community<`,
		">Certificates<", `href="/certificates">Check a certificate<`, `href="/login">Log in<`, `href="/register">Register<`)
	expectNone(t, foot, `href="/lab"`, `href="/cavehost"`, `href="/my-certificates"`, "Log out<")

	_, body = s.getAsking("/courses", "ms")
	expectInOrder(t, footerOf(body), ">Belajar<", `href="/courses">Semua kursus<`, `href="/pricing">Lab<`, `href="/pricing">CaveHost<`, ">Tentang<", `href="/about">Tentang CAVELMS<`, `href="/programmes">Program terdahulu<`,
		">Sijil<", `href="/certificates">Semak sijil<`, `href="/login">Log masuk<`, `href="/register">Daftar<`)
}

// The footer's Lab and CaveHost links are in Learn for everyone; they go to their pages for those they are open to and to Pricing for
// everyone else.
func TestTheFooterLinksTheLabAndCaveHostInLearnForEveryoneAndGoWhereTheReaderCanGo(t *testing.T) {
	t.Parallel()
	for _, r := range readers(t) {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			for _, lang := range []string{"en", "ms"} {
				_, body := r.s.getAsking("/courses", lang)
				foot := footerOf(body)
				expectInOrder(t, foot, `href="/courses"`, `href="`+goesTo(r.lab, "/lab")+`">Lab<`, `href="`+goesTo(r.cavehost, "/cavehost")+`">CaveHost<`, `href="/cavetext"`)
				if !r.lab {
					expectNone(t, foot, `href="/lab"`)
				}
				if !r.cavehost {
					expectNone(t, foot, `href="/cavehost"`)
				}
			}
		})
	}
}

func TestTheLearnerFooterHasMyCertificatesAndLogsOut(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAsNewLearner("Ada", "ada@example.com", certPassword)
	_, body := s.getAsking("/courses", "en")
	foot := footerOf(body)
	expectInOrder(t, foot, ">Certificates<", `href="/certificates">Check a certificate<`, `href="/my-certificates">My certificates<`,
		`<form method="post" action="/logout"><button>Log out</button></form>`)
	expectNone(t, foot, `href="/login"`, `href="/register"`)
}

// The header needs no Courses to draw, so a page that fails still has all of it.
func TestTheErrorPageKeepsTheWholeHeaderWhenCoursesFail(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	defer breakCourses(t, s)()
	res, body := s.get("/courses")
	expectStatus(t, res, body, http.StatusInternalServerError, "")
	if got, want := navLinks(t, header(t, body)), "Lab|CaveHost|CaveText|Courses|Teachers Portal|Pricing"; strings.Join(got, "|") != want {
		t.Errorf("header links = %q, want %q", got, want)
	}
}

// The page background is white, so the black and gold stand out.
func TestThePageBackgroundIsWhite(t *testing.T) {
	t.Parallel()
	all, _ := stylesheet(t)
	if !regexp.MustCompile(`--bg:\s*#fff(fff)?\s*;`).MatchString(all) {
		t.Error("the page background token --bg is not white")
	}
}

func TestEveryPageOpensWithALinkThatSkipsTheHeaderToTheContent(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	_, body := s.getAsking("/", "en")
	expectInOrder(t, body, "<body ", `<a class="skip" href="#main">Skip to content</a>`, `<header class="site-header">`, `<main id="main">`)
	_, body = s.getAsking("/courses", "ms")
	expectInOrder(t, body, `<a class="skip" href="#main">Langkau ke kandungan</a>`, `<main id="main">`)
}
