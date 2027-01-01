package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/text"
	"github.com/go-pdf/fpdf"
)

// certificateDesign is an Organisation's own Certificate artwork and where the Certificate's details print on it
// (ADR 0034). Without a Design a Certificate is CAVELMS's own.
type certificateDesign struct {
	ID               int64
	OrganisationID   int64
	OrganisationName string // only when listed for a Course's picker
	Name             string
	ArtworkKey       string
	DateLanguage     string // "ms" or "en"
	Placements       placements
	IsDefault        bool // the Organisation's default Design
	Retired          bool // no Course can pick it, and it is no default
	Certificates     int  // how many Certificates carry it, only when listed on its page
}

// placement is where a detail prints and how. Its centre is in mm from the top left of the A4 page. A text detail
// has a font ("serif" is Times, "sans" Helvetica), a Size in points, Bold, a Color as #rrggbb and the Width in mm it
// shrinks to fit. An image detail (logo, badge, QR code) has a square box whose side is Size in mm.
type placement struct {
	On    bool    `json:"on"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Size  float64 `json:"size"`
	Width float64 `json:"width,omitempty"`
	Font  string  `json:"font,omitempty"`
	Bold  bool    `json:"bold,omitempty"`
	Color string  `json:"color,omitempty"`
}

// placements are a Design's placements by detail.
type placements map[string]placement

// detailSpec is a detail a Design can place: its key in the placements and the form's fields, the catalog key of its
// label, whether it is an image, and where and how a new Design places it, roughly where CAVELMS's own design does.
type detailSpec struct {
	Key, Label string
	Image      bool
	Default    placement
}

// designDetails are the details a Design can place, in the order the form lists them and the Certificate prints them.
// The set is fixed here; a stored key outside it is refused. The name alone is on in a new Design.
var designDetails = []detailSpec{
	{"name", "design.detail.name", false, placement{On: true, X: a4W / 2, Y: a4H / 2, Size: 28, Width: 160, Font: "serif", Bold: true, Color: "#000000"}},
	{"ic", "design.detail.ic", false, placement{X: a4W / 2, Y: 132, Size: 12, Width: 100, Font: "serif", Color: "#000000"}},
	{"title", "design.detail.title", false, placement{X: a4W / 2, Y: 150, Size: 16, Width: 150, Font: "serif", Bold: true, Color: "#000000"}},
	{"dates", "design.detail.dates", false, placement{X: a4W / 2, Y: 162, Size: 12, Width: 150, Font: "serif", Color: "#000000"}},
	{"venue", "design.detail.venue", false, placement{X: a4W / 2, Y: 172, Size: 12, Width: 150, Font: "serif", Color: "#000000"}},
	{"logo", "design.detail.logo", true, placement{X: a4W / 2, Y: 40, Size: 30}},
	{"badge", "design.detail.badge", true, placement{X: 40, Y: 250, Size: 30}},
	{"number", "design.detail.number", false, placement{X: a4W / 2, Y: 285, Size: 10, Width: 80, Font: "sans", Color: "#000000"}},
	{"qr", "design.detail.qr", true, placement{X: 175, Y: 255, Size: 25}},
	{"issued", "design.detail.issued", false, placement{X: 60, Y: 270, Size: 10, Width: 80, Font: "sans", Color: "#000000"}},
}

func detailNamed(key string) (detailSpec, bool) {
	for _, d := range designDetails {
		if d.Key == key {
			return d, true
		}
	}
	return detailSpec{}, false
}

// parsePlacements reads a Design's stored placements, refusing a detail that is not one of designDetails. The first
// Designs stored only the name, with no switch or style: that placement is on and prints in Times Bold, black, as it
// always did, and a detail without a Font takes its defaults.
func parsePlacements(raw []byte) (placements, error) {
	var p placements
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("read placements: %w", err)
	}
	for k, v := range p {
		spec, ok := detailNamed(k)
		if !ok {
			return nil, fmt.Errorf("read placements: unknown detail %q", k)
		}
		if v.Font == "" && !spec.Image {
			v.On = v.On || k == "name"
			v.Font, v.Bold, v.Color = spec.Default.Font, spec.Default.Bold, spec.Default.Color
			p[k] = v
		}
	}
	return p, nil
}

// Artwork limits and a placement's bounds. A4 portrait is 210 by 297 mm; artwork within 2% of that ratio is accepted,
// since exports round their pixels.
const (
	a4W, a4H     = 210.0, 297.0
	a4Tolerance  = 0.02
	serifCap     = 0.676 // Times' capital height as a fraction of its size, to centre text on its point
	sansCap      = 0.718 // Helvetica's
	lineHeightMM = 0.45  // a line of text is 1.27 times its size in points, in mm per point
)

// detailForm is one detail's part of the Design form as typed.
type detailForm struct {
	detailSpec
	On, Bold                       bool
	X, Y, Size, Width, Font, Color string
}

// designForm is the Design form as typed, so a refused form shows again as it was sent.
type designForm struct {
	Lang         string
	Name         string
	DateLanguage string
	Details      []detailForm
	Placements   placements // the Design's placements once the form is valid
}

func formatMM(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// detailFormOf is spec's part of the form filled with p.
func detailFormOf(spec detailSpec, p placement) detailForm {
	f := detailForm{detailSpec: spec, On: p.On, Bold: p.Bold, X: formatMM(p.X), Y: formatMM(p.Y), Size: formatMM(p.Size), Font: p.Font, Color: p.Color}
	if !spec.Image {
		f.Width = formatMM(p.Width)
	}
	return f
}

// newDesignForm is the Design form filled with d's values, or with the defaults for a new one.
func newDesignForm(lang string, d *certificateDesign) designForm {
	f := designForm{Lang: lang, DateLanguage: "ms"}
	if d != nil {
		f.Name, f.DateLanguage = d.Name, d.DateLanguage
	}
	for _, spec := range designDetails {
		p := spec.Default
		if d != nil {
			p = placement{X: p.X, Y: p.Y, Size: p.Size, Width: p.Width, Font: p.Font, Color: p.Color} // off, unless d has it
			if stored, ok := d.Placements[spec.Key]; ok {
				p = stored
			}
		}
		f.Details = append(f.Details, detailFormOf(spec, p))
	}
	return f
}

var hexColour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// designFormFrom reads the Design form: its name, date language and each detail's placement. msg is the first
// problem, in lang.
func designFormFrom(r *http.Request, lang string) (f designForm, msg string) {
	f = designForm{Lang: lang, Name: strings.TrimSpace(r.FormValue("name")), DateLanguage: r.FormValue("date_language"), Placements: placements{}}
	problem := func(key string, args ...any) {
		if msg == "" {
			msg = text.T(lang, key, args...)
		}
	}
	if f.DateLanguage == "" {
		f.DateLanguage = "ms"
	}
	if f.DateLanguage != "ms" && f.DateLanguage != "en" {
		problem("design.err.date-language")
	}
	if f.Name == "" || len(f.Name) > 200 {
		problem("design.err.name")
	}
	for field := range r.Form { // a field for a detail a Design cannot place, such as venue_x
		for _, suffix := range []string{"_on", "_x", "_y", "_size", "_width", "_font", "_bold", "_color"} {
			if key, ok := strings.CutSuffix(field, suffix); ok {
				if _, known := detailNamed(key); !known {
					problem("design.err.detail", key)
				}
			}
		}
	}
	for _, spec := range designDetails {
		label := text.T(lang, spec.Label)
		num := func(field string, def float64, lo, hi float64, shown *string) float64 {
			*shown = strings.TrimSpace(r.FormValue(spec.Key + "_" + field))
			if *shown == "" {
				*shown = formatMM(def)
				return def
			}
			v, err := strconv.ParseFloat(*shown, 64)
			if err != nil || v < lo || v > hi {
				problem("design.err.placement", label)
			}
			return v
		}
		d := spec.Default
		df := detailForm{detailSpec: spec, On: r.FormValue(spec.Key+"_on") != "", Bold: r.FormValue(spec.Key+"_bold") != ""}
		p := placement{On: df.On, Bold: df.Bold}
		p.X = num("x", d.X, 0, a4W, &df.X)
		p.Y = num("y", d.Y, 0, a4H, &df.Y)
		if spec.Image {
			p.Size = num("size", d.Size, 5, 150, &df.Size)
		} else {
			p.Size = num("size", d.Size, 6, 72, &df.Size)
			p.Width = num("width", d.Width, 10, a4W, &df.Width)
			df.Font, df.Color = strings.TrimSpace(r.FormValue(spec.Key+"_font")), strings.TrimSpace(r.FormValue(spec.Key+"_color"))
			if df.Font == "" {
				df.Font = d.Font
			}
			if df.Color == "" {
				df.Color = d.Color
			}
			if df.Font != "serif" && df.Font != "sans" {
				problem("design.err.font", label)
			}
			if !hexColour.MatchString(df.Color) {
				problem("design.err.color", label)
			}
			p.Font, p.Color = df.Font, strings.ToLower(df.Color)
		}
		f.Details = append(f.Details, df)
		f.Placements[spec.Key] = p
	}
	return f, msg
}

const designColumns = `id, organisation_id, name, artwork_key, date_language, placements, is_default, retired`

func scanDesign(row interface{ Scan(...any) error }, extra ...any) (certificateDesign, error) {
	var d certificateDesign
	var raw []byte
	if err := row.Scan(append([]any{&d.ID, &d.OrganisationID, &d.Name, &d.ArtworkKey, &d.DateLanguage, &raw, &d.IsDefault, &d.Retired}, extra...)...); err != nil {
		return d, err
	}
	var err error
	d.Placements, err = parsePlacements(raw)
	return d, err
}

// designsOf lists an Organisation's Designs, by name, with their flags and how many Certificates carry each.
func (a *App) designsOf(ctx context.Context, orgID int64) ([]certificateDesign, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT `+designColumns+`,
		(SELECT count(*) FROM certificates c WHERE c.design_id = certificate_designs.id)
		FROM certificate_designs WHERE organisation_id = $1 ORDER BY lower(name), id`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []certificateDesign
	for rows.Next() {
		var certificates int
		d, err := scanDesign(rows, &certificates)
		if err != nil {
			return nil, err
		}
		d.Certificates = certificates
		list = append(list, d)
	}
	return list, rows.Err()
}

