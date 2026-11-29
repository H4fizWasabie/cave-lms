package app_test

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/testutil"
)

// deploymentCSP is the policy a built Deployment page is served under.
const deploymentCSP = "sandbox allow-scripts; default-src 'none'; script-src 'self' " + pagesOrigin + " 'unsafe-inline'; " +
	"style-src 'unsafe-inline'; img-src data:; font-src data:; connect-src 'self' " + pagesOrigin + "; frame-ancestors 'none'"

func TestAConfirmedSheetIsBuiltIntoACorporateExecutivePageAtTheLinkWithItsChartScriptAndRows(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, salesSheet(t))
	ada.linkSheet(sheetLink, "jualan-ada")
	visitor := ada.second()
	ada.confirmSheet("jualan-ada", nil)
	link := ada.caveHostLink("jualan-ada")

	res, page := visitor.get(link)
	expectStatus(t, res, page, http.StatusOK, `"theme": "corporate"`)
	expectAll(t, page, `charts.js`, `data.json`, `"Qty"`)
	if csp := res.Header.Get("Content-Security-Policy"); csp != deploymentCSP {
		t.Errorf("the built page's Content-Security-Policy is %q, want the Deployment's", csp)
	}
	res, script := visitor.get(link + "charts.js")
	expectStatus(t, res, script, http.StatusOK, "function drawDashboard")
	if got := visitor.dataRowsOf(link); len(got) != 3 || got[0]["Item"] != "Pen" {
		t.Errorf("data.json = %v, want the sheet's rows", got)
	}
}

func TestAnUploadedPageIsNoLongerServedAndAnExistingDeploymentWithNoBlocksIsBuiltOnFirstNeed(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, salesSheet(t))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil)
	const uploaded = `<!doctype html><title>Mine</title>`
	ada.putPageOnline("jualan-ada", uploaded)
	link := ada.caveHostLink("jualan-ada")
	// A Deployment from before this change has no stored blocks.
	if _, err := ada.db.Exec(`UPDATE cavehost_deployments SET config = NULL`); err != nil {
		t.Fatal(err)
	}

	res, page := ada.second().get(link)
	expectStatus(t, res, page, http.StatusOK, `"theme": "corporate"`)
	if strings.Contains(page, "<title>Mine</title>") {
		t.Errorf("the uploaded page is still served: %s", page)
	}
	var stored bool
	if err := ada.db.QueryRow(`SELECT config IS NOT NULL FROM cavehost_deployments`).Scan(&stored); err != nil || !stored {
		t.Errorf("the blocks built on first need were not stored (%v, %v)", stored, err)
	}
}

func TestAnUnconfirmedOrTakenDownDeploymentShowsNoBuiltPage(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, salesSheet(t))
	ada.linkSheet(sheetLink, "jualan-ada")
	var linkKey string
	if err := ada.db.QueryRow(`SELECT link_key FROM deployments`).Scan(&linkKey); err != nil {
		t.Fatal(err)
	}
	link := pagesOrigin + "/ada-example-com/jualan-ada-" + linkKey + "/"
	visitor := ada.second()
	if res, _ := visitor.get(link); res.StatusCode != http.StatusNotFound {
		t.Errorf("GET the link before the sheet is confirmed = %d, want 404", res.StatusCode)
	}
	ada.confirmSheet("jualan-ada", nil)
	if _, err := ada.db.Exec(`UPDATE deployments SET taken_down_at = now()`); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"", "charts.js", "data.json"} {
		res, body := visitor.get(link + file)
		expectStatus(t, res, body, http.StatusOK, "")
		if strings.Contains(body, "function drawDashboard") || strings.Contains(body, `"Qty"`) {
			t.Errorf("a taken-down Deployment serves %q: %s", file, body)
		}
	}
}

func TestASyncUpdatesTheRowsAndKeepsTheBlocksAndResetColumnsRebuildsThem(t *testing.T) {
	t.Parallel()
	ada, google := caveHostLearner(t, salesSheet(t))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil)
	link := ada.caveHostLink("jualan-ada")
	visitor := ada.second()
	// Stand-in for blocks the Learner has kept: a label the builder would never write.
	if _, err := ada.db.Exec(`UPDATE cavehost_deployments SET config = jsonb_set(config, '{blocks,0,label}', '"Kept label"')`); err != nil {
		t.Fatal(err)
	}

	google.swap(testutil.Workbook(t, testutil.Sheet{Name: "Sales", Rows: [][]any{{"Item", "Qty"}, {"Pen", 4}}}))
	ada.syncNow("jualan-ada")
	if _, page := visitor.get(link); !strings.Contains(page, "Kept label") {
		t.Errorf("a Sync dropped the blocks: %s", page)
	}
	if got := visitor.dataRowsOf(link); !reflect.DeepEqual(got, []map[string]any{{"Item": "Pen", "Qty": 4.0, "Part date": partDate()}}) {
		t.Errorf("data.json after the Sync = %v", got)
	}

	ada.resetColumns("jualan-ada", "Sales")
	if _, page := visitor.get(link); !strings.Contains(page, "Kept label") {
		t.Errorf("Reset columns alone rebuilt the page")
	}
	ada.confirmSheet("jualan-ada", nil)
	if _, page := visitor.get(link); strings.Contains(page, "Kept label") || !strings.Contains(page, `"blocks"`) {
		t.Errorf("a confirmed Clean-up after Reset columns kept the old blocks: %s", page)
	}
}
