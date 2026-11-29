package lab_test

import (
	"strings"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/lab"
)

// A page of several sections writes each table's heading, its own blocks and its own rows address, drawn in the one Theme; and
// the chart script draws a section inside the element it is given, so several can share a page.
func TestSectionsPageDrawsEachTableUnderItsOwnHeadingFromItsOwnRows(t *testing.T) {
	d := clean(t, testdata(t, "finance.xlsx")).Dataset
	index, err := lab.SectionsPage("Kedai <Ali>", "midnight", []lab.Section{
		{Title: "Jahitan", Config: lab.Build(d), Columns: d.Columns, DataURL: "sections/1.json"},
		{Title: "Bakery", Config: lab.Build(d), Columns: d.Columns, DataURL: "sections/2.json"},
	})
	if err != nil {
		t.Fatal(err)
	}
	page := string(index)
	for _, want := range []string{
		"Kedai &lt;Ali&gt;", `<h2 class="dsec-title">Jahitan</h2>`, `<h2 class="dsec-title">Bakery</h2>`,
		`"sections/1.json"`, `"sections/2.json"`, `"theme": "midnight"`,
		`document.getElementById('dsec-0')`, `document.getElementById('dsec-1')`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %s:\n%s", want, page)
		}
	}
	if strings.Count(page, "charts.js") != 1 {
		t.Errorf("the page loads the chart script more than once:\n%s", page)
	}
	if !strings.Contains(string(lab.ChartScript), "function drawDashboard(dash, data, root)") {
		t.Errorf("the chart script cannot draw a section into an element of a page")
	}
}