// designChoices are the Designs a Course's form offers: its Organisation's, or with no Organisation yet, every
// Organisation's, named by it. A retired Design is only offered to the Course that already has it.
func (a *App) designChoices(ctx context.Context, c course) ([]certificateDesign, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT d.id, d.organisation_id, o.name, d.name FROM certificate_designs d
		JOIN organisations o ON o.id = d.organisation_id
		WHERE ($1 = 0 OR d.organisation_id = $1) AND (NOT d.retired OR d.id = $2)
		ORDER BY lower(o.name), lower(d.name), d.id`, c.OrganisationID, c.DesignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []certificateDesign
	for rows.Next() {
		var d certificateDesign
		if err := rows.Scan(&d.ID, &d.OrganisationID, &d.OrganisationName, &d.Name); err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

// designProblem is why the Course's Design may not be saved, in lang, "" when it may: a Design must be one of the
// Course's own Organisation's.
func (a *App) designProblem(ctx context.Context, lang string, c course) (string, error) {
	if c.DesignID == 0 {
		return "", nil
	}
	var ok bool
	err := a.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM certificate_designs WHERE id = $1 AND organisation_id = $2)`,
		c.DesignID, c.OrganisationID).Scan(&ok)
	if err != nil || ok {
		return "", err
	}
	return text.T(lang, "adm.courses.err.design"), nil
}

