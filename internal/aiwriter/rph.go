package aiwriter

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// RPHStandard is one picked Standard Pembelajaran with the Standard Kandungan, tema or bidang and tajuk it sits under, as the
// DSKP words them.
type RPHStandard struct {
	Theme, Topic   string
	SKCode, SKText string
	SPCode, SPText string
}

// RPHRequest is everything the AI is told to write an RPH: the DSKP's language, its subject and year, how long the lesson
// is and the picked standards. Nothing about a Teacher, class or murid goes out.
type RPHRequest struct {
	Language  string // "ms" or "en", the DSKP's
	Subject   string
	Year      string // "Y1" to "Y6", "F1" to "F5"
	Minutes   int
	Standards []RPHStandard
}

// RPH is the headings the AI writes for one RPH, each its own field. The tema, tajuk, Standard Kandungan and Standard
// Pembelajaran are the DSKP's own words, which the caller copies in; the reflection is the Teacher's, after the lesson.
type RPH struct {
	Objectives          string `json:"objectives"`
	SuccessCriteria     string `json:"success_criteria"`
	ActivityStart       string `json:"activity_start"`
	ActivityDevelopment string `json:"activity_development"`
	ActivityClosing     string `json:"activity_closing"`
	BBM                 string `json:"bbm"`
	EMK                 string `json:"emk"`
	Assessment          string `json:"assessment"`
}

// WriteRPH asks w for r's RPH, asking once more when a heading is blank. A second wrong shape is ErrBadShape.
func WriteRPH(ctx context.Context, w Writer, r RPHRequest) (RPH, error) {
	return askTwice(func() (RPH, error) { return w.WriteRPH(ctx, r) }, func(h RPH) bool {
		return !slices.ContainsFunc([]string{h.Objectives, h.SuccessCriteria, h.ActivityStart, h.ActivityDevelopment, h.ActivityClosing, h.BBM, h.EMK, h.Assessment},
			func(s string) bool { return strings.TrimSpace(s) == "" })
	})
}

//go:embed write_rph.txt
var writeRPHInstructions string

// maxRPHTokens caps one RPH's reply: eight headings of a few sentences each, with room for a model that reasons first.
const maxRPHTokens = 6000

var rphSchema = json.RawMessage(`{
	"type": "object",
	"properties": {
		"objectives": {"type": "string"},
		"success_criteria": {"type": "string"},
		"activity_start": {"type": "string"},
		"activity_development": {"type": "string"},
		"activity_closing": {"type": "string"},
		"bbm": {"type": "string"},
		"emk": {"type": "string"},
		"assessment": {"type": "string"}},
	"required": ["objectives", "success_criteria", "activity_start", "activity_development", "activity_closing", "bbm", "emk", "assessment"],
	"additionalProperties": false}`)

// WriteRPH writes with the writing model and no web search: the standards are what the RPH is about.
func (o OpenRouter) WriteRPH(ctx context.Context, r RPHRequest) (RPH, error) {
	if o.Model == "" {
		return RPH{}, ErrNotConfigured
	}
	user := fmt.Sprintf("Language: %s\nSubject: %s\nYear: %s\nLesson length: %d minutes\nStandards:", languageNames[r.Language], r.Subject, r.Year, r.Minutes)
	for _, s := range r.Standards {
		user += fmt.Sprintf("\n- Tema: %s; Tajuk: %s; Standard Kandungan %s %s; Standard Pembelajaran %s %s", s.Theme, s.Topic, s.SKCode, s.SKText, s.SPCode, s.SPText)
	}
	req := map[string]any{
		"model":      o.Model,
		"max_tokens": maxRPHTokens,
		"messages": []map[string]string{
			{"role": "system", "content": writeRPHInstructions},
			{"role": "user", "content": user},
		},
		"response_format": map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "rph", "strict": true, "schema": rphSchema}},
	}
	var h RPH
	err := o.chat(ctx, req, &h)
	return h, err
}
