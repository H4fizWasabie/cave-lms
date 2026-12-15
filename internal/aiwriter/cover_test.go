package aiwriter

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadCoverAsksOnceMoreWhenTheCoverLacksASubjectAYearOrALanguage(t *testing.T) {
	good := Cover{Subject: "Sains", Year: "Y4", Language: "ms"}
	for _, c := range []struct {
		replies []Cover
		want    Cover
		err     error
	}{
		{[]Cover{{}, good}, good, nil},
		{[]Cover{{Subject: " ", Year: "Y4", Language: "ms"}, good}, good, nil},
		{[]Cover{{Subject: "Sains", Year: "Y7", Language: "ms"}, good}, good, nil}, // a year nobody teaches
		{[]Cover{{Subject: "Sains", Year: "Y4", Language: "fr"}, good}, good, nil},
		{[]Cover{{}, {}}, Cover{}, ErrBadShape},
	} {
		calls := 0
		w := coverFunc(func(CoverRequest) (Cover, error) { calls++; return c.replies[calls-1], nil })
		got, err := ReadCover(context.Background(), w, CoverRequest{PDF: sains.PDF})
		if got != c.want || !errors.Is(err, c.err) || calls != 2 {
			t.Errorf("ReadCover() = %v, %v after %d calls, want %v, %v after 2", got, err, calls, c.want, c.err)
		}
	}
}

type coverFunc func(CoverRequest) (Cover, error)

func (f coverFunc) WriteQuestions(context.Context, Request) ([]Question, error) { return nil, nil }
func (f coverFunc) MarkAnswer(context.Context, MarkRequest) (Marking, error)    { return Marking{}, nil }
func (f coverFunc) WriteLesson(context.Context, LessonRequest) (string, error)  { return "", nil }
func (f coverFunc) ReadsDSKP() bool                                             { return true }
func (f coverFunc) ReadDSKP(context.Context, DSKPRequest) ([]SK, error)         { return nil, nil }
func (f coverFunc) ReadCover(_ context.Context, r CoverRequest) (Cover, error)  { return f(r) }
func (f coverFunc) WriteRPH(context.Context, RPHRequest) (RPH, error)           { return RPH{}, nil }

func TestOpenRouterSendsTheCoverAsAPDFFilePartToTheDSKPModelAndReadsSubjectYearAndLanguage(t *testing.T) {
	var got struct {
		Model   string `json:"model"`
		Plugins []struct {
			ID  string `json:"id"`
			PDF struct {
				Engine string `json:"engine"`
			} `json:"pdf"`
		} `json:"plugins"`
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"subject\":\"Sains\",\"year\":\"Y4\",\"language\":\"ms\"}"}}]}`))
	}))
	defer server.Close()

	w := OpenRouter{APIKey: "sk-or-test", Model: "exam-model", DSKPModel: "dskp-model", Endpoint: server.URL}
	cover, err := w.ReadCover(context.Background(), CoverRequest{PDF: sains.PDF})
	if err != nil || cover != (Cover{Subject: "Sains", Year: "Y4", Language: "ms"}) {
		t.Fatalf("ReadCover() = %#v, %v", cover, err)
	}
	if got.Model != "dskp-model" || len(got.Messages) != 2 || !strings.Contains(string(got.Messages[1].Content), "data:application/pdf;base64,JVBERi0xLjQgZmFrZQ==") {
		t.Fatalf("model = %q, messages = %v", got.Model, got.Messages)
	}
	if len(got.Plugins) != 1 || got.Plugins[0].ID != "file-parser" || got.Plugins[0].PDF.Engine != "cloudflare-ai" {
		t.Errorf("plugins = %+v, want the free cloudflare-ai PDF parser, so the model reads text and not page images", got.Plugins)
	}
	if _, err := (OpenRouter{APIKey: "sk-or-test", Model: "exam-model"}).ReadCover(context.Background(), CoverRequest{}); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("ReadCover() with no DSKP model = %v, want ErrNotConfigured", err)
	}
}