// certificateDesignByID loads one Design; sql.ErrNoRows when there is none.
func (a *App) certificateDesignByID(ctx context.Context, id int64) (certificateDesign, error) {
	return scanDesign(a.db.QueryRowContext(ctx, `SELECT `+designColumns+` FROM certificate_designs WHERE id = $1`, id))
}

// designFor loads the Design named by the {did} path value of Organisation o. When there is none it writes the Not
// found page and returns false.
func (a *App) designFor(w http.ResponseWriter, r *http.Request, o organisation) (certificateDesign, bool) {
	var d certificateDesign
	id, err := strconv.ParseInt(r.PathValue("did"), 10, 64)
	if err == nil {
		d, err = scanDesign(a.db.QueryRowContext(r.Context(), `SELECT `+designColumns+` FROM certificate_designs WHERE id = $1 AND organisation_id = $2`, id, o.ID))
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			a.serverError(w, r, err)
			return d, false
		}
	}
	if err != nil {
		a.adminNotFound(w, r, "design.not-found.title", "design.not-found")
		return d, false
	}
	return d, true
}

// organisationPage is the Organisation form with its Designs and the Add Design form, shown with error when not "".
func (a *App) organisationPage(r *http.Request, o organisation, add designForm, errMsg string) (*organisationFormPage, error) {
	p := &organisationFormPage{pageBase: pageBase{Error: errMsg}, Organisation: o, NewDesign: add}
	var err error
	if o.ID != 0 {
		if p.Designs, err = a.designsOf(r.Context(), o.ID); err != nil {
			return p, err
		}
		var lang string
		if lang, err = a.language(r); err != nil {
			return p, err
		}
		p.People, err = a.peopleSection(r, lang, `g.organisation_id = $1`, o.ID, invitation{}, "")
		p.People.Action = "/admin/organisations/" + strconv.FormatInt(o.ID, 10) + "/representatives"
	}
	return p, err
}

