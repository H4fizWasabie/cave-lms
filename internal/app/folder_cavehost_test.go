package app_test

import (
	"strings"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/config"
)

// caveHostFolderSite is the Admin and Ada, who has a CaveHost Plan and no Lab Plan, on a site with a fake Google.
func caveHostFolderSite(t *testing.T) (admin, ada *site) {
	t.Helper()
	google := newFakeGoogle(t, salesSheet(t))
	admin = newSite(t, func(c *config.Config) { c.GoogleSheetsBaseURL = google.server.URL })
	admin.loginAsNewAdmin("Abah", "admin@example.com", "correct horse battery")
	ada = admin.second()
	ada.loginAsNewLearner("Ada", "ada@example.com", "correct horse battery")
	admin.assignCaveHost("ada@example.com", 30)
	return admin, ada
}

func TestTheFolderListsACaveHostDeploymentWithItsPageAndManageLinkWhateverTheLabPlan(t *testing.T) {
	t.Parallel()
	_, ada := caveHostFolderSite(t)
	link := onlineSales(t, ada, "jualan-ada")

	_, body := ada.getFolder()
	card := cardOf(t, body, "jualan-ada")
	expectAll(t, card, `<a class="folder-live" href="`+link+`" target="_blank" rel="noopener"`, ">Open<", "Corporate Executive", `href="/cavehost/jualan-ada"`, ">Manage<")
	expectAll(t, body, `id="cavehost"`, "<h2>CaveHost</h2>")
	expectAll(t, body, "your CaveHost Deployments")
	if strings.Contains(body, "<h2>Workbooks</h2>") {
		t.Errorf("a Learner with no Lab Plan has a Workbooks part: %s", body)
	}
	_, body = ada.getFolderAsking("ms")
	expectAll(t, cardOf(t, body, "jualan-ada"), ">Buka<", "Corporate Executive", ">Urus<")
}

func TestACaveHostCardNotBuiltYetSaysSoAndAsleepOnesHaveNoOpenLink(t *testing.T) {
	t.Parallel()
	admin, ada := caveHostFolderSite(t)
	ada.linkSheet(sheetLink, "draf-ada") // its sheet is not confirmed
	onlineSales(t, ada, "jualan-ada")

	_, body := ada.getFolder()
	draft := cardOf(t, body, "draf-ada")
	expectAll(t, draft, "Not built yet", `href="/cavehost/draf-ada"`)
	if strings.Contains(draft, "folder-live") || strings.Contains(draft, "Corporate Executive") {
		t.Errorf("a Deployment not built yet shows a Theme: %s", draft)
	}
	_, body = ada.getFolderAsking("ms")
	expectAll(t, cardOf(t, body, "draf-ada"), "Belum dibina")
	_, body = ada.getFolder()
	if first, second := strings.Index(body, "jualan-ada"), strings.Index(body, "draf-ada"); first > second {
		t.Errorf("the Deployment made last is not first: %s", body)
	}

	admin.ageAllCaveHostPeriods(31) // the CaveHost Plan has ended, so the Deployments are asleep
	_, body = ada.getFolder()
	asleep := cardOf(t, body, "jualan-ada")
	expectAll(t, asleep, "Asleep", "Corporate Executive")
	if strings.Contains(asleep, "folder-live") {
		t.Errorf("an asleep Deployment has an Open link: %s", asleep)
	}
}

func TestTheFolderHasNoCaveHostPartWithoutCaveHostDeploymentsOrForAnotherLearnersOnes(t *testing.T) {
	t.Parallel()
	admin, ada := caveHostFolderSite(t)
	bea := admin.second()
	bea.loginAsNewLearner("Bea", "bea@example.com", "correct horse battery")
	_, body := ada.getFolder()
	if strings.Contains(body, `id="cavehost"`) {
		t.Errorf("a Folder without CaveHost Deployments has the part: %s", body)
	}

	onlineSales(t, ada, "jualan-ada")
	_, body = bea.getFolder()
	if strings.Contains(body, `id="cavehost"`) || strings.Contains(body, "jualan-ada") {
		t.Errorf("another Learner's Folder shows Ada's CaveHost Deployment: %s", body)
	}
}

func TestTheAdminReadsALearnersCaveHostDeploymentsButHasNoManageLink(t *testing.T) {
	t.Parallel()
	admin, ada := caveHostFolderSite(t)
	link := onlineSales(t, ada, "jualan-ada")

	_, body := admin.get("/my-folder/ada-example-com")
	card := cardOf(t, body, "jualan-ada")
	expectAll(t, card, `href="`+link+`"`, "Corporate Executive")
	if strings.Contains(card, "/cavehost/jualan-ada") || strings.Contains(card, "Manage") {
		t.Errorf("the Admin has a Manage link in Ada's Folder: %s", card)
	}
}

func TestTheFolderRailLinksToTheCaveHostPartWithItsCount(t *testing.T) {
	t.Parallel()
	google := newFakeGoogle(t, salesSheet(t))
	admin, ada := labLearner(t, func(c *config.Config) { c.GoogleSheetsBaseURL = google.server.URL })
	admin.assignCaveHost("ada@example.com", 30)
	onlineSales(t, ada, "jualan-ada")
	onlineSales(t, ada, "jualan-bob")

	_, body := ada.getFolder()
	expectAll(t, body, `<a href="#cavehost">CaveHost <span class="folder-count num">2</span></a>`)
}
