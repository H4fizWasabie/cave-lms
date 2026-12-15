package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/takwim"
	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// maxPublicHolidayName is the longest name the Admin may give a public holiday, in characters.
const maxPublicHolidayName = 200

// takwimsPage is the Admin's list of school years, each with its two groups' Takwims.
type takwimsPage struct {
	pageBase
	Years []takwimYear
}

// takwimYear is one school year of the list: whether each group's Takwim is saved.
type takwimYear struct {
	Year int
	A, B bool
}

// takwimPage is one Takwim's form: what is typed (as typed, so a refused form comes back as it was) and the School weeks it gives.
type takwimPage struct {
	pageBase
	Year     int
	Group    takwim.Group
	Terms    []takwimRange
	Holidays []takwimRange
	Public   []takwimPublic
	ByTerm   []takwimTermWeeks // the School weeks by term, when there are any to show
	Unsaved  bool              // the weeks are a preview of what is typed, not of what is saved
}

// takwimRange is a term or a school holiday as typed: two dates as a date input holds them.
type takwimRange struct{ Start, End string }

// takwimPublic is a public holiday as typed, with a box for each state of the Takwim's group.
type takwimPublic struct {
	Date, Name string
	States     []takwimStateBox
}

type takwimStateBox struct {
	Key, Name string
	On        bool
}

// takwimTermWeeks is one term's School weeks, as the preview lists them.
type takwimTermWeeks struct {
	Term  int
	Weeks []takwimWeekRow
}

type takwimWeekRow struct{ Label, Start, End string }

// takwimOf reads the year and group a Takwim page is for from its address; ok is false for any other.
func takwimOf(r *http.Request) (year int, group takwim.Group, ok bool) {
	year, err := strconv.Atoi(r.PathValue("year"))
	group = takwim.Group(r.PathValue("group"))
	return year, group, err == nil && year >= 2000 && year <= 2100 && (group == takwim.GroupA || group == takwim.GroupB)
}

// adminTakwims lists the school years the Admin has a Takwim for, with this year and the next, each year with its two groups.
func (a *App) adminTakwims(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.QueryContext(r.Context(), `SELECT year, state_group FROM takwims`)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	defer rows.Close()
	byYear := map[int]*takwimYear{}
	now := a.now().In(malaysia).Year()
	for _, y := range []int{now, now + 1} {
		byYear[y] = &takwimYear{Year: y}
	}
	for rows.Next() {
		var year int
		var group string
		if err := rows.Scan(&year, &group); err != nil {
			a.serverError(w, r, err)
			return
		}
		if byYear[year] == nil {
			byYear[year] = &takwimYear{Year: year}
		}
		byYear[year].A = byYear[year].A || group == "A"
		byYear[year].B = byYear[year].B || group == "B"
	}
	if err := rows.Err(); err != nil {
		a.serverError(w, r, err)
		return
	}
	p := &takwimsPage{}
	for _, y := range byYear {
		p.Years = append(p.Years, *y)
	}
	slices.SortFunc(p.Years, func(x, y takwimYear) int { return y.Year - x.Year })
	a.render(w, r, http.StatusOK, "admin_takwims", p)
}

// takwimForm shows a Takwim to edit: what is saved, or empty rows to fill in, with the School weeks it gives.
func (a *App) takwimForm(w http.ResponseWriter, r *http.Request) {
	year, group, ok := takwimOf(r)
	if !ok {
		a.adminNotFound(w, r, "takwim.not-found.title", "takwim.not-found")
		return
	}
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	t, saved, err := a.loadTakwim(r.Context(), year, group)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	p := takwimPageOf(t)
	if saved {
		p.addWeeks(lang, t)
	}
	if r.URL.Query().Has("saved") {
		p.Message = text.T(lang, "admin.common.saved")
	}
	p.fillBlankRows()
	a.render(w, r, http.StatusOK, "admin_takwim", p)
}

// takwimPageOf is the form for t.
func takwimPageOf(t takwim.Takwim) *takwimPage {
	p, group := &takwimPage{Year: t.Year, Group: t.Group}, t.Group
	for _, r := range t.Terms {
		p.Terms = append(p.Terms, takwimRange{r.Start.Format(time.DateOnly), r.End.Format(time.DateOnly)})
	}
	for _, r := range t.Holidays {
		p.Holidays = append(p.Holidays, takwimRange{r.Start.Format(time.DateOnly), r.End.Format(time.DateOnly)})
	}
	for _, h := range t.Public {
		row := takwimPublic{Date: h.Date.Format(time.DateOnly), Name: h.Name}
		for _, s := range takwim.StatesOf(group) {
			row.States = append(row.States, takwimStateBox{s.Key, s.Name, slices.Contains(h.States, s.Key)})
		}
		p.Public = append(p.Public, row)
	}
	return p
}