type designFormPage struct {
	pageBase
	Organisation organisation
	Design       certificateDesign
	Form         designForm
	InUse        bool         // a Certificate carries the Design, so the page says so in place of the form
	Boxes        []previewBox // the editor's boxes on the artwork, one for each detail, movable unless InUse
}

// designInUse refuses a change to d when a Certificate carries it (ADR 0034): it writes the Design page saying so, with
// status, and returns true.
func (a *App) designInUse(w http.ResponseWriter, r *http.Request, o organisation, d certificateDesign, lang string, status int) (bool, error) {
	var used bool
	err := a.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM certificates WHERE design_id = $1)`, d.ID).Scan(&used)
	if err != nil || !used {
		return false, err
	}
	locked := newDesignForm(lang, &d)
	a.render(w, r, status, "design_form", &designFormPage{pageBase: pageBase{Error: text.T(lang, "design.err.in-use")}, Organisation: o, Design: d, InUse: true, Boxes: previewBoxes(lang, o, locked, false)})
	return true, nil
}

func (a *App) editDesignForm(w http.ResponseWriter, r *http.Request) {
	o, ok := a.organisationFor(w, r)
	if !ok {
		return
	}
	d, ok := a.designFor(w, r, o)
	if !ok {
		return
	}
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if used, err := a.designInUse(w, r, o, d, lang, http.StatusOK); used || err != nil {
		if err != nil {
			a.serverError(w, r, err)
		}
		return
	}
	form := newDesignForm(lang, &d)
	a.render(w, r, http.StatusOK, "design_form", &designFormPage{Organisation: o, Design: d, Form: form, Boxes: previewBoxes(lang, o, form, true)})
}

func (a *App) createDesign(w http.ResponseWriter, r *http.Request) {
	if o, ok := a.organisationFor(w, r); ok {
		a.saveDesign(w, r, o, nil)
	}
}

func (a *App) updateDesign(w http.ResponseWriter, r *http.Request) {
	o, ok := a.organisationFor(w, r)
	if !ok {
		return
	}
	d, ok := a.designFor(w, r, o)
	if !ok {
		return
	}
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if used, err := a.designInUse(w, r, o, d, lang, http.StatusConflict); used || err != nil {
		if err != nil {
			a.serverError(w, r, err)
		}
		return
	}
	a.saveDesign(w, r, o, &d)
}

// saveDesign reads the Design form and adds the Design to o, or changes existing. A new Design needs artwork; a new
// artwork is stored as a new file and the old one kept, as the Certificates drawn with it need it.
func (a *App) saveDesign(w http.ResponseWriter, r *http.Request, o organisation, existing *certificateDesign) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	form := newDesignForm(lang, existing)
	fail := func(status int, msg string) {
		if existing != nil {
			a.render(w, r, status, "design_form", &designFormPage{pageBase: pageBase{Error: msg}, Organisation: o, Design: *existing, Form: form, Boxes: previewBoxes(lang, o, form, true)})
			return
		}
		p, err := a.organisationPage(r, o, form, msg)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		a.render(w, r, status, "organisation_form", p)
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxCertificateImage+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			fail(http.StatusRequestEntityTooLarge, text.T(lang, "adm.certs.err.too-large"))
			return
		}
		fail(http.StatusBadRequest, text.T(lang, "design.err.unread"))
		return
	}
	defer r.MultipartForm.RemoveAll()
	form, msg := designFormFrom(r, lang)
	if msg != "" {
		fail(http.StatusUnprocessableEntity, msg)
		return
	}
	key, msg, err := a.saveCertificateImage(r, lang, "artwork")
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if msg != "" {
		fail(http.StatusUnprocessableEntity, msg)
		return
	}
	if key == "" && existing == nil {
		fail(http.StatusUnprocessableEntity, text.T(lang, "design.err.artwork"))
		return
	}
	raw, err := json.Marshal(form.Placements)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	next := organisationEditPath(o)
	if existing == nil {
		var id int64
		err = a.db.QueryRowContext(r.Context(), `INSERT INTO certificate_designs (organisation_id, name, artwork_key, placements, date_language) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			o.ID, form.Name, key, raw, form.DateLanguage).Scan(&id)
		next = "/admin/organisations/" + strconv.FormatInt(o.ID, 10) + "/designs/" + strconv.FormatInt(id, 10) + "/edit" // to place the details by dragging
	} else {
		_, err = a.db.ExecContext(r.Context(), `UPDATE certificate_designs SET name = $2, artwork_key = COALESCE(NULLIF($3, ''), artwork_key), placements = $4, date_language = $5 WHERE id = $1`,
			existing.ID, form.Name, key, raw, form.DateLanguage)
	}
	if err != nil {
		if key != "" {
			_ = a.store.Delete(r.Context(), key)
		}
		a.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// isA4Portrait reports whether the image in f is A4 portrait, to within a4Tolerance of its ratio. One it cannot read
// is not refused here: the type check has already passed it.
func isA4Portrait(f io.Reader) bool {
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return true
	}
	ratio := float64(cfg.Height) / float64(cfg.Width)
	want := a4H / a4W
	return ratio > want*(1-a4Tolerance) && ratio < want*(1+a4Tolerance)
}

