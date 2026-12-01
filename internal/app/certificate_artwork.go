package app

import (
	"bytes"
	"fmt"
	"html/template"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io/fs"
	"strings"
	"sync"

	"github.com/go-pdf/fpdf"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

// The built-in Certificate artwork: the client's design (sample PCC-2026-00509)
// drawn at print quality on A4 portrait, in English only (ADR 0016). drawArtwork draws the constant layer;
// certificatePDF fills in the details on top, at the same places the client's artwork leaves for them. The web preview,
// template certificate-preview in layout.html, draws the same artwork in SVG in the same millimetre coordinates: its
// wording, rules, images and the places of the details come from artTexts, artRules, artImages and the layout constants
// in certificates.go, so the two can't drift. The gold corners are the sample's own artwork, two PNGs the preview draws
// too (artCorners). Only the logo, the ornament and the sketched QR code are drawn twice: change those together.

// Colours, after the client's sample PCC-2026-00509 rather than the brand's tokens: near-black ink, ink 2, a metallic
// gold, the bronze of the gold wording and the orange of the Certificate No. They are the
// Certificate's print palette, outside the stylesheet's Eleven Rule (DESIGN.md): the preview takes them from here, as
// certPalette, so it prints in the PDF's colours.
var (
	artInk      = [3]int{20, 20, 20}
	artInk2     = [3]int{40, 40, 40}
	artGold     = [3]int{201, 160, 39}
	artGoldText = [3]int{150, 120, 64}
	artNumber   = [3]int{214, 132, 28}
)

// certPalette is the print palette as the CSS custom properties the stylesheet's .cert-art rules use.
var certPalette = func() template.CSS {
	var b strings.Builder
	for _, c := range []struct {
		name string
		rgb  [3]int
	}{{"ink", artInk}, {"ink-2", artInk2}, {"gold", artGold}, {"gold-text", artGoldText}, {"number", artNumber}} {
		fmt.Fprintf(&b, "--cert-%s:#%02x%02x%02x;", c.name, c.rgb[0], c.rgb[1], c.rgb[2])
	}
	return template.CSS(b.String())
}()

// The CAVE logo's file, the client's "CAVE / THE CAVE CONSULT" wordmark, and its size in pixels. The artwork prints it
// in the header and, faint and turned upright, as the watermark.
const (
	artLogoFile  = "cave-consult-logo.webp"
	artLogoPxW   = 387
	artLogoPxH   = 160
	artLogoScale = 4 // enlarged this many times, so a viewer that doesn't smooth enlarged images still draws smooth edges
	artLogoW     = 42.0
)

// The watermark is the same logo, turned upright up the right-hand side: its size (the logo's proportions) and its
// opacity, which prints the logo's black as the sample's light grey.
const (
	artWatermarkW     = 150.0
	artWatermarkH     = artWatermarkW * artLogoPxH / artLogoPxW
	artWatermarkAlpha = .18
)

// artworkLogo is the CAVE logo for the artwork as a PNG (fpdf can't read WebP), enlarged artLogoScale times.
var artworkLogo = sync.OnceValues(func() ([]byte, error) {
	f, err := staticFiles.Open("static/" + artLogoFile)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, err := webp.Decode(f)
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	big := image.NewNRGBA(image.Rect(0, 0, b.Dx()*artLogoScale, b.Dy()*artLogoScale))
	xdraw.CatmullRom.Scale(big, big.Rect, src, b, xdraw.Src, nil)
	var buf bytes.Buffer
	err = png.Encode(&buf, big)
	return buf.Bytes(), err
})

// The Certificate's fixed wording besides the artwork's own (artTexts), in English only like the artwork (ADR 0016):
// certificatePDF prints it over the artwork, which has none of it.
const (
	certNumberLabel = "CERTIFICATE NO."
	certIssuedOn    = "Issued on: "
	certRevoked     = "REVOKED"
	certRevokedNote = "This Certificate has been revoked and is no longer valid."
)

// certMid is the page's centre line, which most of the artwork is centred on; certOrnamentY is the line of the
// ornament under the Course title, which the preview draws at the same place.
const certMid, certOrnamentY = 105.0, 163.4

// ptMM is a font size in points as millimetres, the preview's unit.
func ptMM(pt float64) float64 { return pt * 25.4 / 72 }

// artText is one line of the built-in artwork's wording: centred on X with its baseline at Y, in mm, set in fpdf's Font
// and Style at Size points with Track mm between letters, in Ink. Class is how the preview's stylesheet sets the same
// face and colour.
type artText struct {
	Text              string
	X, Y, Size, Track float64
	Font, Style       string
	Ink               [3]int
	Class             string
}

// SizeMM is the line's font size in mm, as the preview sets it.
func (t artText) SizeMM() float64 { return ptMM(t.Size) }

// artTexts is every line of wording the built-in artwork prints.
var artTexts = func() []artText {
	l := []artText{
		{"CERTIFICATE", certMid, 62.6, 40, 1.6, "Times", "", artInk, ""},
		{"OF COMPETENCY", certMid, 71.7, 20, .9, "Times", "", artGoldText, "cert-art-gold"},
		{"THIS IS TO CERTIFY THAT", certMid, 84.1, 11, .6, "Times", "", artInk2, "cert-art-muted"},
		{"has successfully completed the competency requirements of", certMid, 110.3, 11, 0, "Times", "", artInk2, "cert-art-muted"},
	}
	// The awarding paragraph, as the sample sets its lines, with its typos fixed, under the Course title's ornament.
	for i, s := range []string{
		"This achievement is awarded under the",
		"Professional Competency Credential (PCC)",
		"in recognition of the knowledge, skills, and ability to apply",
		"the competencies demonstrated throughout the programme",
	} {
		l = append(l, artText{s, certMid, 170.2 + float64(i)*4.75, 11, 0, "Times", "I", artInk, "cert-art-award"})
	}
	// The signatories under the two signatures: a name, then their credentials, the first and last lines larger.
	for i, sig := range [][]string{
		{"ADAM BIN YUSUF", "HRD Corp Accredited Trainer ID: 41123", "FOUNDER & CHIEF CONSULTANT", "THE CAVE CONSULT"},
		{"DINOR SABUDIN", "HRDC Trainer ID: 37066"},
	} {
		for j, s := range sig {
			size := 9.5
			if j == 0 || j == 3 {
				size = 11
			}
			l = append(l, artText{s, []float64{85.7, 141}[i], 276.7 + float64(i)*1.3 + float64(j)*3.8, size, 0, "Times", "", artInk, ""})
		}
	}
	return l
}()

// artRule is one of the artwork's gold rules: from X1 to X2 at Y, Width thick, in mm.
type artRule struct{ X1, X2, Y, Width float64 }

// artRules are the rules either side of "OF COMPETENCY", the one the name stands on, and the two either side of the
// ornament under the Course title.
var artRules = []artRule{
	{45, 66.3, 69, .5}, {143.7, 165, 69, .5},
	{21, 189, 104.7, .3},
	{30.5, certMid - 6, certOrnamentY, .3}, {certMid + 6, 179.5, certOrnamentY, .3},
}

// artImage is a static PNG the artwork places at X, Y, W by H mm.
type artImage struct {
	Name       string
	X, Y, W, H float64
}

// artImages are the seal, the HRD Corp badge and the two signatures.
var artImages = []artImage{
	{"cert-seal.png", 10.5, 221, 51, 50.4},
	{"cert-hrd-corp.png", 69.6, 227.5, 31, 30.1},
	{"cert-signature-1.png", 62.8, 260, 48.2, 12.9},
	{"cert-signature-2.png", 128.6, 259.6, 24.8, 15.3},
}

// artCorners are the sample's two gold corners, photographic ribbons cropped from it (top left and bottom right) with the
// white page made transparent. They are the first layer, under everything else.
var artCorners = []artImage{
	{"cert-corner-top-left.png", 0, 0, 57.72, 67.07},
	{"cert-corner-bottom-right.png", 129.02, 198.68, 80.98, 98.32},
}

// drawArtwork draws the built-in artwork's constant layer on the page.
func drawArtwork(pdf *fpdf.Fpdf) error {
	k := pdf.GetConversionRatio()
	fill := func(c [3]int) { pdf.SetFillColor(c[0], c[1], c[2]) }
	draw := func(c [3]int) { pdf.SetDrawColor(c[0], c[1], c[2]) }
	ink := func(c [3]int) { pdf.SetTextColor(c[0], c[1], c[2]) }
	// spaced writes s centred on x with its baseline at y and track mm between letters.
	spaced := func(x, y, track float64, family, style string, size float64, s string) {
		pdf.SetFont(family, style, size)
		w := pdf.GetStringWidth(s) + track*float64(len(s)-1)
		pdf.RawWriteStr(fmt.Sprintf("%.3f Tc", track*k))
		pdf.Text(x-w/2, y, s)
		pdf.RawWriteStr("0 Tc")
	}
	image := func(name string, x, y, w, h float64) error {
		f, err := staticFiles.Open("static/" + name)
		if err != nil {
			return err
		}
		defer f.Close()
		opt := fpdf.ImageOptions{ImageType: "png"}
		pdf.RegisterImageOptionsReader(name, opt, f)
		pdf.ImageOptions(name, x, y, w, h, false, opt, 0, "")
		return pdf.Error()
	}

	for _, im := range artCorners {
		if err := image(im.Name, im.X, im.Y, im.W, im.H); err != nil {
			return err
		}
	}

	// The watermark: the logo up the right-hand side, faint, under everything else but the corners.
	logo, err := artworkLogo()
	if err != nil {
		return err
	}
	opt := fpdf.ImageOptions{ImageType: "png"}
	pdf.RegisterImageOptionsReader("logo-dark", opt, bytes.NewReader(logo))
	pdf.SetAlpha(artWatermarkAlpha, "Normal")
	pdf.TransformBegin()
	pdf.TransformRotate(90, 160, 150)
	pdf.ImageOptions("logo-dark", 85, 150-artWatermarkH/2, artWatermarkW, artWatermarkH, false, opt, 0, "")
	pdf.TransformEnd()
	pdf.SetAlpha(1, "Normal")

	// Right of centre, where the client's artwork has it, leaving the Organisation's logo room on its left.
	pdf.ImageOptions("logo-dark", 107, 17, artLogoW, 0, false, opt, 0, "")

	draw(artGold)
	for _, l := range artRules {
		pdf.SetLineWidth(l.Width)
		pdf.Line(l.X1, l.Y, l.X2, l.Y)
	}
	// The ornament under the Course title: a diamond between the rules, with a dot either side.
	const orn = certOrnamentY
	fill(artGold)
	pdf.Polygon([]fpdf.PointType{{X: certMid, Y: orn - 1.8}, {X: certMid + 2.6, Y: orn}, {X: certMid, Y: orn + 1.8}, {X: certMid - 2.6, Y: orn}}, "F")
	pdf.Circle(certMid-4.4, orn, .55, "F")
	pdf.Circle(certMid+4.4, orn, .55, "F")

	for _, t := range artTexts {
		ink(t.Ink)
		spaced(t.X, t.Y, t.Track, t.Font, t.Style, t.Size, t.Text)
	}
	for _, im := range artImages {
		if err := image(im.Name, im.X, im.Y, im.W, im.H); err != nil {
			return err
		}
	}
	return pdf.Error()
}

// certNameSize is the size in points the Learner's name prints at: 14, as on the sample, or smaller so a long name
// fits its line.
func certNameSize(pdf *fpdf.Fpdf, name string) float64 {
	pdf.SetFont("Times", "B", 14)
	return min(14, 14*certNameW/pdf.GetStringWidth(pdf.UnicodeTranslatorFromDescriptor("")(name)))
}

// badgeCutouts are the PCC badges as the Certificate prints them, PNGs keyed by static file name: each JPEG with the
// flat grey it was shot on made transparent, so the badge sits on the paper with no box round it.
var badgeCutouts = sync.OnceValues(func() (map[string][]byte, error) {
	names, err := fs.Glob(staticFiles, "static/pcc-*.jpg")
	if err != nil {
		return nil, err
	}
	cut := map[string][]byte{}
	for _, name := range names {
		f, err := staticFiles.Open(name)
		if err != nil {
			return nil, err
		}
		img, err := jpeg.Decode(f)
		f.Close()
		if err != nil {
			return nil, err
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, cutout(img)); err != nil {
			return nil, err
		}
		cut[strings.TrimPrefix(name, "static/")] = buf.Bytes()
	}
	return cut, nil
})

// cutout makes a badge's grey surround transparent: the light, colourless pixels reachable from its edges, so the
// white panel inside the shield's gold rim stays. Each is unmixed from the grey (GIMP's colour to alpha), so the
// shield's soft shadow and the anti-aliased edges of the label keep their shading.
func cutout(img image.Image) *image.NRGBA {
	const grey = 252
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Rect, img, b.Min, draw.Src)
	seen := make([]bool, w*h)
	var stack []int
	for x := range w {
		stack = append(stack, x, (h-1)*w+x)
	}
	for y := range h {
		stack = append(stack, y*w, y*w+w-1)
	}
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		p := out.Pix[i*4 : i*4+4]
		lo, hi := min(p[0], p[1], p[2]), max(p[0], p[1], p[2])
		if seen[i] || lo < 120 || hi-lo > 40 {
			continue
		}
		seen[i] = true
		x, y := i%w, i/w
		a := float64(grey-min(int(lo), grey)) / grey
		if min(x, y, w-1-x, h-1-y) < 4 {
			a = 0 // the grey frame line round the edge of some badge files
		}
		for c := range 3 {
			if a > 0 {
				p[c] = uint8(max(0, min(255, (float64(p[c])-grey*(1-a))/a)))
			}
		}
		p[3] = uint8(a * 255)
		if x > 0 {
			stack = append(stack, i-1)
		}
		if x < w-1 {
			stack = append(stack, i+1)
		}
		if i >= w {
			stack = append(stack, i-w)
		}
		if i < (h-1)*w {
			stack = append(stack, i+w)
		}
	}
	return out
}