// blankPublic is a public holiday row with nothing typed and every state of the group ticked, as most holidays are national.
func blankPublic(group takwim.Group) takwimPublic {
	row := takwimPublic{}
	for _, s := range takwim.StatesOf(group) {
		row.States = append(row.States, takwimStateBox{s.Key, s.Name, true})
	}
	return row
}

// addWeeks lists the School weeks of t on the page, by term.
func (p *takwimPage) addWeeks(lang string, t takwim.Takwim) {
	p.ByTerm = nil
	for _, w := range takwim.Weeks(t) {
		if len(p.ByTerm) == 0 || p.ByTerm[len(p.ByTerm)-1].Term != w.Term {
			p.ByTerm = append(p.ByTerm, takwimTermWeeks{Term: w.Term})
		}
		last := &p.ByTerm[len(p.ByTerm)-1]
		last.Weeks = append(last.Weeks, takwimWeekRow{fmt.Sprintf("M%d", w.Number), text.ShortDate(lang, w.Start), text.ShortDate(lang, w.End)})
	}
}

// saveTakwim answers the Takwim form: "add-term", "add-holiday" and "add-public" add an empty row to what was typed, "preview" shows
// the School weeks it gives, and "save" stores it in place of what was saved. Nothing is stored unless every date and name is valid.
func (a *App) saveTakwim(w http.ResponseWriter, r *http.Request) {
	year, group, ok := takwimOf(r)
	if !ok {
		a.adminNotFound(w, r, "takwim.not-found.title", "takwim.not-found")
		return
	}
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if err := r.ParseForm(); err != nil {
		a.serverError(w, r, err)
		return
	}
	p := &takwimPage{Year: year, Group: group, Unsaved: true}
	p.Terms = rangesTyped(r, "term")
	p.Holidays = rangesTyped(r, "holiday")
	p.Public = publicTyped(r, group)

	switch r.PostFormValue("do") {
	case "add-term":
		p.Terms = append(p.Terms, takwimRange{})
	case "add-holiday":
		p.Holidays = append(p.Holidays, takwimRange{})
	case "add-public":
		p.Public = append(p.Public, blankPublic(group))
	default:
		t, key := p.parse()
		if key == "" {
			key = errKey(t.Check())
		}
		if key != "" {
			p.Error = text.T(lang, key)
			p.fillBlankRows()
			a.render(w, r, http.StatusUnprocessableEntity, "admin_takwim", p)
			return
		}
		if r.PostFormValue("do") == "save" {
			if err := a.storeTakwim(r.Context(), t); err != nil {
				a.serverError(w, r, fmt.Errorf("save Takwim: %w", err))
				return
			}
			http.Redirect(w, r, fmt.Sprintf("/admin/takwim/%d/%s?saved", year, group), http.StatusSeeOther)
			return
		}
		p.addWeeks(lang, t)
	}
	p.fillBlankRows()
	a.render(w, r, http.StatusOK, "admin_takwim", p)
}

// errKey is the catalog key of the text that says why Check refused a Takwim, or "" for none.
func errKey(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, takwim.ErrNoTerm):
		return "takwim.err.no-term"
	case errors.Is(err, takwim.ErrRangeOrder):
		return "takwim.err.order"
	case errors.Is(err, takwim.ErrTermsOverlap):
		return "takwim.err.overlap"
	case errors.Is(err, takwim.ErrTermYear):
		return "takwim.err.term-year"
	}
	return "takwim.err.date"
}

// fillBlankRows gives each kind of row that has none one empty row, so the form always has something to type in.
func (p *takwimPage) fillBlankRows() {
	if len(p.Terms) == 0 {
		p.Terms = []takwimRange{{}}
	}
	if len(p.Holidays) == 0 {
		p.Holidays = []takwimRange{{}}
	}
	if len(p.Public) == 0 {
		p.Public = []takwimPublic{blankPublic(p.Group)}
	}
}

// rangesTyped reads the rows of a form's <prefix>_start and <prefix>_end fields, as typed.
func rangesTyped(r *http.Request, prefix string) []takwimRange {
	starts, ends := r.PostForm[prefix+"_start"], r.PostForm[prefix+"_end"]
	var rows []takwimRange
	for i := range max(len(starts), len(ends)) {
		rows = append(rows, takwimRange{formAt(starts, i), formAt(ends, i)})
	}
	return rows
}

// publicTyped reads the public holidays of the form: row i has its states in public_states_<i>.
func publicTyped(r *http.Request, group takwim.Group) []takwimPublic {
	dates, names := r.PostForm["public_date"], r.PostForm["public_name"]
	var rows []takwimPublic
	for i := range max(len(dates), len(names)) {
		row := takwimPublic{Date: formAt(dates, i), Name: strings.TrimSpace(formAt(names, i))}
		ticked := r.PostForm["public_states_"+strconv.Itoa(i)]
		for _, s := range takwim.StatesOf(group) {
			row.States = append(row.States, takwimStateBox{s.Key, s.Name, slices.Contains(ticked, s.Key)})
		}
		rows = append(rows, row)
	}
	return rows
}

