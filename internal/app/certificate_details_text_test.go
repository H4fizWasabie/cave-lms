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

func TestACourseTitleThatDoesNotFitWrapsAtItsSizeOntoUpToThreeLinesAndShrinksOnlyBeyondThat(t *testing.T) {
	t.Parallel()
	title := func(width string) map[string]string {
		return map[string]string{"title_on": "1", "title_x": "105", "title_y": "150", "title_size": "16", "title_width": width, "title_font": "serif", "title_bold": "1"}
	}
	// 25 mm: two lines at the Design's own size, as a long Course title on a printed Certificate is set.
	pdf := designCertificateWith(t, 1, title("25")).pdf()
	expectNone(t, pdf, "(Go for Acme)")
	first, second := textOnPDF(t, pdf, "Go for"), textOnPDF(t, pdf, "Acme")
	if first.Size != 16 || second.Size != 16 {
		t.Fatalf("the wrapped title prints at %v and %v pt, want 16, its own size", first.Size, second.Size)
	}
	if !within1mm(first.X, 105) || !within1mm(second.X, 105) || first.Y >= second.Y || !within1mm((first.Y+second.Y)/2, 150) {
		t.Fatalf("the wrapped title's lines are centred on %.1f and %.1f mm across, %.1f and %.1f down, want 105 across and round 150 down", first.X, second.X, first.Y, second.Y)
	}

	// 10 mm: even one word a line runs past three lines at 16 pt, so the title shrinks until three lines fit.
	pdf = designCertificateWith(t, 1, title("10")).pdf()
	words := []printedText{textOnPDF(t, pdf, "Go"), textOnPDF(t, pdf, "for"), textOnPDF(t, pdf, "Acme")}
	for _, w := range words {
		if wide := (w.X - w.left) * 2; w.Size >= 16 || w.Size != words[0].Size || wide > 10.1 {
			t.Fatalf("the title's words print at %v pt, %.1f mm wide, want one size below 16 with each line within 10 mm: %+v", w.Size, wide, words)
		}
	}
	if !(words[0].Y < words[1].Y && words[1].Y < words[2].Y) || !within1mm(words[1].Y, 150) {
		t.Fatalf("the title's three lines are at %.1f, %.1f and %.1f mm down, want them in order round 150", words[0].Y, words[1].Y, words[2].Y)
	}
}
