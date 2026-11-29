package app_test

import (
	"html"
	"net/http"
	"net/url"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/testutil"
)

// threeSheets is a Spreadsheet of three sheets: Sales, Staff (with salaries) and Cost Q1.
func threeSheets(t *testing.T) []byte {
	return testutil.Workbook(t,
		testutil.Sheet{Name: "Sales", Rows: [][]any{{"Item", "Qty"}, {"Pen", 3}, {"Ink", 5}}},
		testutil.Sheet{Name: "Staff", Rows: [][]any{{"Name", "Salary"}, {"Ali", 3000}}},
		testutil.Sheet{Name: "Cost Q1", Rows: [][]any{{"Item", "Cost"}, {"Pen", 1.5}}},
	)
}

// pickSheet picks the sheet called sheet of the Deployment called name to build the page from.
func (s *site) pickSheet(name, sheet string) {
	s.t.Helper()
	res, body := s.post("/cavehost/"+name+"/pick", url.Values{"sheet": {sheet}})
	expectRedirect(s.t, res, body, "/cavehost/"+name)
}

// xlsxFiles lists the fetched Spreadsheets the Disk store holds.
func xlsxFiles(s *site) []string {
	files, _ := filepath.Glob(filepath.Join(s.storageDir, "cavehost-xlsx-*"))
	return files
}

func TestASheetPickedAfterTheFirstConfirmFetchesTheSpreadsheetOnceUntilItIsConfirmedOrAnotherIsPicked(t *testing.T) {
	t.Parallel()
	ada, google := caveHostLearner(t, threeSheets(t))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil)
	if files := xlsxFiles(ada); len(files) != 0 {
		t.Fatalf("the store keeps the fetched Spreadsheet %v with nothing waiting to be confirmed", files)
	}
	asked := len(google.requests())

	// Every view of the preview, and the confirm itself, read the file kept after the first fetch.
	ada.pickSheet("jualan-ada", "Staff")
	for range 3 {
		res, body := ada.get("/cavehost/jualan-ada")
		expectStatus(t, res, body, http.StatusOK, "Check Staff before your page reads it")
	}
	if got := len(google.requests()) - asked; got != 1 {
		t.Fatalf("Google was asked %d times for three views of a picked sheet, want 1", got)
	}
	if files := xlsxFiles(ada); len(files) != 1 {
		t.Fatalf("the store holds %v while a sheet waits, want the fetched Spreadsheet", files)
	}
	ada.confirmSheet("jualan-ada", nil)
	if got := len(google.requests()) - asked; got != 1 {
		t.Errorf("confirming asked Google again: %d requests since picking, want 1", got)
	}
	if files := xlsxFiles(ada); len(files) != 0 {
		t.Errorf("the store holds %v once the sheet is confirmed, want the fetched Spreadsheet gone", files)
	}

	// Picking away from a sheet that waits drops the file too, and picking a sheet that waits again fetches afresh.
	ada.pickSheet("jualan-ada", "Cost Q1")
	ada.get("/cavehost/jualan-ada")
	if got := len(google.requests()) - asked; got != 2 {
		t.Errorf("Google was asked %d times after picking a third sheet, want 2 in all", got)
	}
	ada.pickSheet("jualan-ada", "Sales") // confirmed: nothing waits
	if files := xlsxFiles(ada); len(files) != 0 {
		t.Errorf("the store holds %v after the waiting sheet was picked away from, want the fetched Spreadsheet gone", files)
	}
}

