package app_test

import (
	"strings"
	"testing"
)

// datesDesign is a Design that prints the Course dates and the issue date, in lang.
func datesDesign(t *testing.T, lang string) designCert {
	t.Helper()
	return designCertificateWith(t, 1, map[string]string{"date_language": lang,
		"dates_on": "1", "dates_x": "105", "dates_y": "160", "dates_size": "12", "dates_width": "150", "dates_font": "serif",
		"issued_on": "1", "issued_x": "60", "issued_y": "270", "issued_size": "10", "issued_width": "80", "issued_font": "sans"})
}

// setDates gives the Certificate the Course dates from and to (as 2026-10-28, "" for none) and the issue date on.
func (d designCert) setDates(t *testing.T, from, to, on string) {
	t.Helper()
	_, err := d.admin.db.Exec(`UPDATE certificates SET course_start = NULLIF($2, '')::date, course_end = NULLIF($3, '')::date,
		issued_at = $4::timestamptz WHERE id = $1`, d.cert, from, to, on+" 10:00+08")
	if err != nil {
		t.Fatal(err)
	}
}

func TestCourseDatesPrintAsOneRangeInTheDesignsLanguage(t *testing.T) {
	t.Parallel()
	for lang, want := range map[string][4]string{
		"ms": {"18 Oktober 2026", "28 - 30 Oktober 2026", "30 November - 1 Disember 2026", "30 Disember 2026 - 2 Januari 2027"},
		"en": {"18 October 2026", "28 - 30 October 2026", "30 November - 1 December 2026", "30 December 2026 - 2 January 2027"},
	} {
		d := datesDesign(t, lang)
		for i, c := range [4][2]string{{"2026-10-18", "2026-10-18"}, {"2026-10-28", "2026-10-30"}, {"2026-11-30", "2026-12-01"}, {"2026-12-30", "2027-01-02"}} {
			d.setDates(t, c[0], c[1], "2026-10-01")
			expectText(t, d.pdf(), want[i], "Times-Roman", 12, 105, 160, "0.000 0.000 0.000")
		}
	}
}

func TestACertificateCopiesTheLiveCoursesDatesAtIssueAndACertificateWithNoDatesPrintsNone(t *testing.T) {
	t.Parallel()
	d := datesDesign(t, "en")
	start, end := liveDates()
	var gotStart, gotEnd string
	if err := d.admin.db.QueryRow(`SELECT course_start::text, course_end::text FROM certificates WHERE id = $1`, d.cert).Scan(&gotStart, &gotEnd); err != nil {
		t.Fatal(err)
	}
	if gotStart != start || gotEnd != end {
		t.Fatalf("the Certificate recorded the dates %s to %s, want the Live Course's %s to %s", gotStart, gotEnd, start, end)
	}
	if n := strings.Count(d.pdf(), " Td ("); n != 3 { // the name, the dates and the issue date
		t.Fatalf("the PDF prints %d texts, want 3", n)
	}
	d.setDates(t, "", "", "2026-10-18") // as a self-paced Course's Certificate has none
	pdf := d.pdf()
	if n := strings.Count(pdf, " Td ("); n != 2 {
		t.Fatalf("the PDF prints %d texts without Course dates, want the name and the issue date", n)
	}
	expectText(t, pdf, "18 October 2026", "Helvetica", 10, 60, 270, "0.000 0.000 0.000")
}

func TestTheIssueDatePrintsInTheDesignsLanguageWithNoLabel(t *testing.T) {
	t.Parallel()
	for lang, want := range map[string]string{"ms": "18 Oktober 2026", "en": "18 October 2026"} {
		d := datesDesign(t, lang)
		d.setDates(t, "", "", "2026-10-18")
		pdf := d.pdf()
		expectText(t, pdf, want, "Helvetica", 10, 60, 270, "0.000 0.000 0.000")
		expectNone(t, pdf, "Issued on", "Dikeluarkan")
	}
}
