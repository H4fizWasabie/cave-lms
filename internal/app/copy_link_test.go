package app_test

import (
	"strings"
	"testing"
)

// copyLink is the Copy link button for a Deployment's link, as the Folder cards show it.
func copyLink(link string) string { return `data-copy-link="` + link + `"` }

// loadsFormsOnce fails unless the page loads forms.js, which its Copy buttons need, exactly once: twice would bind its
// handlers twice.
func loadsFormsOnce(t *testing.T, page string) {
	t.Helper()
	if n := strings.Count(page, "forms.js"); n != 1 {
		t.Errorf("page loads forms.js %d times, want 1", n)
	}
}

func TestTheDeployTabAndTheFolderCardCopyAnAwakeLabDeploymentsLink(t *testing.T) {
	t.Parallel()
	_, ada := labLearner(t)
	path := ada.createPage("Kewangan", versionOf(1))
	link := ada.deployAs(path, "kewangan-ada")
	ada.createPage("Draf", versionOf(1))

	_, tab := ada.get(path + "/deploy")
	expectAll(t, tab, `data-copy="dep-url"`, ">Copy link<")
	expectAll(t, tab, `<body data-copied="Copied">`)
	loadsFormsOnce(t, tab)
	_, body := ada.getFolder()
	expectAll(t, cardOf(t, body, "Kewangan"), copyLink(link), ">Copy link<")
	loadsFormsOnce(t, body)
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
	loadsFormsOnce(t, body)

	_, theirs := admin.get(folderAddress)
	expectAll(t, cardOf(t, theirs, "jualan-ada"), copyLink(link))
}