// certLine is one line of a Course title as the Certificate prints it: its text and baseline, in mm.
type certLine struct {
	Text string
	Y    float64
}

// wrapWords sets words in lines that each fit, as fits judges, breaking a word wider than a line where it reaches the
// line's edge.
func wrapWords(words []string, fits func(string) bool) (texts []string) {
	for _, w := range words {
		if n := len(texts); n > 0 && fits(texts[n-1]+" "+w) {
			texts[n-1] += " " + w
			continue
		}
		for !fits(w) {
			r := []rune(w)
			i := 1
			for i < len(r) && fits(string(r[:i+1])) {
				i++
			}
			texts, w = append(texts, string(r[:i])), string(r[i:])
		}
		texts = append(texts, w)
	}
	return texts
}

// certTitleLines wraps a Course title for the Certificate's title box at the largest size, down to 8 pt, whose lines
// fit it (below that a title overflows the box), and centres the lines in the box. size is in points.
func certTitleLines(pdf *fpdf.Fpdf, title string) (size float64, lines []certLine) {
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	words := strings.Fields(title)
	fits := func(s string) bool { return pdf.GetStringWidth(tr(s)) <= certTitleW }
	var texts []string
	for size = 16; ; size-- {
		pdf.SetFont("Times", "B", size)
		texts = wrapWords(words, fits)
		if size <= 8 || float64(len(texts))*size*0.45 <= certTitleH {
			break
		}
	}
	lineH := size * 0.45 // 1.27 times the font size, in mm
	top := certTitleY + (certTitleH-float64(len(texts))*lineH)/2
	for i, t := range texts {
		lines = append(lines, certLine{Text: t, Y: top + float64(i)*lineH + size*0.3})
	}
	return size, lines
}