// detailText is what the text detail key prints for c, "" for nothing. Dates are written in lang.
func detailText(key string, c certificate, lang string) string {
	switch key {
	case "name":
		return strings.ToUpper(c.LearnerName) // in capitals, as CAVELMS's own design prints it
	case "ic":
		if c.LearnerIC != "" {
			return formatIC(c.LearnerIC)
		}
	case "title":
		return c.CourseTitle
	case "dates":
		return courseDates(lang, c.CourseStart, c.CourseEnd)
	case "venue":
		return c.Venue
	case "number":
		return c.Number()
	case "issued":
		return c.IssuedIn(lang)
	}
	return ""
}

// courseDates writes a Live Course's dates in lang as one range, as "30 November - 1 Disember 2026": the month and year
// once when both dates share them, the year once when they share only it, one date when the Course is a day long, and
// "" for a self-paced Course.
func courseDates(lang string, start, end time.Time) string {
	if start.IsZero() || end.IsZero() {
		return ""
	}
	first, last := text.Date(lang, start), text.Date(lang, end)
	switch {
	case start.Equal(end):
		return last
	case start.Year() == end.Year() && start.Month() == end.Month():
		return fmt.Sprintf("%d - %s", start.Day(), last)
	case start.Year() == end.Year():
		return strings.TrimSuffix(first, fmt.Sprintf(" %d", start.Year())) + " - " + last
	}
	return first + " - " + last
}

// fontOf is the fpdf family and style of placement p's font, and its capitals' height as a fraction of its size.
func fontOf(p placement) (family, style string, capHeight float64) {
	family, style, capHeight = "Times", "", serifCap
	if p.Font == "sans" {
		family, capHeight = "Helvetica", sansCap
	}
	if p.Bold {
		style = "B"
	}
	return family, style, capHeight
}

