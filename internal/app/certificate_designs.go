package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"strconv"
	"strings"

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
}

// placement is where a detail prints: its centre in mm from the top left of the A4 page, and for text its size in
// points and the width in mm it shrinks to fit.
type placement struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Size  float64 `json:"size"`
	Width float64 `json:"width"`
}

// placements are a Design's placements by detail.
type placements map[string]placement

// designDetails are the details a Design can place. The set is fixed here; a stored key outside it is refused.
var designDetails = []string{"name"}

// parsePlacements reads a Design's stored placements, refusing a detail that is not one of designDetails.
func parsePlacements(raw []byte) (placements, error) {
	var p placements
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("read placements: %w", err)
	}
	for k := range p {
		known := false
		for _, d := range designDetails {
			known = known || k == d
		}
		if !known {
			return nil, fmt.Errorf("read placements: unknown detail %q", k)
		}
	}
	return p, nil
}

// Artwork limits and a placement's bounds. A4 portrait is 210 by 297 mm; artwork within 2% of that ratio is accepted,
// since exports round their pixels.
const (
	a4W, a4H     = 210.0, 297.0
	a4Tolerance  = 0.02
	timesBoldCap = 0.676 // Times Bold's capital height as a fraction of its size, to centre a name on its point
)

// designForm is the Design form as typed, so a refused form shows again as it was sent.
type designForm struct {
	Lang              string
	Name              string
	X, Y, Size, Width string
	Placement         placement // the name's placement once the form is valid
}

// defaultNamePlacement is where a new Design puts the name: across the middle of the page, large.
var defaultNamePlacement = placement{X: a4W / 2, Y: a4H / 2, Size: 28, Width: 160}

func formatMM(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// newDesignForm is the Design form filled with d's values, or with the defaults for a new one.
func newDesignForm(lang string, d *certificateDesign) designForm {
	f := designForm{Lang: lang}
	p := defaultNamePlacement
	if d != nil {
		f.Name, p = d.Name, d.Placements["name"]
	}
	f.X, f.Y, f.Size, f.Width = formatMM(p.X), formatMM(p.Y), formatMM(p.Size), formatMM(p.Width)
	return f
}

// designFormFrom reads the Design form's name and the name's placement. msg is the first problem, in lang.
func designFormFrom(r *http.Request, lang string) (f designForm, msg string) {
	f = designForm{Lang: lang, Name: strings.TrimSpace(r.FormValue("name"))}
	num := func(field string, def float64, lo, hi float64, shown *string) (float64, bool) {
		*shown = strings.TrimSpace(r.FormValue(field))
		if *shown == "" {
			*shown = formatMM(def)
			return def, true
		}
		v, err := strconv.ParseFloat(*shown, 64)
		return v, err == nil && v >= lo && v <= hi
	}
	d := defaultNamePlacement
	var okX, okY, okSize, okWidth bool
	f.Placement.X, okX = num("name_x", d.X, 0, a4W, &f.X)
	f.Placement.Y, okY = num("name_y", d.Y, 0, a4H, &f.Y)
	f.Placement.Size, okSize = num("name_size", d.Size, 6, 72, &f.Size)
	f.Placement.Width, okWidth = num("name_width", d.Width, 10, a4W, &f.Width)
	switch {
	case f.Name == "" || len(f.Name) > 200:
		msg = text.T(lang, "design.err.name")
	case !(okX && okY && okSize && okWidth):
		msg = text.T(lang, "design.err.placement")
	}
	return f, msg
}

const designColumns = `id, organisation_id, name, artwork_key, date_language, placements`

func scanDesign(row interface{ Scan(...any) error }) (certificateDesign, error) {
	var d certificateDesign
	var raw []byte
	if err := row.Scan(&d.ID, &d.OrganisationID, &d.Name, &d.ArtworkKey, &d.DateLanguage, &raw); err != nil {
		return d, err
	}
	var err error
	d.Placements, err = parsePlacements(raw)
	return d, err
}

// designsOf lists an Organisation's Designs, by name.
func (a *App) designsOf(ctx context.Context, orgID int64) ([]certificateDesign, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT `+designColumns+` FROM certificate_designs WHERE organisation_id = $1 ORDER BY lower(name), id`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []certificateDesign
	for rows.Next() {
		d, err := scanDesign(rows)
		if err != nil {
			return nil, err
		}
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
		p.Designs, err = a.designsOf(r.Context(), o.ID)
	}
	return p, err
}

type designFormPage struct {
	pageBase
	Organisation organisation
	Design       certificateDesign
	Form         designForm
	InUse        bool // a Certificate carries the Design, so the page says so in place of the form
}

// designInUse refuses a change to d when a Certificate carries it (ADR 0034): it writes the Design page saying so, with
// status, and returns true.
func (a *App) designInUse(w http.ResponseWriter, r *http.Request, o organisation, d certificateDesign, lang string, status int) (bool, error) {
	var used bool
	err := a.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM certificates WHERE design_id = $1)`, d.ID).Scan(&used)
	if err != nil || !used {
		return false, err
	}
	a.render(w, r, status, "design_form", &designFormPage{pageBase: pageBase{Error: text.T(lang, "design.err.in-use")}, Organisation: o, Design: d, InUse: true})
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
	a.render(w, r, http.StatusOK, "design_form", &designFormPage{Organisation: o, Design: d, Form: newDesignForm(lang, &d)})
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
			a.render(w, r, status, "design_form", &designFormPage{pageBase: pageBase{Error: msg}, Organisation: o, Design: *existing, Form: form})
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
	raw, err := json.Marshal(placements{"name": form.Placement})
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if existing == nil {
		_, err = a.db.ExecContext(r.Context(), `INSERT INTO certificate_designs (organisation_id, name, artwork_key, placements) VALUES ($1, $2, $3, $4)`,
			o.ID, form.Name, key, raw)
	} else {
		_, err = a.db.ExecContext(r.Context(), `UPDATE certificate_designs SET name = $2, artwork_key = COALESCE(NULLIF($3, ''), artwork_key), placements = $4 WHERE id = $1`,
			existing.ID, form.Name, key, raw)
	}
	if err != nil {
		if key != "" {
			_ = a.store.Delete(r.Context(), key)
		}
		a.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/organisations/"+strconv.FormatInt(o.ID, 10)+"/edit", http.StatusSeeOther)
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

// drawOnDesign adds the page of Certificate c to pdf: the Design's artwork as the full page, then the Learner's name
// in capitals centred on its placement, shrunk to fit its width. CAVELMS prints nothing else on a Design.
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
	n := d.Placements["name"]
	name := strings.ToUpper(c.LearnerName)
	pdf.SetFont("Times", "B", n.Size)
	size := min(n.Size, n.Size*n.Width/pdf.GetStringWidth(tr(name)))
	pdf.SetTextColor(0, 0, 0)
	centred(n.X, n.Y+timesBoldCap*size*25.4/72/2, "Times", "B", size, name) // Y is the middle of the capitals

	if c.Revoked {
		pdf.SetFillColor(255, 255, 255)
		pdf.Rect(0, pageH/2-14, pageW, 28, "F") // across the middle, wherever the artwork puts its heading
		pdf.SetTextColor(200, 0, 0)
		centred(pageW/2, pageH/2+2, "Helvetica", "B", 40, certRevoked)
		centred(pageW/2, pageH/2+10, "Helvetica", "B", 12, certRevokedNote)
	}
	return pdf.Error()
}