// certPreview is what the certificate-preview template draws: the artwork with a name, a Course title and a PCC
// badge, never an IC. Number and Issued are set only for an issued Certificate.
type certPreview struct {
	Name, Badge    string
	Title          []certLine
	NameSize       float64 // in mm
	TitleSize      float64 // in mm
	Number, Issued string
	OrgLogo        string // the address of the Organisation's logo, drawn in certLogo's box, or "" for none
	ID             string // prefixes the SVG's own ids, so several previews on one page keep theirs apart
	OnDesign       *designPreview
}

// designPreview is a Certificate on a Design as the preview draws it: the Design's artwork and the details fitted as the
// PDF fits them (placeDetails).
type designPreview struct {
	ArtworkURL string
	Details    []placedDetail
}

// newCertPreview is the template function certPreview: the preview of a Certificate for name on the Course titled title
// with the PCC badge static file badge ("" for none), with the Organisation's logo at the address logo ("" for none).
func newCertPreview(name, title, badge, logo string) certPreview {
	pdf := fpdf.New("P", "mm", "A4", "")
	name = strings.ToUpper(name) // the Certificate prints the name in capitals, as the sample does; the stored name is as typed
	size, lines := certTitleLines(pdf, title)
	return certPreview{Name: name, Badge: badge, Title: lines, NameSize: ptMM(certNameSize(pdf, name)),
		TitleSize: ptMM(size), OrgLogo: logo, ID: "cert-art"}
}

