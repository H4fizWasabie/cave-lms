package app_test

import (
	"testing"

	"github.com/go-pdf/fpdf"
)

func TestATextDetailShrinksToItsWidthAndNeverPrintsWiderThanIt(t *testing.T) {
	t.Parallel()
	d := designCertificateWith(t, 1, map[string]string{"ic_on": "1", "ic_x": "60", "ic_y": "140", "ic_size": "14", "ic_width": "20", "ic_font": "serif"})
	got := textOnPDF(t, d.pdf(), "951206-08-5555")
	measure := fpdf.New("P", "mm", "A4", "")
	measure.SetFont("Times", "", got.Size)
	if w := measure.GetStringWidth("951206-08-5555"); got.Size >= 14 || w > 20.1 || w < 18 {
		t.Fatalf("the IC prints %.1f mm wide at %v pt, want it shrunk to fit 20 mm", w, got.Size)
	}
	if !within1mm(got.X, 60) || !within1mm(got.Y, 140) {
		t.Fatalf("the shrunk IC is centred on %.1f, %.1f mm, want 60, 140", got.X, got.Y)
	}
}

// titleWidthAt16 is "Go for Acme" in 16 pt Times Bold, in mm.
var titleWidthAt16 = func() float64 {
	m := fpdf.New("P", "mm", "A4", "")
	m.SetFont("Times", "B", 16)
	return m.GetStringWidth("Go for Acme")
}()

func TestACourseTitleThatDoesNotFitEvenWhenShrunkWrapsOntoLinesCentredRoundItsPoint(t *testing.T) {
	t.Parallel()
	title := func(width string) map[string]string {
		return map[string]string{"title_on": "1", "title_x": "105", "title_y": "150", "title_size": "16", "title_width": width, "title_font": "serif", "title_bold": "1"}
	}
	// 25 mm: shrinks to fit, still on one line.
	if got := textOnPDF(t, designCertificateWith(t, 1, title("25")).pdf(), "Go for Acme"); got.Size >= 16 || got.Size < 16*25/titleWidthAt16-.1 || !within1mm(got.Y, 150) {
		t.Fatalf("the title prints at %v pt centred on %.1f mm down, want one line shrunk to fit 25 mm round 150", got.Size, got.Y)
	}

	pdf := designCertificateWith(t, 1, title("15")).pdf()
	expectNone(t, pdf, "(Go for Acme)")
	first, second := textOnPDF(t, pdf, "Go for"), textOnPDF(t, pdf, "Acme")
	if first.Size != second.Size || first.Size < 8 || first.Size >= 16 {
		t.Fatalf("the wrapped title prints at %v and %v pt, want one size between 8 and 16", first.Size, second.Size)
	}
	if !within1mm(first.X, 105) || !within1mm(second.X, 105) || first.Y >= second.Y || !within1mm((first.Y+second.Y)/2, 150) {
		t.Fatalf("the wrapped title's lines are centred on %.1f and %.1f mm across, %.1f and %.1f down, want 105 across and round 150 down", first.X, second.X, first.Y, second.Y)
	}
}
