package app_test

import (
	"html"
	"net/http"
	"net/url"
	"path/filepath"
	"reflect"
	"regexp"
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

// showSheet shows the sheet called sheet on the Deployment called name, so its section joins the page.
func (s *site) showSheet(name, sheet string) {
	s.t.Helper()
	res, body := s.post("/cavehost/"+name+"/tick", url.Values{"sheet": {sheet}})
	expectRedirect(s.t, res, body, "/cavehost/"+name)
}

// hideSheet hides the sheet called sheet on the Deployment called name.
func (s *site) hideSheet(name, sheet string) {
	s.t.Helper()
	res, body := s.post("/cavehost/"+name+"/untick", url.Values{"sheet": {sheet}})
	expectRedirect(s.t, res, body, "/cavehost/"+name)
}

// pageSection is one section of a built page: the heading it shows and where its rows are.
type pageSection struct{ Title, URL string }

var (
	sectionTitle = regexp.MustCompile(`<h2 class="dsec-title">([^<]*)</h2>`)
	sectionRows  = regexp.MustCompile(`"sections/(\d+)\.json"`)
)

// sectionsOf is the sections of the built page at link, in page order, read from the page itself.
func (s *site) sectionsOf(link string) []pageSection {
	s.t.Helper()
	res, body := s.get(link)
	expectStatus(s.t, res, body, http.StatusOK, "")
	titles, urls := sectionTitle.FindAllStringSubmatch(body, -1), sectionRows.FindAllStringSubmatch(body, -1)
	if len(titles) != len(urls) || len(titles) == 0 {
		s.t.Fatalf("the page's sections do not pair up: %d headings, %d row addresses: %s", len(titles), len(urls), body)
	}
	out := make([]pageSection, len(titles))
	for i := range titles {
		out[i] = pageSection{Title: html.UnescapeString(titles[i][1]), URL: link + "sections/" + urls[i][1] + ".json"}
	}
	return out
}

// xlsxFiles lists the fetched Spreadsheets the Disk store holds.
func xlsxFiles(s *site) []string {
	files, _ := filepath.Glob(filepath.Join(s.storageDir, "cavehost-xlsx-*"))
	return files
}

func TestEverySheetIsListedAndTheOneInTheLinkIsShownWithShowOnThePageOnTheOthers(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, threeSheets(t))
	res, body := ada.linkSheet(sheetLink, "jualan-ada")
	expectRedirect(t, res, body, "/cavehost/jualan-ada")

	for lang, buttons := range map[string][2]string{"en": {">Hide from the page<", ">Show on the page<"}, "ms": {">Sembunyikan daripada halaman<", ">Tunjukkan pada halaman<"}} {
		_, body = ada.getAsking("/cavehost/jualan-ada", lang)
		for _, want := range []string{"Sales", "Staff", "Cost Q1"} {
			if !strings.Contains(body, want) {
				t.Errorf("the page (%s) does not list the sheet %q: %s", lang, want, body)
			}
		}
		// Sales is shown; the other two are not, so the page offers to show them.
		if strings.Count(body, buttons[0]) != 1 || strings.Count(body, buttons[1]) != 2 {
			t.Errorf("the page (%s) does not show Sales shown and the other two to show: %s", lang, body)
		}
	}
}