func TestEverySheetIsListedByNameAndOnlyTheFirstIsPickedWithBuildFromThisSheetOnTheOthers(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, threeSheets(t))
	res, body := ada.linkSheet(sheetLink, "jualan-ada")
	expectRedirect(t, res, body, "/cavehost/jualan-ada")

	for lang, button := range map[string]string{"en": ">Build from this sheet<", "ms": ">Bina daripada helaian ini<"} {
		_, body = ada.getAsking("/cavehost/jualan-ada", lang)
		for _, want := range []string{"Sales", "Staff", "Cost Q1"} {
			if !strings.Contains(body, want) {
				t.Errorf("the page (%s) does not list the sheet %q: %s", lang, want, body)
			}
		}
		// Sales is the picked one; the other two can be picked, and nothing is ticked or unticked any more.
		if strings.Count(body, button) != 2 || strings.Contains(body, ">Untick<") || strings.Contains(body, ">Tick<") ||
			strings.Contains(body, ">Nyahtanda<") || strings.Contains(body, ">Tandakan<") {
			t.Errorf("the page (%s) does not show Sales picked and the other two to pick: %s", lang, body)
		}
	}
	if res, body := ada.post("/cavehost/jualan-ada/untick", url.Values{"sheet": {"Sales"}}); res.StatusCode != http.StatusNotFound && res.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST untick = %d, want 404 or 405: %s", res.StatusCode, body)
	}
}

func TestPickingASheetWithNoConfirmedCleanUpShowsItsPreviewAndConfirmingRebuildsThePageFromIt(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, threeSheets(t))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil)
	link := ada.caveHostLink("jualan-ada")
	visitor := ada.second()
	want := []map[string]any{{"Item": "Pen", "Qty": 3.0, "Part date": partDate()}, {"Item": "Ink", "Qty": 5.0, "Part date": partDate()}}
	if got := visitor.dataRowsOf(link); !reflect.DeepEqual(got, want) {
		t.Fatalf("data.json = %v, want the Sales rows %v", got, want)
	}

	ada.pickSheet("jualan-ada", "Cost Q1")
	res, body := ada.get("/cavehost/jualan-ada")
	expectStatus(t, res, body, http.StatusOK, "Check Cost Q1 before your page reads it")
	expectStatus(t, res, body, http.StatusOK, "Cost")

	ada.confirmSheet("jualan-ada", nil)
	if got := visitor.dataRowsOf(link); len(got) != 1 || got[0]["Cost"] != 1.5 {
		t.Errorf("data.json after confirming the picked sheet = %v, want its rows", got)
	}
	res, page := visitor.get(link)
	expectStatus(t, res, page, http.StatusOK, `"Cost"`)
	if strings.Contains(page, `"Qty"`) {
		t.Errorf("the page is not rebuilt from the new sheet: %s", page)
	}
	// Only the picked sheet is listed as the page's.
	_, body = ada.get("/cavehost/jualan-ada")
	if strings.Count(body, ">Build from this sheet<") != 2 || strings.Contains(body, "Check Cost Q1") {
		t.Errorf("the page does not show Cost Q1 picked and confirmed: %s", body)
	}
}

func TestPickingASheetWithAConfirmedCleanUpRebuildsThePageAtOnceWithNoPreview(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, threeSheets(t))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil) // Sales
	ada.pickSheet("jualan-ada", "Staff")
	ada.confirmSheet("jualan-ada", nil)
	link := ada.caveHostLink("jualan-ada")
	visitor := ada.second()
	// Stand-in for blocks of Staff's own, which the builder would never write.
	if _, err := ada.db.Exec(`UPDATE cavehost_deployments SET config = jsonb_set(config, '{blocks,0,label}', '"Staff label"')`); err != nil {
		t.Fatal(err)
	}

	ada.pickSheet("jualan-ada", "Sales")
	res, body := ada.get("/cavehost/jualan-ada")
	expectStatus(t, res, body, http.StatusOK, "Sheet Sales is ready")
	if strings.Contains(body, "before your page reads it") {
		t.Errorf("a sheet with a confirmed Clean-up shows a preview again: %s", body)
	}
	if got := visitor.dataRowsOf(link); len(got) != 2 || got[0]["Item"] != "Pen" {
		t.Errorf("data.json after picking Sales again = %v, want the Sales rows", got)
	}
	res, page := visitor.get(link)
	expectStatus(t, res, page, http.StatusOK, `"Qty"`)
	if strings.Contains(page, "Staff label") || strings.Contains(page, `"Salary"`) {
		t.Errorf("the page keeps the blocks of the sheet picked away from: %s", page)
	}
	// Picking the picked sheet again changes nothing.
	ada.pickSheet("jualan-ada", "Sales")
	if got := visitor.dataRowsOf(link); len(got) != 2 {
		t.Errorf("data.json after picking the picked sheet = %v", got)
	}
}