// Preview is the Certificate's preview, as issued, with the logo it copied at issue. On a Design it draws the Design's
// artwork and details where the PDF prints them, and never the IC.
func (c certificate) Preview() certPreview {
	if c.Design != nil {
		return certPreview{Badge: c.Badge(), OrgLogo: certLogoURL(c.LogoKey), ID: "cert-art-" + c.ID, OnDesign: &designPreview{
			ArtworkURL: fmt.Sprintf("/certificate-designs/%d/artwork", c.Design.ID),
			Details:    placeDetails(fpdf.New("P", "mm", "A4", ""), c, *c.Design, "ic"),
		}}
	}
	p := newCertPreview(c.LearnerName, c.CourseTitle, c.Badge(), certLogoURL(c.LogoKey))
	p.Number, p.Issued = c.Number(), certIssuedOn+c.IssuedIn("en")
	p.ID = "cert-art-" + c.ID
	return p
}

// certPlaces are where the details print, in mm, and their sizes in mm, for the preview: certificatePDF's layout.
type certPlaces struct {
	NumberX, NumberY, NumberSize, QRX, QRY, QR, NameY, TitleX    float64
	BadgeX, BadgeY, BadgeW, BadgeH, IssuedX, IssuedY, IssuedSize float64
	LabelY, LabelSize, LogoX, LogoY, LogoW, LogoH                float64
	Label                                                        string
}

