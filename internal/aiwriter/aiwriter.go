// Package aiwriter asks an AI to write Exam questions, mark Written answers, write Lesson text, write an RPH and read a
// DSKP's standards, or its cover's subject, year and language, from its PDF. For an RPH only the language, subject, year,
// the lesson's length in minutes and the picked standards go out: no class, murid or Teacher. Only the topic,
// format, language, count, Difficulty, the Admin's key points and the Question bank's existing prompts on the topic
// go out for questions; only the question, model answer and answer for a mark; and only the Course title, the
// Lesson title, its Objectives, the other Lessons' titles and the language for a Lesson, and only the DSKP's PDF and its language for a DSKP. No Learner data goes out.
package aiwriter

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	ErrNotConfigured = errors.New("the AI writer is not configured")
	ErrUnavailable   = errors.New("the AI service is unavailable")
	ErrOverLimit     = errors.New("the AI key is over its spending limit")
	ErrBadShape      = errors.New("the AI's reply is not in the required shape")
)

// Request is everything the AI is told for questions: nothing about a Course or a Learner.
type Request struct {
	Topic      string
	Format     string // "multiple-choice" or "written"
	Language   string // "ms" or "en"
	Count      int
	Difficulty string   // "easy", "medium" or "hard"
	KeyPoints  string   // what the questions should keep to, empty for the whole topic
	Avoid      []string // existing prompts on the topic, not to be repeated or closely rephrased
}

// Question is one question the AI wrote: a Multiple-choice one has Options, a Written one a ModelAnswer.
type Question struct {
	Prompt      string   `json:"prompt"`
	Options     []Option `json:"options,omitempty"`
	ModelAnswer string   `json:"model_answer,omitempty"`
}

// Option is one option of a Multiple-choice question.
type Option struct {
	Text    string `json:"text"`
	Correct bool   `json:"correct"`
}

// MarkRequest is everything the AI is told to mark a Written answer: nothing about the Learner (ADR 0009).
type MarkRequest struct {
	Question, ModelAnswer, Answer string
}

// Marking is the AI's mark for a Written answer, 0 to MaxMark, with a one-line reason.
type Marking struct {
	Mark   int    `json:"mark"`
	Reason string `json:"reason"`
}

// MaxMark is what a Written answer is marked out of.
const MaxMark = 10

// LessonRequest is everything the AI is told to write a Lesson's text: nothing about a Learner.
type LessonRequest struct {
	CourseTitle string
	Title       string   // the Lesson's title, its topic
	Objectives  []string // one to five
	OtherTitles []string // the Course's other Lessons, whose ground the text should not repeat
	Language    string   // "ms" or "en"
}

// DSKPRequest is everything the AI is told to read a DSKP: the PDF and the language it is written in. Nothing about
// the Admin or a Teacher goes out (ADR 0006).
type DSKPRequest struct {
	PDF      []byte
	Language string // "ms" or "en"
}

// CoverRequest is everything the AI is told to read a DSKP's cover: the PDF, nothing about the Admin.
type CoverRequest struct {
	PDF []byte
}

// Cover is what a DSKP's cover says: its subject as the cover names it, its year ("Y1" to "Y6", "F1" to "F5") and the
// language it is written in ("ms" or "en").
type Cover struct {
	Subject  string `json:"subject"`
	Year     string `json:"year"`
	Language string `json:"language"`
}

// coverYears are the years a Cover may name: the years a Teacher teaches.
var coverYears = []string{"Y1", "Y2", "Y3", "Y4", "Y5", "Y6", "F1", "F2", "F3", "F4", "F5"}

// SK is one Standard Kandungan as the DSKP groups it: under a Grouping (tema or bidang) and a Topic (tajuk), with the
// Standard Pembelajaran that belong to it.
type SK struct {
	Grouping string `json:"grouping"`
	Topic    string `json:"topic"`
	Code     string `json:"code"`
	Text     string `json:"text"`
	SPs      []SP   `json:"sps"`
}

// SP is one Standard Pembelajaran.
type SP struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

// Writer is an AI that writes Exam questions, marks Written answers, writes Lesson text and reads a DSKP. Callers go
// through Questions, Mark, Lesson and ReadDSKP, which check the reply's shape.
type Writer interface {
	// WriteQuestions writes r.Count questions. A reply that cannot be read is ErrBadShape.
	WriteQuestions(context.Context, Request) ([]Question, error)
	// MarkAnswer marks r's answer against its model answer. A reply that cannot be read is ErrBadShape.
	MarkAnswer(context.Context, MarkRequest) (Marking, error)
	// WriteLesson writes r's Lesson text in Markdown. A reply that cannot be read is ErrBadShape.
	WriteLesson(context.Context, LessonRequest) (string, error)
	// ReadsDSKP reports whether reading a DSKP is set up: it has its own model, apart from the Exams one.
	ReadsDSKP() bool
	// ReadDSKP reads the standards from r's PDF. A reply that cannot be read is ErrBadShape.
	ReadDSKP(context.Context, DSKPRequest) ([]SK, error)
	// ReadCover reads the subject, year and language from r's PDF's cover, with the DSKP model. A reply that cannot be
	// read is ErrBadShape.
	ReadCover(context.Context, CoverRequest) (Cover, error)
	// WriteRPH writes the headings of one RPH, with the writing model. A reply that cannot be read is ErrBadShape.
	WriteRPH(context.Context, RPHRequest) (RPH, error)
}

// Unconfigured is the Writer when no AI is set up: every call is ErrNotConfigured.
type Unconfigured struct{}