func TestThePerSheetJSONAddressesAreGoneAndDataJSONIsThePickedSheet(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, threeSheets(t))
	link := onlineSales(t, ada, "jualan-ada")
	visitor := ada.second()
	for _, sheet := range []string{"Sales", "Staff", "Nothing"} {
		res, _ := visitor.get(link + "sheets/" + sheet + ".json")
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("sheets/%s.json = %d, want 404", sheet, res.StatusCode)
		}
	}
	if got := visitor.dataRowsOf(link); len(got) != 2 {
		t.Errorf("data.json = %v, want the picked sheet's rows", got)
	}
}

func TestSyncReadsOnlyThePickedSheetAndANewSheetAppearsToBePicked(t *testing.T) {
	t.Parallel()
	ada, google := caveHostLearner(t, testutil.Workbook(t,
		testutil.Sheet{Name: "Sales", Rows: [][]any{{"Kedai Runcit Ali"}, {"Item", "Qty"}, {"Pen", 3}}}, // its header is in row 2
		testutil.Sheet{Name: "Staff", Rows: [][]any{{"Name", "Salary"}, {"Ali", 3000}}},
	))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil)
	ada.pickSheet("jualan-ada", "Staff")
	ada.confirmSheet("jualan-ada", nil)
	ada.pickSheet("jualan-ada", "Sales") // Staff keeps its Clean-up, and is not read again
	link := ada.caveHostLink("jualan-ada")

	// Staff is gone from the Spreadsheet, which would fail its Sync if it were read; Cost is new.
	google.swap(testutil.Workbook(t,
		testutil.Sheet{Name: "Sales", Rows: [][]any{{"Kedai Runcit Ali"}, {"Item", "Qty"}, {"Pen", 4}, {"Cap", 9}}},
		testutil.Sheet{Name: "Cost", Rows: [][]any{{"Item", "Cost"}, {"Pen", 1}}},
	))
	res, body := ada.syncNow("jualan-ada")
	expectRedirect(t, res, body, "/cavehost/jualan-ada")

	day := partDate()
	wantSales := []map[string]any{{"Item": "Pen", "Qty": 4.0, "Part date": day}, {"Item": "Cap", "Qty": 9.0, "Part date": day}}
	if got := ada.second().dataRowsOf(link); !reflect.DeepEqual(got, wantSales) {
		t.Errorf("data.json after Sync = %v, want %v", got, wantSales)
	}
	_, body = ada.get("/cavehost/jualan-ada")
	if !strings.Contains(body, "It worked") || strings.Contains(body, "Last Sync of Staff failed") {
		t.Errorf("the Sync read a sheet that is not picked: %s", body)
	}
	// The new sheet is listed with the others, to pick.
	if !strings.Contains(body, "Cost") || strings.Count(body, ">Build from this sheet<") != 2 {
		t.Errorf("the page after Sync does not list the new sheet to pick: %s", body)
	}
}

func TestTheSheetListSaysWhatPickingAndResetColumnsDoAndSyncReadsInMalay(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, threeSheets(t))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil)

	res, body := ada.get("/cavehost/jualan-ada")
	for _, want := range []string{"Cave builds your page from the one sheet you pick, in a Theme", "You get a new preview at once to confirm",
		"your page keeps the last good rows and Sync skips this sheet"} {
		expectStatus(t, res, body, http.StatusOK, want)
	}
	res, body = ada.getAsking("/cavehost/jualan-ada", "ms")
	for _, want := range []string{"Cave membina halaman anda daripada satu helaian yang anda pilih, dalam Tema", ">Set semula lajur<", ">Segerakkan sekarang<", ">Penyegerakan<", "Penyegerakan melangkau helaian ini"} {
		expectStatus(t, res, body, http.StatusOK, want)
	}
	if strings.Contains(body, "Reset columns") || strings.Contains(body, "Sync now") || strings.Contains(body, "Build from this sheet") {
		t.Errorf("the Malay page still has English controls: %s", body)
	}
}