func TestShowingASecondSheetAddsItsSectionWithoutLosingTheFirst(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, threeSheets(t))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil) // Sales
	link := ada.caveHostLink("jualan-ada")
	visitor := ada.second()
	if got := visitor.sectionsOf(link); len(got) != 1 || got[0].Title != "Sales" {
		t.Fatalf("the page's sections are %v, want Sales alone", got)
	}

	ada.showSheet("jualan-ada", "Staff")
	res, body := ada.get("/cavehost/jualan-ada")
	expectStatus(t, res, body, http.StatusOK, "Check Staff before your page reads it")
	ada.confirmSheet("jualan-ada", nil)

	sections := visitor.sectionsOf(link)
	if len(sections) != 2 || sections[0].Title != "Sales" || sections[1].Title != "Staff" {
		t.Fatalf("the page's sections are %v, want Sales then Staff", sections)
	}
	day := partDate()
	want := [][]map[string]any{
		{{"Item": "Pen", "Qty": 3.0, "Part date": day}, {"Item": "Ink", "Qty": 5.0, "Part date": day}},
		{{"Name": "Ali", "Salary": 3000.0, "Part date": day}},
	}
	for i, section := range sections {
		if got := visitor.rowsAt(section.URL); !reflect.DeepEqual(got, want[i]) {
			t.Errorf("section %q serves %v, want %v", section.Title, got, want[i])
		}
	}
	// Both sections draw their own columns: Sales' Qty and Staff's Salary are on the page, side by side.
	_, page := visitor.get(link)
	for _, want := range []string{`"Qty"`, `"Salary"`, `"Item"`, `"Name"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %s: %s", want, page)
		}
	}
}

func TestASectionsRowsAreItsOwnSoAnotherSheetDoesNotChangeThem(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, threeSheets(t))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil) // Sales
	ada.showSheet("jualan-ada", "Staff")
	ada.confirmSheet("jualan-ada", nil)
	link := ada.caveHostLink("jualan-ada")
	visitor := ada.second()
	sections := visitor.sectionsOf(link)

	// The Staff section's address names its own sheet: another Deployment's, or a sheet not shown, is not found.
	if res, _ := visitor.get(link + "sections/9999.json"); res.StatusCode != http.StatusNotFound {
		t.Errorf("an unknown section = %d, want 404", res.StatusCode)
	}
	for _, name := range []string{"Sales", "Staff", "Nothing"} {
		if res, _ := visitor.get(link + "sheets/" + name + ".json"); res.StatusCode != http.StatusNotFound {
			t.Errorf("sheets/%s.json = %d, want 404", name, res.StatusCode)
		}
	}
	// data.json is the first section's rows, as a page of one section always served them.
	if got := visitor.rowsAt(link + "data.json"); !reflect.DeepEqual(got, visitor.rowsAt(sections[0].URL)) {
		t.Errorf("data.json = %v, want the first section's %v", got, visitor.rowsAt(sections[0].URL))
	}
}

func TestHidingASheetTakesItsSectionOffThePageAndShowingItAgainAsksForItsCleanUp(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, threeSheets(t))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil) // Sales
	ada.showSheet("jualan-ada", "Staff")
	ada.confirmSheet("jualan-ada", nil)
	link := ada.caveHostLink("jualan-ada")
	visitor := ada.second()
	staff := visitor.sectionsOf(link)[1]

	ada.hideSheet("jualan-ada", "Staff")
	if got := visitor.sectionsOf(link); len(got) != 1 || got[0].Title != "Sales" {
		t.Fatalf("the page's sections are %v after hiding Staff, want Sales alone", got)
	}
	if res, _ := visitor.get(staff.URL); res.StatusCode != http.StatusNotFound {
		t.Errorf("a hidden sheet's rows still answer %d, want 404", res.StatusCode)
	}
	// Its Clean-up went with it, so showing it again asks for it afresh.
	ada.showSheet("jualan-ada", "Staff")
	res, body := ada.get("/cavehost/jualan-ada")
	expectStatus(t, res, body, http.StatusOK, "Check Staff before your page reads it")
	ada.confirmSheet("jualan-ada", nil)
	if got := visitor.sectionsOf(link); len(got) != 2 || got[1].Title != "Staff" {
		t.Errorf("the page's sections are %v, want Staff back after its Clean-up", got)
	}
}

func TestShowingASheetFetchesTheSpreadsheetOnceUntilItIsConfirmedOrHidden(t *testing.T) {
	t.Parallel()
	ada, google := caveHostLearner(t, threeSheets(t))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil)
	if files := xlsxFiles(ada); len(files) != 0 {
		t.Fatalf("the store keeps the fetched Spreadsheet %v with nothing waiting to be confirmed", files)
	}
	asked := len(google.requests())

	// Every view of the preview, and the confirm itself, read the file kept after the first fetch.
	ada.showSheet("jualan-ada", "Staff")
	for range 3 {
		res, body := ada.get("/cavehost/jualan-ada")
		expectStatus(t, res, body, http.StatusOK, "Check Staff before your page reads it")
	}
	if got := len(google.requests()) - asked; got != 1 {
		t.Fatalf("Google was asked %d times for three views of a shown sheet, want 1", got)
	}
	if files := xlsxFiles(ada); len(files) != 1 {
		t.Fatalf("the store holds %v while a sheet waits, want the fetched Spreadsheet", files)
	}
	ada.confirmSheet("jualan-ada", nil)
	if got := len(google.requests()) - asked; got != 1 {
		t.Errorf("confirming asked Google again: %d requests since showing, want 1", got)
	}
	if files := xlsxFiles(ada); len(files) != 0 {
		t.Errorf("the store holds %v once the sheet is confirmed, want the fetched Spreadsheet gone", files)
	}

	// Showing the third sheet fetches again, and hiding it drops the file it waited on.
	ada.showSheet("jualan-ada", "Cost Q1")
	ada.get("/cavehost/jualan-ada")
	if got := len(google.requests()) - asked; got != 2 {
		t.Errorf("Google was asked %d times after showing a third sheet, want 2 in all", got)
	}
	ada.hideSheet("jualan-ada", "Cost Q1")
	if files := xlsxFiles(ada); len(files) != 0 {
		t.Errorf("the store holds %v after the waiting sheet was hidden, want the fetched Spreadsheet gone", files)
	}
}

func TestASheetConfirmedBeforeSectionsKeepsItsSectionAndItsBlocks(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, threeSheets(t))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil) // Sales
	link := ada.caveHostLink("jualan-ada")
	visitor := ada.second()
	// A sheet confirmed before blocks lived on the sheet has none stored.
	if _, err := ada.db.Exec(`UPDATE cavehost_sheets SET config = NULL`); err != nil {
		t.Fatal(err)
	}

	sections := visitor.sectionsOf(link)
	if len(sections) != 1 || sections[0].Title != "Sales" {
		t.Fatalf("the page's sections are %v, want Sales", sections)
	}
	_, page := visitor.get(link)
	if !strings.Contains(page, `"Qty"`) || !strings.Contains(page, `"blocks"`) {
		t.Errorf("the page built no blocks for the sheet: %s", page)
	}
	var built bool
	if err := ada.db.QueryRow(`SELECT config IS NOT NULL FROM cavehost_sheets WHERE name = 'Sales'`).Scan(&built); err != nil || !built {
		t.Errorf("the blocks built on first need were not stored on the sheet (%v, %v)", built, err)
	}
}

func TestSyncReadsEveryShownSheetAndANewSheetIsListedToShow(t *testing.T) {
	t.Parallel()
	ada, google := caveHostLearner(t, testutil.Workbook(t,
		testutil.Sheet{Name: "Sales", Rows: [][]any{{"Kedai Runcit Ali"}, {"Item", "Qty"}, {"Pen", 3}}}, // its header is in row 2
		testutil.Sheet{Name: "Staff", Rows: [][]any{{"Name", "Salary"}, {"Ali", 3000}}},
	))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil) // Sales
	ada.showSheet("jualan-ada", "Staff")
	ada.confirmSheet("jualan-ada", nil)
	link := ada.caveHostLink("jualan-ada")
	visitor := ada.second()

	// Staff is gone from the Spreadsheet, which would fail its Sync if it were read; Cost is new.
	google.swap(testutil.Workbook(t,
		testutil.Sheet{Name: "Sales", Rows: [][]any{{"Kedai Runcit Ali"}, {"Item", "Qty"}, {"Pen", 4}, {"Cap", 9}}},
		testutil.Sheet{Name: "Cost", Rows: [][]any{{"Item", "Cost"}, {"Pen", 1}}},
	))
	res, body := ada.syncNow("jualan-ada")
	expectRedirect(t, res, body, "/cavehost/jualan-ada")

	day := partDate()
	want := [][]map[string]any{
		{{"Item": "Pen", "Qty": 4.0, "Part date": day}, {"Item": "Cap", "Qty": 9.0, "Part date": day}},
		{{"Name": "Ali", "Salary": 3000.0, "Part date": day}}, // its Sync failed, so its last good rows stay online
	}
	sections := visitor.sectionsOf(link)
	if len(sections) != 2 || sections[0].Title != "Sales" || sections[1].Title != "Staff" {
		t.Fatalf("the page's sections are %v, want Sales then Staff", sections)
	}
	for i, section := range sections {
		if got := visitor.rowsAt(section.URL); !reflect.DeepEqual(got, want[i]) {
			t.Errorf("section %q after Sync = %v, want %v", section.Title, got, want[i])
		}
	}
	_, body = ada.get("/cavehost/jualan-ada")
	if !strings.Contains(body, "Last Sync of Staff failed") {
		t.Errorf("the Sync of a sheet no longer in the Spreadsheet is not reported: %s", body)
	}
	// The new sheet is listed with the others, to show, and the shown ones offer to be hidden.
	if !strings.Contains(body, "Cost") || strings.Count(body, ">Show on the page<") != 1 || strings.Count(body, ">Hide from the page<") != 2 {
		t.Errorf("the page after Sync does not list the new sheet to show: %s", body)
	}
}

func TestTheSheetListSaysWhatShowingAndResetColumnsDoAndSyncReadsInMalay(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, threeSheets(t))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil)

	res, body := ada.get("/cavehost/jualan-ada")
	for _, want := range []string{"Cave builds a section for each sheet you show", "Anyone with your link can see the rows of the sheets you show",
		"You get a new preview at once to confirm", "your page keeps the last good rows and Sync skips this sheet"} {
		expectStatus(t, res, body, http.StatusOK, want)
	}
	res, body = ada.getAsking("/cavehost/jualan-ada", "ms")
	for _, want := range []string{"Cave membina satu bahagian bagi setiap helaian yang anda tunjukkan", "di bawah nama helaian itu sendiri",
		">Set semula lajur<", ">Segerakkan sekarang<", ">Penyegerakan<", "Penyegerakan melangkau helaian ini"} {
		expectStatus(t, res, body, http.StatusOK, want)
	}
	if strings.Contains(body, "Reset columns") || strings.Contains(body, "Sync now") || strings.Contains(body, "Show on the page") {
		t.Errorf("the Malay page still has English controls: %s", body)
	}
}

func TestAShownSheetCleanUpCannotReadShowsWhyNotAskForAHeaderRow(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, testutil.Workbook(t,
		testutil.Sheet{Name: "Sales", Rows: [][]any{{"Item", "Qty"}, {"Pen", 3}}},
		testutil.Sheet{Name: "Notes", Rows: [][]any{{"Item", "Qty"}, {"Pen", 3}, {"Ink", 5, "reorder"}}},
	))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil)
	ada.showSheet("jualan-ada", "Notes")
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
	ada.showSheet("jualan-ada", "Notes")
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
	link := ada.caveHostLink("jualan-ada")
	visitor := ada.second()
	sections := visitor.sectionsOf(link)
	if got := visitor.rowsAt(sections[1].URL); len(got) != 2 || got[1]["Note"] != "reorder" {
		t.Errorf("the Notes section = %v, want its rows", got)
	}
}

func TestASectionsAddressThatIsNotASheetIdIsNotFound(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, threeSheets(t))
	link := onlineSales(t, ada, "jualan-ada")
	visitor := ada.second()
	for _, address := range []string{"sections/abc.json", "sections/.json", "sections/0.json"} {
		if res, _ := visitor.get(link + address); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", address, res.StatusCode)
		}
	}
}