// fitDetailText sets s as placement p says, centred on its point and shrunk to fit its width, as the size in points
// and the lines with their baselines in mm. With wrap, s that does not fit wraps at its own size onto up to
// maxTitleLines lines, shrinking only when it needs more, the lines centred round the point together. pdf only measures: the PDF
// and the web preview both draw what this returns, so they cannot differ.
// maxTitleLines is how many lines a Course title wraps onto before it shrinks; minDetailSize is the smallest it shrinks to.
const (
	maxTitleLines = 3
	minDetailSize = 6.0
)

func fitDetailText(pdf *fpdf.Fpdf, p placement, s string, wrap bool) (size float64, lines []certLine) {
	family, style, capHeight := fontOf(p)
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	size = p.Size
	pdf.SetFont(family, style, size)
	texts := []string{s}
	if w := pdf.GetStringWidth(tr(s)); w > p.Width && !wrap {
		size = p.Size * p.Width / w
	} else if w > p.Width {
		// A title wraps at its own size onto up to maxTitleLines lines, as a long title is set on a printed
		// Certificate, and shrinks only when it needs more; at minDetailSize it takes the lines it needs.
		for ; ; size = max(minDetailSize, size-.5) {
			pdf.SetFont(family, style, size)
			texts = wrapWords(strings.Fields(s), func(l string) bool { return pdf.GetStringWidth(tr(l)) <= p.Width })
			if len(texts) <= maxTitleLines || size == minDetailSize {
				break
			}
		}
	}
	lineH := size * lineHeightMM
	for i, t := range texts {
		middle := p.Y + (float64(i)-float64(len(texts)-1)/2)*lineH
		lines = append(lines, certLine{Text: t, Y: middle + capHeight*size*25.4/72/2}) // Y is the middle of the capitals
	}
	return size, lines
}

// badgeAspect is the width of the badge files over their height (904 by 1280).
const badgeAspect = 904.0 / 1280

// placedDetail is one switched-on detail of a Certificate on a Design once fitted to its placement: a text detail's
// Size is its size in points after shrinking and its Lines are what it prints, each centred on X with its baseline Y;
// an image's Size is the side of its box in mm.
type placedDetail struct {
	Key   string
	Image bool
	placement
	Lines []certLine
}

// placeDetails fits the details of c that d switches on, in the order they print, leaving out the key skip and any
// that c has nothing to print for: no logo, no PCC Level, no IC or no Course dates. pdf only measures.
func placeDetails(pdf *fpdf.Fpdf, c certificate, d certificateDesign, skip string) []placedDetail {
	var out []placedDetail
	for _, spec := range designDetails {
		p := d.Placements[spec.Key]
		if !p.On || spec.Key == skip {
			continue
		}
		pd := placedDetail{Key: spec.Key, Image: spec.Image, placement: p}
		switch {
		case spec.Key == "logo" && c.LogoKey == "", spec.Key == "badge" && c.Badge() == "":
			continue
		case spec.Image:
		default:
			s := detailText(spec.Key, c, d.DateLanguage)
			if s == "" {
				continue
			}
			pd.Size, pd.Lines = fitDetailText(pdf, p, s, spec.Key == "title")
		}
		out = append(out, pd)
	}
	return out
}

// SizeMM is a text detail's size in mm, as the preview sets it.
func (d placedDetail) SizeMM() float64 { return ptMM(d.Size) }

// Class is the preview's CSS classes for a text detail's font and weight.
func (d placedDetail) Class() string {
	if d.Bold {
		return "cert-d-" + d.Font + " cert-d-bold"
	}
	return "cert-d-" + d.Font
}

// box is a rectangle on the page, in mm.
type box struct{ X, Y, W, H float64 }

// Box is where an image detail draws: its square of side Size centred on its point, the badge narrower to keep its
// proportions.
func (d placedDetail) Box() box {
	w := d.Size
	if d.Key == "badge" {
		w *= badgeAspect
	}
	return box{d.X - w/2, d.Y - d.Size/2, w, d.Size}
}