func TestAPickedSheetCleanUpCannotReadShowsWhyNotAskForAHeaderRow(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, testutil.Workbook(t,
		testutil.Sheet{Name: "Sales", Rows: [][]any{{"Item", "Qty"}, {"Pen", 3}}},
		testutil.Sheet{Name: "Notes", Rows: [][]any{{"Item", "Qty"}, {"Pen", 3}, {"Ink", 5, "reorder"}}},
	))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil)
	ada.pickSheet("jualan-ada", "Notes")
	_, body := ada.get("/cavehost/jualan-ada")
	body = html.UnescapeString(body)
	if !strings.Contains(body, "Sheet Notes: Column C has data but no name in the header, row 1.") {
		t.Errorf("page = %s, want the sheet's own reason", body)
	}
	if strings.Contains(body, "Pick its header row below") {
		t.Errorf("page asks for a header row that cannot help: %s", body)
	}
}

func TestReadAgainFetchesTheSpreadsheetAfreshAndAPlainViewKeepsTheLastFetchedOne(t *testing.T) {
	t.Parallel()
	broken := testutil.Workbook(t,
		testutil.Sheet{Name: "Sales", Rows: [][]any{{"Item", "Qty"}, {"Pen", 3}}},
		testutil.Sheet{Name: "Notes", Rows: [][]any{{"Item", "Qty"}, {"Pen", 3}, {"Ink", 5, "reorder"}}},
	)
	fixed := testutil.Workbook(t,
		testutil.Sheet{Name: "Sales", Rows: [][]any{{"Item", "Qty"}, {"Pen", 3}}},
		testutil.Sheet{Name: "Notes", Rows: [][]any{{"Item", "Qty", "Note"}, {"Pen", 3, "ok"}, {"Ink", 5, "reorder"}}},
	)
	ada, google := caveHostLearner(t, broken)
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil)
	ada.pickSheet("jualan-ada", "Notes")
	_, body := ada.get("/cavehost/jualan-ada")
	if !strings.Contains(html.UnescapeString(body), "Column C has data but no name") {
		t.Fatalf("page = %s, want the unreadable sheet's reason", body)
	}
	old := xlsxFiles(ada)
	asked := len(google.requests())

	// The Learner fixes the Spreadsheet: a plain view still reads the file kept, Read again reads the new one.
	google.swap(fixed)
	_, body = ada.get("/cavehost/jualan-ada")
	if !strings.Contains(html.UnescapeString(body), "Column C has data but no name") || len(google.requests()) != asked {
		t.Errorf("a plain view fetched again or changed: %d requests since, page = %s", len(google.requests())-asked, body)
	}
	res, body := ada.get("/cavehost/jualan-ada?header=")
	expectStatus(t, res, body, http.StatusOK, "Check Notes before your page reads it")
	if got := len(google.requests()) - asked; got != 1 {
		t.Errorf("Read again asked Google %d times, want 1", got)
	}
	if files := xlsxFiles(ada); len(files) != 1 || files[0] == old[0] {
		t.Errorf("the store holds %v after Read again, want the new file alone instead of %v", files, old)
	}

	// Confirming reads the file kept by Read again, without asking Google.
	ada.confirmSheet("jualan-ada", nil)
	if got := len(google.requests()) - asked; got != 1 {
		t.Errorf("confirming asked Google again: %d requests since the fix, want 1", got)
	}
	if got := ada.second().dataRowsOf(ada.caveHostLink("jualan-ada")); len(got) != 2 || got[1]["Note"] != "reorder" {
		t.Errorf("data.json = %v, want the Notes rows", got)
	}
}
