package app

import (
	"fmt"
	"html/template"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/text"
	"github.com/go-pdf/fpdf"
)

// sampleCertificate is the Certificate the Design editor's preview and a Design's sample PDF print: a long name, an IC, a
// Course title long enough for two lines, two days of dates and the Organisation's own logo. A detail added to
// designDetails shows its label in the preview until detailText gives it a sample here.
func sampleCertificate(o organisation) certificate {
	return certificate{ID: "sample", Year: 2026, Seq: 1, LearnerName: "Nur Aisyah binti Mohd Zulkifli Abdul Rahman", LearnerIC: "950412105678",
		CourseTitle: "Certified Professional Coach Programme for Government Training Agencies and Public Sector Trainers",
		Days:        2, IssuedAt: time.Date(2026, time.December, 1, 12, 0, 0, 0, malaysia), LogoKey: o.LogoKey,
		CourseStart: time.Date(2026, time.November, 30, 0, 0, 0, 0, time.UTC), CourseEnd: time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)}
}

// previewBox is one detail's box on the editor's preview of the artwork. X, Y, Size and Width are in mm as in the form;
// Style places and sizes the box in the preview, whose width is 210 mm, in container units.
type previewBox struct {
	Key, Label                 string
	Image, Hidden, Wrap        bool
	Serif, Bold                bool
	X, Y, Size                 string
	Sample, SampleMS, SampleEN string // what a text detail prints, in the Design's language and in each
	Style                      template.CSS
}

// mmOf is the form's value s in mm, or def when it is not a number.
func mmOf(s string, def float64) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return def
	}
	return v
}

// cqw writes v with at most 3 decimals, for CSS.
func cqw(v float64) string { return formatMM(math.Round(v*1000) / 1000) }

// previewBoxes are the boxes of the Design editor for the Design form f: one for each detail, those that are off hidden
// for the script to show, or with editable false only the ones that are on. Each text box carries the sample details
// of the Organisation o.
func previewBoxes(lang string, o organisation, f designForm, editable bool) []previewBox {
	c := sampleCertificate(o)
	var boxes []previewBox
	for _, d := range f.Details {
		if !editable && !d.On {
			continue
		}
		x, y := mmOf(d.X, d.Default.X), mmOf(d.Y, d.Default.Y)
		size := mmOf(d.Size, d.Default.Size)
		b := previewBox{Key: d.Key, Label: text.T(lang, d.Label), Image: d.Image, Hidden: !d.On, X: formatMM(x), Y: formatMM(y), Size: formatMM(size)}
		style := fmt.Sprintf("left: %s%%; top: %s%%; ", cqw(x/a4W*100), cqw(y/a4H*100))
		if d.Image {
			style += fmt.Sprintf("width: %scqw;", cqw(size/a4W*100))
		} else {
			colour := d.Color
			if !hexColour.MatchString(colour) {
				colour = "#000000"
			}
			b.Serif, b.Bold, b.Wrap = d.Font != "sans", d.Bold, d.Key == "title"
			b.SampleMS, b.SampleEN = detailText(d.Key, c, "ms"), detailText(d.Key, c, "en")
			if b.SampleMS == "" {
				b.SampleMS, b.SampleEN = b.Label, b.Label
			}
			if b.Sample = b.SampleMS; f.DateLanguage == "en" {
				b.Sample = b.SampleEN
			}
			style += fmt.Sprintf("width: %scqw; font-size: %scqw; color: %s;", cqw(mmOf(d.Width, d.Default.Width)/a4W*100), cqw(size*25.4/72/a4W*100), colour)
		}
		b.Style = template.CSS(style)
		boxes = append(boxes, b)
	}
	return boxes
}

// designArtwork serves a Design's artwork to the Admin, for the editor's preview.
func (a *App) designArtwork(w http.ResponseWriter, r *http.Request) {
	o, ok := a.organisationFor(w, r)
	if !ok {
		return
	}
	if d, ok := a.designFor(w, r, o); ok {
		a.serveImage(w, r, d.ArtworkKey)
	}
}

// sampleDesignPDF serves the Design drawn with the sample details, as the Certificates it will print are: through
// drawOnDesign. Any Design has one, locked or not.
func (a *App) sampleDesignPDF(w http.ResponseWriter, r *http.Request) {
	o, ok := a.organisationFor(w, r)
	if !ok {
		return
	}
	d, ok := a.designFor(w, r, o)
	if !ok {
		return
	}
	pdf, err := certificateDocument(func(pdf *fpdf.Fpdf) error { return a.drawOnDesign(pdf, sampleCertificate(o), d) })
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="design-%d-sample.pdf"`, d.ID))
	_, _ = w.Write(pdf)
}
