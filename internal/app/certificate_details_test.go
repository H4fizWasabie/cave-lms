package app_test

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/go-pdf/fpdf"
)

// printedText is a string as the PDF prints it: its font, size in points, the x of its centre and the y of the
// middle of its capitals in mm from the top left of the A4 page, and its fill colour as "r g b" in the PDF's own
// three-decimal fractions.
type printedText struct {
	Font           string
	Size, X, Y     float64
	Colour         string
	left, baseline float64
}

// capHeights are the fraction of their size the fonts' capitals rise, from the fonts' own AFM metrics.
var capHeights = map[string]float64{"Times-Roman": .662, "Times-Bold": .676, "Helvetica": .718, "Helvetica-Bold": .718}

var (
	fontOfTag = regexp.MustCompile(`/(F\w+) (\d+) 0 R`)
	colourOp  = regexp.MustCompile(`([\d.]+) ([\d.]+) ([\d.]+) rg|([\d.]+) g`)
)

// textOnPDF finds str printed in pdf and reports how it is printed.
func textOnPDF(t *testing.T, pdf, str string) printedText {
	t.Helper()
	at := strings.Index(pdf, " Td ("+str+") Tj")
	if at < 0 {
		t.Fatalf("the PDF does not print %q", str)
	}
	lineStart := strings.LastIndex(pdf[:at], "\n") + 1
	line := pdf[lineStart:at]
	var p printedText
	if _, err := fmt.Sscanf(line[strings.LastIndex(line, "BT ")+3:], "%f %f", &p.left, &p.baseline); err != nil {
		t.Fatalf("read the position of %q from %q: %v", str, line, err)
	}
	p.left, p.baseline = p.left/72*25.4, 297-p.baseline/72*25.4
	p.Colour = "0.000 0.000 0.000"
	if m := colourOp.FindAllStringSubmatch(line, -1); m != nil {
		if last := m[len(m)-1]; last[4] != "" {
			p.Colour = last[4] + " " + last[4] + " " + last[4]
		} else {
			p.Colour = last[1] + " " + last[2] + " " + last[3]
		}
	}
	tf := strings.LastIndex(pdf[:at], " Tf ET")
	fields := strings.Fields(pdf[strings.LastIndex(pdf[:tf], "BT ")+3 : tf])
	tag := strings.TrimPrefix(fields[0], "/")
	p.Size, _ = strconv.ParseFloat(fields[1], 64)
	for _, m := range fontOfTag.FindAllStringSubmatch(pdf, -1) {
		if m[1] != tag {
			continue
		}
		obj := pdf[strings.Index(pdf, "\n"+m[2]+" 0 obj"):]
		p.Font = strings.Fields(obj[strings.Index(obj, "/BaseFont /")+len("/BaseFont /"):])[0]
	}
	family, _, bold := strings.Cut(p.Font, "-Bold")
	family, _, _ = strings.Cut(family, "-")
	style := ""
	if bold {
		style = "B"
	}
	measure := fpdf.New("P", "mm", "A4", "")
	measure.SetFont(family, style, p.Size)
	p.X = p.left + measure.GetStringWidth(str)/2
	p.Y = p.baseline - capHeights[p.Font]*p.Size*25.4/72/2
	return p
}

// expectText fails the test unless str prints in the font and fill colour, at size pt, centred on x, y mm.
func expectText(t *testing.T, pdf, str, font string, size, x, y float64, colour string) printedText {
	t.Helper()
	got := textOnPDF(t, pdf, str)
	if got.Font != font || got.Size != size || !within1mm(got.X, x) || !within1mm(got.Y, y) || got.Colour != colour {
		t.Fatalf("%q prints in %s at %v pt centred on %.1f, %.1f mm in %s, want %s at %v pt on %v, %v in %s",
			str, got.Font, got.Size, got.X, got.Y, got.Colour, font, size, x, y, colour)
	}
	return got
}

// drawnImage is an image the PDF draws: its box in mm from the top left of the A4 page.
type drawnImage struct{ X, Y, W, H float64 } // the box's centre and size

var imageOp = regexp.MustCompile(`q ([\d.]+) 0 0 ([\d.]+) ([\d.]+) ([\d.]+) cm /I\w+ Do Q`)

// imagesOnPDF lists the images pdf draws, in order, the artwork first.
func imagesOnPDF(t *testing.T, pdf string) []drawnImage {
	t.Helper()
	var list []drawnImage
	mm := func(s string) float64 {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			t.Fatal(err)
		}
		return v / 72 * 25.4
	}
	for _, m := range imageOp.FindAllStringSubmatch(pdf, -1) {
		w, h, x, y := mm(m[1]), mm(m[2]), mm(m[3]), mm(m[4])
		list = append(list, drawnImage{X: x + w/2, Y: 297 - y - h/2, W: w, H: h})
	}
	return list
}

// expectImage fails the test unless the PDF draws an image w by h mm centred on x, y mm, within 1 mm.
func expectImage(t *testing.T, pdf string, x, y, w, h float64) {
	t.Helper()
	near := func(a, b float64) bool { return math.Abs(a-b) < 1 }
	for _, im := range imagesOnPDF(t, pdf) {
		if near(im.X, x) && near(im.Y, y) && near(im.W, w) && near(im.H, h) {
			return
		}
	}
	t.Fatalf("the PDF draws no image %v by %v mm centred on %v, %v; it draws %+v", w, h, x, y, imagesOnPDF(t, pdf))
}

func TestADetailSwitchedOnPrintsAtItsPlacementInItsFontSizeBoldAndColour(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		font, bold, colour string
		want, wantColour   string
	}{
		{"sans", "1", "#c80000", "Helvetica-Bold", "0.784 0.000 0.000"},
		{"sans", "", "#0000ff", "Helvetica", "0.000 0.000 1.000"},
		{"serif", "1", "#00ff00", "Times-Bold", "0.000 1.000 0.000"},
		{"serif", "", "#000000", "Times-Roman", "0.000 0.000 0.000"},
	} {
		fields := map[string]string{"ic_on": "1", "ic_x": "60", "ic_y": "140", "ic_size": "14", "ic_width": "100", "ic_font": c.font, "ic_color": c.colour}
		if c.bold != "" {
			fields["ic_bold"] = c.bold
		}
		d := designCertificateWith(t, 1, fields)
		expectText(t, d.pdf(), "951206-08-5555", c.want, 14, 60, 140, c.wantColour)
		expectText(t, d.pdf(), "ADA", "Times-Bold", 24, 105, 120, "0.000 0.000 0.000") // the name keeps its own style
	}
}
