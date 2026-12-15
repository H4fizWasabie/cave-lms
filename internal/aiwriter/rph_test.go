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

var goodRPH = RPH{Objectives: "o", SuccessCriteria: "s", ActivityStart: "a", ActivityDevelopment: "d", ActivityClosing: "c", BBM: "b", EMK: "e", Assessment: "p"}

func TestWriteRPHAsksOnceMoreWhenAHeadingIsBlankAndNotAgainOnAnOutage(t *testing.T) {
	blank := goodRPH
	blank.EMK = " "
	for _, c := range []struct {
		replies []RPH
		want    RPH
		err     error
	}{
		{[]RPH{{}, goodRPH}, goodRPH, nil},
		{[]RPH{blank, goodRPH}, goodRPH, nil},
		{[]RPH{{}, blank}, RPH{}, ErrBadShape},
	} {
		calls := 0
		w := rphFunc(func(RPHRequest) (RPH, error) { calls++; return c.replies[calls-1], nil })
		got, err := WriteRPH(context.Background(), w, RPHRequest{})
		if got != c.want || !errors.Is(err, c.err) || calls != 2 {
			t.Errorf("WriteRPH() = %v, %v after %d calls, want %v, %v after 2", got, err, calls, c.want, c.err)
		}
	}
	calls := 0
	w := rphFunc(func(RPHRequest) (RPH, error) { calls++; return RPH{}, ErrUnavailable })
	if _, err := WriteRPH(context.Background(), w, RPHRequest{}); !errors.Is(err, ErrUnavailable) || calls != 1 {
		t.Errorf("WriteRPH() on an outage = %v after %d calls, want ErrUnavailable after 1", err, calls)
	}
}

type rphFunc func(RPHRequest) (RPH, error)

func (f rphFunc) WriteQuestions(context.Context, Request) ([]Question, error) { return nil, nil }
func (f rphFunc) MarkAnswer(context.Context, MarkRequest) (Marking, error)    { return Marking{}, nil }
func (f rphFunc) WriteLesson(context.Context, LessonRequest) (string, error)  { return "", nil }
func (f rphFunc) ReadsDSKP() bool                                             { return true }
func (f rphFunc) ReadDSKP(context.Context, DSKPRequest) ([]SK, error)         { return nil, nil }
func (f rphFunc) ReadCover(context.Context, CoverRequest) (Cover, error)      { return Cover{}, nil }
func (f rphFunc) WriteRPH(_ context.Context, r RPHRequest) (RPH, error)       { return f(r) }

func TestOpenRouterWritesAnRPHWithTheWritingModelSendingOnlyTheStandardsAndTheLessonsLength(t *testing.T) {
	var got struct {
		Model    string `json:"model"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"objectives\":\"o\",\"success_criteria\":\"s\",\"activity_start\":\"a\",\"activity_development\":\"d\",\"activity_closing\":\"c\",\"bbm\":\"b\",\"emk\":\"e\",\"assessment\":\"p\"}"}}]}`))
	}))
	defer server.Close()

	w := OpenRouter{APIKey: "sk-or-test", Model: "writing-model", DSKPModel: "dskp-model", Endpoint: server.URL}
	req := RPHRequest{Language: "ms", Subject: "Sains", Year: "Y4", Minutes: 60,
		Standards: []RPHStandard{{Theme: "Tema 1", Topic: "Kemahiran", SKCode: "1.1", SKText: "Memahami kemahiran", SPCode: "1.1.1", SPText: "Mengenal pasti kemahiran"}}}
	rph, err := w.WriteRPH(context.Background(), req)
	if err != nil || rph != goodRPH {
		t.Fatalf("WriteRPH() = %#v, %v", rph, err)
	}
	user := ""
	if len(got.Messages) == 2 {
		user = got.Messages[1].Content
	}
	if got.Model != "writing-model" || user == "" {
		t.Fatalf("model = %q, messages = %v", got.Model, got.Messages)
	}
	for _, want := range []string{"Malay", "Sains", "Y4", "60", "1.1.1", "Mengenal pasti kemahiran"} {
		if !strings.Contains(user, want) {
			t.Errorf("the request %q lacks %q", user, want)
		}
	}
	if _, err := (OpenRouter{APIKey: "sk-or-test", DSKPModel: "dskp-model"}).WriteRPH(context.Background(), req); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("WriteRPH() with no writing model = %v, want ErrNotConfigured", err)
	}
}