// At is where the preview draws the details, as certificatePDF prints them.
func (certPreview) At() certPlaces {
	return certPlaces{certNumberX, certNumberY, ptMM(certNumberPt), certQRX, certQRY, certQR, certNameY,
		certTitleX + certTitleW/2, certBadgeX, certBadgeY, certBadgeW, certBadgeH, certIssuedX, certIssuedY, ptMM(certIssuedPt),
		certLabelY, ptMM(certLabelPt), certLogoX, certLogoY, certLogoW, certLogoH, certNumberLabel}
}

// artLogoPlace is the CAVE logo's sizes in mm for the preview: the header's and the watermark's, with its opacity.
type artLogoPlace struct{ W, H, MarkW, MarkH, MarkY, MarkAlpha float64 }

// Logo is where the preview draws the CAVE logo, as drawArtwork does.
func (certPreview) Logo() artLogoPlace {
	return artLogoPlace{artLogoW, artLogoW * artLogoPxH / artLogoPxW, artWatermarkW, artWatermarkH, 150 - artWatermarkH/2, artWatermarkAlpha}
}

// Palette is the print palette, for the preview to draw in.
func (certPreview) Palette() template.CSS { return certPalette }

// Corners, Texts, Rules and Images are the built-in artwork's, for the preview to draw.
func (certPreview) Corners() []artImage { return artCorners }
func (certPreview) Texts() []artText    { return artTexts }
func (certPreview) Rules() []artRule    { return artRules }
func (certPreview) Images() []artImage  { return artImages }
