package testutil

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/H4fizWasabie/cave-lms/internal/aiwriter"
)

// FakeWriter is an AI writer that records what it was asked. It gives the queued replies first, then for each
// request writes the Count questions asked for: "AI question 1" onward, each with a right and a wrong option, or
// for a Written request the model answer "AI model answer 1" onward. It marks each answer with the queued marks
// first, then FakeMarking, or fails every mark while FailMarks is set. It writes each Lesson with the queued Lesson
// replies first, then FakeLessonText.
type FakeWriter struct {
	mu            sync.Mutex
	requests      []aiwriter.Request
	replies       []FakeReply
	markRequests  []aiwriter.MarkRequest
	marks         []FakeMark
	markErr       error
	lessons       []aiwriter.LessonRequest
	lessonReplies []FakeLesson
	dskp          fakeDSKP
	cover         fakeCover
	rph           fakeRPH
}

// FakeLessonText is the fake writer's Lesson text when none is queued: 400 words, starting "AI lesson text".
var FakeLessonText = "AI lesson text" + strings.Repeat(" kata", 397)

// FakeLesson is one queued Lesson reply: Text as it is, or Err.
type FakeLesson struct {
	Text string
	Err  error
}

func (f *FakeWriter) WriteLesson(ctx context.Context, r aiwriter.LessonRequest) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lessons = append(f.lessons, r)
	if len(f.lessonReplies) > 0 {
		reply := f.lessonReplies[0]
		f.lessonReplies = f.lessonReplies[1:]
		return reply.Text, reply.Err
	}
	return FakeLessonText, nil
}

// ReplyLessons queues replies for the next Lesson requests.
func (f *FakeWriter) ReplyLessons(replies ...FakeLesson) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lessonReplies = append(f.lessonReplies, replies...)
}

// LessonRequests lists the Lessons the writer was asked to write, oldest first.
func (f *FakeWriter) LessonRequests() []aiwriter.LessonRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]aiwriter.LessonRequest(nil), f.lessons...)
}

// FakeMarking is the fake writer's mark when none is queued.
var FakeMarking = aiwriter.Marking{Mark: 7, Reason: "Gets the main idea."}

// FakeMark is one queued mark: Marking as it is, or Err.
type FakeMark struct {
	Marking aiwriter.Marking
	Err     error
}

func (f *FakeWriter) MarkAnswer(ctx context.Context, r aiwriter.MarkRequest) (aiwriter.Marking, error) {
	if err := ctx.Err(); err != nil {
		return aiwriter.Marking{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.markRequests = append(f.markRequests, r)
	if len(f.marks) > 0 {
		m := f.marks[0]
		f.marks = f.marks[1:]
		return m.Marking, m.Err
	}
	if f.markErr != nil {
		return aiwriter.Marking{}, f.markErr
	}
	return FakeMarking, nil
}

// ReplyMarks queues marks for the next mark requests.
func (f *FakeWriter) ReplyMarks(marks ...FakeMark) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.marks = append(f.marks, marks...)
}

// FailMarks makes every later mark without a queued one fail with err; nil marks again.
func (f *FakeWriter) FailMarks(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.markErr = err
}

// MarkRequests lists the answers the writer was asked to mark, oldest first.
func (f *FakeWriter) MarkRequests() []aiwriter.MarkRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]aiwriter.MarkRequest(nil), f.markRequests...)
}

// FakeReply is one queued reply: Questions as they are, or Err.
type FakeReply struct {
	Questions []aiwriter.Question
	Err       error
}

func (f *FakeWriter) WriteQuestions(ctx context.Context, r aiwriter.Request) ([]aiwriter.Question, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r)
	if len(f.replies) > 0 {
		reply := f.replies[0]
		f.replies = f.replies[1:]
		return reply.Questions, reply.Err
	}
	qs := make([]aiwriter.Question, r.Count)
	for i := range qs {
		qs[i] = aiwriter.Question{Prompt: fmt.Sprintf("AI question %d", i+1)}
		if r.Format == "written" {
			qs[i].ModelAnswer = fmt.Sprintf("AI model answer %d", i+1)
		} else {
			qs[i].Options = []aiwriter.Option{{Text: "AI right", Correct: true}, {Text: "AI wrong"}}
		}
	}
	return qs, nil
}

// Reply queues replies for the next requests.
func (f *FakeWriter) Reply(replies ...FakeReply) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.replies = append(f.replies, replies...)
}

// Requests lists what the writer was asked, oldest first.
func (f *FakeWriter) Requests() []aiwriter.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]aiwriter.Request(nil), f.requests...)
}
