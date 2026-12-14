package testutil

import (
	"context"
	"sync"

	"github.com/H4fizWasabie/cave-lms/internal/aiwriter"
)

// The cover half of FakeWriter, which reads a DSKP's cover as it reads the DSKP: with the queued readings first, then
// FakeCover, and all of them while covers are not held.

// FakeCover is the fake writer's cover reading when none is queued.
var FakeCover = aiwriter.Cover{Subject: "Sains", Year: "Y4", Language: "ms"}

// FakeCoverReply is one queued cover reading: Cover as it is, or Err.
type FakeCoverReply struct {
	Cover aiwriter.Cover
	Err   error
}

type fakeCover struct {
	requests []aiwriter.CoverRequest
	replies  []FakeCoverReply
	hold     chan struct{}
}

func (f *FakeWriter) ReadCover(ctx context.Context, r aiwriter.CoverRequest) (aiwriter.Cover, error) {
	f.mu.Lock()
	f.cover.requests = append(f.cover.requests, r)
	hold := f.cover.hold
	f.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return aiwriter.Cover{}, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.cover.replies) > 0 {
		reply := f.cover.replies[0]
		f.cover.replies = f.cover.replies[1:]
		return reply.Cover, reply.Err
	}
	return FakeCover, nil
}

// ReplyCovers queues readings for the next cover requests.
func (f *FakeWriter) ReplyCovers(replies ...FakeCoverReply) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cover.replies = append(f.cover.replies, replies...)
}

// HoldCovers makes every later cover reading wait until the returned release is called, so a test can look at an upload
// while its cover is being read.
func (f *FakeWriter) HoldCovers() (release func()) {
	hold := make(chan struct{})
	f.mu.Lock()
	f.cover.hold = hold
	f.mu.Unlock()
	var once sync.Once
	return func() { once.Do(func() { close(hold) }) }
}

// CoverRequests lists the covers the writer was asked to read, oldest first.
func (f *FakeWriter) CoverRequests() []aiwriter.CoverRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]aiwriter.CoverRequest(nil), f.cover.requests...)
}