// QRScale is how much the preview's sketched QR code, drawn certQR wide, is enlarged to the detail's box.
func (d placedDetail) QRScale() float64 { return d.Size / certQR }

// drawText prints a text detail as placed.
func (d placedDetail) drawText(pdf *fpdf.Fpdf) {
	family, style, _ := fontOf(d.placement)
	pdf.SetTextColor(colourOf(d.Color))
	pdf.SetFont(family, style, d.Size)
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	for _, l := range d.Lines {
		s := tr(l.Text)
		pdf.Text(d.X-pdf.GetStringWidth(s)/2, l.Y, s)
	}
}

// colourOf is the red, green and blue of a #rrggbb colour, black when it is not one.
func colourOf(hex string) (r, g, b int) {
	if !hexColour.MatchString(hex) {
		return 0, 0, 0
	}
	v, _ := strconv.ParseUint(hex[1:], 16, 32)
	return int(v >> 16), int(v >> 8 & 255), int(v & 255)
}

// drawDetailImage prints the image detail key (the Organisation's logo, the PCC Level badge or the QR code) of c in the
// square box of placement p, centred on its point. The logo and badge keep their proportions inside the box; a
// Certificate with no logo, or no Level, prints none. The QR code opens the Certificate's check page.
func (a *App) drawDetailImage(pdf *fpdf.Fpdf, key string, p placement, c certificate) error {
	var name string
	var info *fpdf.ImageInfoType
	var opt fpdf.ImageOptions
	switch key {
	case "qr":
		checkURL := a.publicBaseURL + "/certificates/" + c.ID
		if err := placeQR(pdf, checkURL, p.X-p.Size/2, p.Y-p.Size/2, p.Size); err != nil {
			return err
		}
		pdf.LinkString(p.X-p.Size/2, p.Y-p.Size/2, p.Size, p.Size, checkURL)
		return pdf.Error()
	case "logo":
		if c.LogoKey == "" {
			return nil
		}
		var err error
		name = c.LogoKey
		if info, err = a.registerImage(pdf, name); err != nil {
			return err
		}
	case "badge":
		if name = c.Badge(); name == "" {
			return nil
		}
		cut, err := badgeCutouts()
		if err != nil {
			return err
		}
		opt = fpdf.ImageOptions{ImageType: "png"}
		info = pdf.RegisterImageOptionsReader(name, opt, bytes.NewReader(cut[name]))
	}
	iw, ih := info.Extent()
	scale := min(p.Size/iw, p.Size/ih)
	w, h := iw*scale, ih*scale
	pdf.ImageOptions(name, p.X-w/2, p.Y-h/2, w, h, false, opt, 0, "")
	return pdf.Error()
}

// drawOnDesign adds the page of Certificate c to pdf: the Design's artwork as the full page, then each of its
// switched-on details at its placement. CAVELMS prints nothing else on a Design.
func (a *App) drawOnDesign(pdf *fpdf.Fpdf, c certificate, d certificateDesign) error {
	pdf.AddPage()
	pageW, pageH := pdf.GetPageSize()
	if err := a.placeImage(pdf, d.ArtworkKey, 0, 0, pageW, pageH); err != nil {
		return err
	}
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	centred := func(x, y float64, family, style string, size float64, s string) {
		pdf.SetFont(family, style, size)
		s = tr(s)
		pdf.Text(x-pdf.GetStringWidth(s)/2, y, s)
	}
	for _, pd := range placeDetails(pdf, c, d, "") {
		if !pd.Image {
			pd.drawText(pdf)
		} else if err := a.drawDetailImage(pdf, pd.Key, pd.placement, c); err != nil {
			return err
		}
	}

	if c.Revoked {
		pdf.SetFillColor(255, 255, 255)
		pdf.Rect(0, pageH/2-14, pageW, 28, "F") // across the middle, wherever the artwork puts its heading
		pdf.SetTextColor(200, 0, 0)
		centred(pageW/2, pageH/2+2, "Helvetica", "B", 40, certRevoked)
		centred(pageW/2, pageH/2+10, "Helvetica", "B", 12, certRevokedNote)
	}
	return pdf.Error()
}
