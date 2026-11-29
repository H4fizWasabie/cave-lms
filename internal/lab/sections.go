package lab

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"html/template"
)

// Section is one table of a page made of several, as a CaveHost page is: the heading it shows, its blocks, the columns the
// blocks name, and where its rows are.
type Section struct {
	Title   string
	Config  *Config
	Columns []Column
	DataURL string
}

//go:embed sections.html
var sectionsHTML string

var sectionsPage = template.Must(template.New("sections").Parse(sectionsHTML))

// SectionsPage writes the index.html of a page of one section per table, each drawn in theme (a Theme's key) under its own
// heading from its own dataURL. A Dashboard's page is the same page with one section, so a Theme's stylesheet is written once.
func SectionsPage(name, theme string, sections []Section) ([]byte, error) {
	type drawn struct {
		Title  string
		Config template.JS
		Data   template.JS
	}
	list := make([]drawn, len(sections))
	for i, s := range sections {
		config, err := configJS(theme, s.Config, s.Columns)
		if err != nil {
			return nil, err
		}
		// template.JS is safe here: encoding/json escapes <, >, & and U+2028/2029, so no text can end the script.
		data, err := json.Marshal(s.DataURL)
		if err != nil {
			return nil, err
		}
		list[i] = drawn{Title: s.Title, Config: template.JS(config), Data: template.JS(data)}
	}
	var out bytes.Buffer
	err := sectionsPage.Execute(&out, map[string]any{"Name": name, "Sections": list})
	return out.Bytes(), err
}

// configJS is what charts.js reads a section's blocks from: its Theme's key, every column by name as the blocks offer it, its
// blocks and its filter bar.
func configJS(theme string, cfg *Config, columns []Column) ([]byte, error) {
	money := map[string]bool{}
	for _, col := range cfg.Money {
		money[col] = true
	}
	chosen := map[string]chosenColumn{}
	for _, col := range columns {
		chosen[col.Name] = chosenColumn{Name: col.Name, Type: col.Type, Money: money[col.Name] && col.Type == Number}
	}
	return json.MarshalIndent(map[string]any{"theme": theme, "columns": chosen, "blocks": cfg.Blocks, "filters": cfg.FilterBar}, "    ", "  ")
}
