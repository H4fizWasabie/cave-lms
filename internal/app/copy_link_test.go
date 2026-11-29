package app_test

import (
	"strings"
	"testing"
)

// copyLink is the Copy link button for a Deployment's link, as the Folder cards show it.
func copyLink(link string) string { return `data-copy-link="` + link + `"` }

func TestTheDeployTabAndTheFolderCardCopyAnAwakeLabDeploymentsLink(t *testing.T) {
	t.Parallel()
	_, ada := labLearner(t)
	path := ada.createPage("Kewangan", versionOf(1))
	link := ada.deployAs(path, "kewangan-ada")
	ada.createPage("Draf", versionOf(1))

	_, tab := ada.get(path + "/deploy")
	expectAll(t, tab, `data-copy="dep-url"`, ">Copy link<", "forms.js")
	_, body := ada.getFolder()
	expectAll(t, cardOf(t, body, "Kewangan"), copyLink(link), ">Copy link<")
	expectAll(t, body, "forms.js")
	if strings.Contains(cardOf(t, body, "Draf"), "data-copy-link") {
		t.Errorf("a Dashboard with no Deployment has a Copy link button")
	}
}

func TestTheCaveHostPageAndTheFolderCardCopyACaveHostDeploymentsLinkWhateverTheLabPlan(t *testing.T) {
	t.Parallel()
	admin, ada := caveHostFolderSite(t)
	link := onlineSales(t, ada, "jualan-ada")

	_, page := ada.get("/cavehost/jualan-ada")
	expectAll(t, page, `data-copy="dep-url"`, ">Copy link<")
	_, body := ada.getFolder()
	expectAll(t, cardOf(t, body, "jualan-ada"), copyLink(link), ">Copy link<")
	expectAll(t, body, "forms.js")

	_, theirs := admin.get(folderAddress)
	expectAll(t, cardOf(t, theirs, "jualan-ada"), copyLink(link))
}