func (Unconfigured) WriteQuestions(context.Context, Request) ([]Question, error) {
	return nil, ErrNotConfigured
}

func (Unconfigured) MarkAnswer(context.Context, MarkRequest) (Marking, error) {
	return Marking{}, ErrNotConfigured
}

func (Unconfigured) WriteLesson(context.Context, LessonRequest) (string, error) {
	return "", ErrNotConfigured
}

func (Unconfigured) ReadsDSKP() bool { return false }

func (Unconfigured) ReadDSKP(context.Context, DSKPRequest) ([]SK, error) {
	return nil, ErrNotConfigured
}

func (Unconfigured) ReadCover(context.Context, CoverRequest) (Cover, error) {
	return Cover{}, ErrNotConfigured
}

func (Unconfigured) WriteRPH(context.Context, RPHRequest) (RPH, error) {
	return RPH{}, ErrNotConfigured
}

// ReadCover asks w for r's cover, asking once more when it has no subject, or a year or language that is none of the
// ones a DSKP has. A second wrong shape is ErrBadShape.
func ReadCover(ctx context.Context, w Writer, r CoverRequest) (Cover, error) {
	return askTwice(func() (Cover, error) { return w.ReadCover(ctx, r) }, func(c Cover) bool {
		return strings.TrimSpace(c.Subject) != "" && slices.Contains(coverYears, c.Year) && (c.Language == "ms" || c.Language == "en")
	})
}

// ReadDSKP asks w for r's standards, asking once more when no SK has an SP or any SK or SP lacks its code or text. A
// second wrong shape is ErrBadShape.
func ReadDSKP(ctx context.Context, w Writer, r DSKPRequest) ([]SK, error) {
	return askTwice(func() ([]SK, error) { return w.ReadDSKP(ctx, r) }, func(sks []SK) bool {
		sps := 0
		for _, sk := range sks {
			if strings.TrimSpace(sk.Code) == "" || strings.TrimSpace(sk.Text) == "" {
				return false
			}
			for _, sp := range sk.SPs {
				if strings.TrimSpace(sp.Code) == "" || strings.TrimSpace(sp.Text) == "" {
					return false
				}
			}
			sps += len(sk.SPs)
		}
		return sps > 0
	})
}

// Lesson asks w for r's Lesson text, asking once more when it is not 300 to 1500 words (the prompt asks for 500 to
// 900) or is longer than a Lesson's text may be. A second wrong shape is ErrBadShape.
func Lesson(ctx context.Context, w Writer, r LessonRequest) (string, error) {
	return askTwice(func() (string, error) { return w.WriteLesson(ctx, r) }, func(s string) bool {
		words := len(strings.Fields(s))
		return words >= 300 && words <= 1500 && utf8.RuneCountInString(strings.TrimSpace(s)) <= MaxLessonText
	})
}

// MaxLessonText is the most characters a Lesson's text may have.
const MaxLessonText = 20000

// Mark asks w to mark r, asking once more when the mark is not a whole number 0 to MaxMark with a reason. A second
// wrong shape is ErrBadShape.
func Mark(ctx context.Context, w Writer, r MarkRequest) (Marking, error) {
	return askTwice(func() (Marking, error) { return w.MarkAnswer(ctx, r) }, func(m Marking) bool {
		return m.Mark >= 0 && m.Mark <= MaxMark && strings.TrimSpace(m.Reason) != ""
	})
}

// New is the OpenRouter writer, or Unconfigured when the key or both models are unset. model writes and marks Exam
// questions and writes Lessons; dskpModel reads DSKPs; each is off while its own model is unset.
func New(apiKey, model, dskpModel string, webSearch bool) Writer {
	if apiKey == "" || (model == "" && dskpModel == "") {
		return Unconfigured{}
	}
	return OpenRouter{APIKey: apiKey, Model: model, DSKPModel: dskpModel, WebSearch: webSearch}
}

// Questions asks w for r's questions, asking once more when the reply is the wrong shape. A second wrong shape
// is ErrBadShape, so nothing invalid is ever returned.
func Questions(ctx context.Context, w Writer, r Request) ([]Question, error) {
	return askTwice(func() ([]Question, error) { return w.WriteQuestions(ctx, r) }, func(qs []Question) bool {
		return wellShaped(r, qs)
	})
}

// askTwice calls ask, and once more when its reply is ErrBadShape or fails ok. A second wrong shape is ErrBadShape,
// with the zero reply.
func askTwice[T any](ask func() (T, error), ok func(T) bool) (T, error) {
	var err error
	for range 2 {
		var v T
		if v, err = ask(); err == nil && !ok(v) {
			err = ErrBadShape
		}
		if !errors.Is(err, ErrBadShape) {
			return v, err
		}
	}
	var zero T
	return zero, err
}

// wellShaped reports whether qs are r.Count questions in r's format, each with a prompt and, when Written, a model
// answer and no options, or else 2 to 5 options with text, exactly one of them correct.
func wellShaped(r Request, qs []Question) bool {
	if len(qs) != r.Count {
		return false
	}
	for _, q := range qs {
		if r.Format == "written" {
			if strings.TrimSpace(q.Prompt) == "" || strings.TrimSpace(q.ModelAnswer) == "" || len(q.Options) > 0 {
				return false
			}
			continue
		}
		correct := 0
		for _, o := range q.Options {
			if strings.TrimSpace(o.Text) == "" {
				return false
			}
			if o.Correct {
				correct++
			}
		}
		if strings.TrimSpace(q.Prompt) == "" || len(q.Options) < 2 || len(q.Options) > 5 || correct != 1 {
			return false
		}
	}
	return true
}
