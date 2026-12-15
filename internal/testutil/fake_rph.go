package testutil

import (
	"context"

	"github.com/H4fizWasabie/cave-lms/internal/aiwriter"
)

// The RPH half of FakeWriter, which writes an RPH with the queued replies first, then FakeRPH.

// FakeRPH is the fake writer's RPH when none is queued.
var FakeRPH = aiwriter.RPH{
	Objectives:          "AI objectives",
	SuccessCriteria:     "AI success criteria",
	ActivityStart:       "AI activity at the start",
	ActivityDevelopment: "AI activity in the development",
	ActivityClosing:     "AI activity at the closing",
	BBM:                 "AI BBM",
	EMK:                 "AI EMK",
	Assessment:          "AI assessment",
}

// FakeRPHReply is one queued RPH: RPH as it is, or Err, given once Hold, when set, is closed: a write the test sees in progress.
type FakeRPHReply struct {
	RPH  aiwriter.RPH
	Err  error
	Hold <-chan struct{}
}

type fakeRPH struct {
	requests []aiwriter.RPHRequest
	replies  []FakeRPHReply
}

func (f *FakeWriter) WriteRPH(ctx context.Context, r aiwriter.RPHRequest) (aiwriter.RPH, error) {
	if err := ctx.Err(); err != nil {
		return aiwriter.RPH{}, err
	}
	f.mu.Lock()
	f.rph.requests = append(f.rph.requests, r)
	reply := FakeRPHReply{RPH: FakeRPH}
	if len(f.rph.replies) > 0 {
		reply = f.rph.replies[0]
		f.rph.replies = f.rph.replies[1:]
	}
	f.mu.Unlock()
	if reply.Hold != nil {
		select {
		case <-reply.Hold:
		case <-ctx.Done():
			return aiwriter.RPH{}, ctx.Err()
		}
	}
	return reply.RPH, reply.Err
}

// ReplyRPHs queues RPHs for the next RPH requests.
func (f *FakeWriter) ReplyRPHs(replies ...FakeRPHReply) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rph.replies = append(f.rph.replies, replies...)
}

// RPHRequests lists the RPHs the writer was asked to write, oldest first.
func (f *FakeWriter) RPHRequests() []aiwriter.RPHRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]aiwriter.RPHRequest(nil), f.rph.requests...)
}
