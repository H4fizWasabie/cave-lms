package app_test

import (
	"net/http"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/text"
)

func TestMyMembershipIsInTheAvatarMenuAndSendsAVisitorToLogIn(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	_, body := s.getAsking("/", "en")
	expectNone(t, header(t, body), `href="/my-membership"`)
	s.loginAsNewLearner("Ada", "ada@example.com", "correct horse battery")
	_, body = s.getAsking("/", "en")
	expectInOrder(t, header(t, body), `<div class="hdr-panel">`, `<a href="/my-profile">My profile</a>`, `<a href="/my-membership">My membership</a>`)
	_, body = s.getAsking("/", "ms")
	expectInOrder(t, header(t, body), `<div class="hdr-panel">`, `<a href="/my-membership">Keahlian saya</a>`)
	s.logOut()

	res, body := s.get("/my-membership")
	expectStatus(t, res, body, http.StatusSeeOther, "")
	if loc := res.Header.Get("Location"); loc != "/login?next=%2Fmy-membership" {
		t.Fatalf("Visitor My membership redirected to %q, want /login?next=%%2Fmy-membership", loc)
	}
}

func TestMyMembershipWithNoPlanSaysSoAndLinksToThePlans(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAsNewLearner("Ada", "ada@example.com", "correct horse battery")

	_, body := s.getAsking("/my-membership", "en")
	main := content(body)
	expectInOrder(t, main, "My membership", "Plan", "No Plan", `href="/pricing"`, "CaveText Pro", "Free", "Snippet cap")
	_, body = s.getAsking("/my-membership", "ms")
	expectInOrder(t, content(body), "Keahlian saya", "Pelan", "Tiada Pelan", `href="/pricing"`, "CaveText Pro", "Percuma", "Had Snippet")
}

// 20:00 UTC is already the next day in Malaysia, so the test fails whatever the time of day if the date is read in UTC.
func TestMyMembershipShowsThePlansEndInMalaysiaTime(t *testing.T) {
	t.Parallel()
	s, id := adminWithPlanAndLearner(t)
	ada := s.second()
	ada.login("ada@example.com", "correct horse battery")
	s.assignPlan("ada@example.com", id)
	ends := lateInTheUTCDay(10)
	if _, err := s.db.Exec(`UPDATE plan_periods SET ends_at = $1`, ends); err != nil {
		t.Fatal(err)
	}
	_, body := ada.getAsking("/my-membership", "en")
	expectInOrder(t, content(body), "Lab Plan", "Until "+ends.In(malaysiaTime).Format("2 January 2006"))
}

func TestCaveTextProEndsInMalaysiaTimeOnMyMembershipAndTheCaveTextPage(t *testing.T) {
	t.Parallel()
	s := caveTextAdminSite(t)
	ada, _ := s.newCaveTextLearner("Ada", "ada@example.com")
	s.givePro("ada@example.com")
	ends := lateInTheUTCDay(100)
	if _, err := s.db.Exec(`UPDATE cavetext_pro_periods SET ends_at = $1`, ends); err != nil {
		t.Fatal(err)
	}
	day := ends.In(malaysiaTime).Format("2 January 2006")
	_, body := ada.getAsking("/my-membership", "en")
	expectInOrder(t, content(body), "CaveText Pro", "Until "+day)
	_, body = ada.getAsking("/cavetext", "en")
	expectAll(t, body, "CaveText Pro until "+day)
}

func TestMyMembershipShowsTheActivePlanUntilTheLastQueuedPeriodEnds(t *testing.T) {
	t.Parallel()
	s, id := adminWithPlanAndLearner(t)
	ada := s.second()
	ada.login("ada@example.com", "correct horse battery")

	s.assignPlan("ada@example.com", id)
	ends := s.periodsOf("ada@example.com")[0].ends
	_, body := ada.getAsking("/my-membership", "en")
	expectInOrder(t, content(body), "Lab Plan", "Until "+text.Date("en", ends))
	expectNone(t, content(body), "No Plan", "Lab Monthly") // the Admin's name for the Plan stays in admin

	s.assignPlan("ada@example.com", id)
	last := s.periodsOf("ada@example.com")[1].ends
	_, body = ada.getAsking("/my-membership", "en")
	expectInOrder(t, content(body), "Lab Plan", "Until "+text.Date("en", last))
	_, body = ada.getAsking("/my-membership", "ms")
	expectInOrder(t, content(body), "Pelan Lab", "Hingga "+text.Date("ms", last))
}

func TestMyMembershipShowsCaveTextProAndTheSnippetCapButNoPlanFromCaveTextProAlone(t *testing.T) {
	t.Parallel()
	s := caveTextAdminSite(t)
	ada, token := s.newCaveTextLearner("Ada", "ada@example.com")

	_, body := ada.getAsking("/my-membership", "en")
	expectInOrder(t, content(body), "CaveText Pro", "Free", "Snippet cap", "10 Snippets")

	s.givePro("ada@example.com")
	until := expectProForAYear(t, ada, token)
	_, body = ada.getAsking("/my-membership", "en")
	expectInOrder(t, content(body), "No Plan", `href="/pricing"`, "CaveText Pro", "Until "+text.Date("en", until.In(malaysiaTime)), "Snippet cap", "2,000 Snippets")
	_, body = ada.getAsking("/my-membership", "ms")
	expectInOrder(t, content(body), "CaveText Pro", "Hingga "+text.Date("ms", until.In(malaysiaTime)), "Had Snippet", "2,000 Snippet")
}

// The page's own CaveText field (has a CaveText account) once shadowed the layout's CaveText (on the CaveText site), so a
// Learner with a CaveText account saw My membership on CAVELMS in the CaveText site's layout, its stylesheet missing.
func TestMyMembershipOfALearnerWithACaveTextAccountKeepsTheCAVELMSLayout(t *testing.T) {
	t.Parallel()
	s := caveTextAdminSite(t)
	ada, _ := s.newCaveTextLearner("Ada", "ada@example.com")
	_, body := ada.getAsking("/my-membership", "en")
	expectAll(t, body, "cavelms.css", "10 Snippets")
	expectNone(t, body, `href="/style.css"`)
}