func formAt(values []string, i int) string {
	if i < len(values) {
		return strings.TrimSpace(values[i])
	}
	return ""
}

// parse reads what is typed as a Takwim, leaving out the rows nothing was typed in; key names the text for what is wrong with it.
func (p *takwimPage) parse() (t takwim.Takwim, key string) {
	t = takwim.Takwim{Year: p.Year, Group: p.Group}
	ranges := func(rows []takwimRange) (out []takwim.Range, ok bool) {
		for _, row := range rows {
			if row.Start == "" && row.End == "" {
				continue
			}
			start, err1 := time.Parse(time.DateOnly, row.Start)
			end, err2 := time.Parse(time.DateOnly, row.End)
			if err1 != nil || err2 != nil {
				return nil, false
			}
			out = append(out, takwim.Range{Start: start, End: end})
		}
		return out, true
	}
	var ok bool
	if t.Terms, ok = ranges(p.Terms); !ok {
		return t, "takwim.err.date"
	}
	if t.Holidays, ok = ranges(p.Holidays); !ok {
		return t, "takwim.err.date"
	}
	for _, row := range p.Public {
		if row.Date == "" && row.Name == "" {
			continue
		}
		date, err := time.Parse(time.DateOnly, row.Date)
		switch {
		case err != nil:
			return t, "takwim.err.date"
		case row.Name == "":
			return t, "takwim.err.public-name"
		case len([]rune(row.Name)) > maxPublicHolidayName:
			return t, "takwim.err.public-long"
		}
		h := takwim.PublicHoliday{Date: date, Name: row.Name}
		for _, s := range row.States {
			if s.On {
				h.States = append(h.States, s.Key)
			}
		}
		if len(h.States) == 0 {
			return t, "takwim.err.public-states"
		}
		t.Public = append(t.Public, h)
	}
	return t, ""
}

// loadTakwim reads the saved Takwim of year and group; saved is false, with an empty Takwim, when there is none.
func (a *App) loadTakwim(ctx context.Context, year int, group takwim.Group) (t takwim.Takwim, saved bool, err error) {
	t = takwim.Takwim{Year: year, Group: group}
	var id int64
	err = a.db.QueryRowContext(ctx, `SELECT id FROM takwims WHERE year = $1 AND state_group = $2`, year, string(group)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return t, false, nil
	}
	if err != nil {
		return t, false, err
	}
	if t.Terms, err = a.takwimRanges(ctx, "takwim_terms", id); err != nil {
		return t, false, err
	}
	if t.Holidays, err = a.takwimRanges(ctx, "takwim_holidays", id); err != nil {
		return t, false, err
	}
	rows, err := a.db.QueryContext(ctx, `SELECT on_date, name, states FROM takwim_public_holidays WHERE takwim_id = $1 ORDER BY position`, id)
	if err != nil {
		return t, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var h takwim.PublicHoliday
		var states []byte
		if err := rows.Scan(&h.Date, &h.Name, &states); err != nil {
			return t, false, err
		}
		if err := json.Unmarshal(states, &h.States); err != nil {
			return t, false, err
		}
		t.Public = append(t.Public, h)
	}
	return t, true, rows.Err()
}

// takwimRanges reads the date ranges of a Takwim from table, a table of takwim_terms' shape, in the order they were saved.
func (a *App) takwimRanges(ctx context.Context, table string, id int64) ([]takwim.Range, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT starts_on, ends_on FROM `+table+` WHERE takwim_id = $1 ORDER BY position`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []takwim.Range
	for rows.Next() {
		var r takwim.Range
		if err := rows.Scan(&r.Start, &r.End); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// storeTakwim saves t as the Takwim of its year and group, replacing the one saved, in one transaction.
func (a *App) storeTakwim(ctx context.Context, t takwim.Takwim) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO takwims (year, state_group) VALUES ($1, $2)
		ON CONFLICT (year, state_group) DO UPDATE SET year = EXCLUDED.year RETURNING id`, t.Year, string(t.Group)).Scan(&id)
	if err != nil {
		return err
	}
	for _, table := range []string{"takwim_terms", "takwim_holidays", "takwim_public_holidays"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE takwim_id = $1`, id); err != nil {
			return err
		}
	}
	for table, ranges := range map[string][]takwim.Range{"takwim_terms": t.Terms, "takwim_holidays": t.Holidays} {
		for i, r := range ranges {
			if _, err := tx.ExecContext(ctx, `INSERT INTO `+table+` (takwim_id, position, starts_on, ends_on) VALUES ($1, $2, $3, $4)`, id, i, r.Start, r.End); err != nil {
				return err
			}
		}
	}
	for i, h := range t.Public {
		states, err := json.Marshal(h.States)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO takwim_public_holidays (takwim_id, position, on_date, name, states) VALUES ($1, $2, $3, $4, $5)`, id, i, h.Date, h.Name, states); err != nil {
			return err
		}
	}
	return tx.Commit()
}
