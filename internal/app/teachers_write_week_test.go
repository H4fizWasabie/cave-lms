package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/aiwriter"
	"github.com/H4fizWasabie/cave-lms/internal/testutil"
)

const weekWritePath = "/teachers/week/2026-03-02/write"

// weekWriter is the Admin in Selangor with the 2026 Takwim and a published Sains DSKP for Year 4 (SPs 1.1.1, 1.1.2 and 1.2.1),
// with these Slots for the School week of 2 March (M9), in My schedule's order: Monday 5 Bestari, Tuesday 5 Bestari, Wednesday
// 5 Cemerlang, Thursday 5 Bestari. The Takwim makes Monday 9 March a public holiday of Selangor, so only 2 March has school
// from Monday on.
func weekWriter(t *testing.T) *site {
	t.Helper()
	s := teacherWithTakwim(t) // Monday's Slot
	s.publishedDSKP("Sains", "Y4")
	s.addSlot(slotForm("day", "2"))
	s.addSlot(slotForm("day", "3", "classes", "5 Cemerlang"))
	s.addSlot(slotForm("day", "4"))
	return s
}

// writeMyWeek presses Write my week on the week of date.
func writeMyWeek(s *site, date string) (*http.Response, string) {
	s.t.Helper()
	return s.post("/teachers/week/"+date+"/write", url.Values{})
}

// askedStandards is the code of the first Standard Pembelajaran of each RPH the writer was asked for, oldest first.
func askedStandards(s *site) []string {
	var got []string
	for _, r := range s.ai.RPHRequests() {
		got = append(got, r.Standards[0].SPCode)
	}
	return got
}

func TestWriteMyWeekWritesEveryEmptySlotInTheBackgroundEachFromItsNextStandardAndTheWeekFillsIn(t *testing.T) {
	t.Parallel()
	s := weekWriter(t)
	mon, tue, wed, thu := slotAddress(t, s, "2026-03-02", 0), slotAddress(t, s, "2026-03-03", 1), slotAddress(t, s, "2026-03-04", 2), slotAddress(t, s, "2026-03-05", 3)
	_, body := s.get("/teachers/week/2026-03-02")
	expectAll(t, body, "Write my week", `action="`+weekWritePath+`"`, "0 / 4")

	// The first write is held, so the week is seen mid-run: the press answers at once and the Slots say they are being written.
	hold := make(chan struct{})
	s.ai.ReplyRPHs(testutil.FakeRPHReply{RPH: testutil.FakeRPH, Hold: hold})
	res, body := writeMyWeek(s, "2026-03-02")
	expectRedirect(t, res, body, "/teachers/week/2026-03-02")
	for len(s.ai.RPHRequests()) < 1 {
		time.Sleep(5 * time.Millisecond)
	}
	_, body = s.get("/teachers/week/2026-03-02")
	expectAll(t, body, "Writing 4 of the 4 RPHs this week needs", "0 done so far", "refresh this page", "Being written")
	expectNone(t, body, mon+"/write", thu+"/write", "Write my week")

	// A second press while the run goes starts nothing more.
	res, body = writeMyWeek(s, "2026-03-02")
	expectRedirect(t, res, body, "/teachers/week/2026-03-02")

	close(hold)
	s.application.WaitForDSKPReads()
	_, body = s.get("/teachers/week/2026-03-02")
	expectAll(t, body, "Wrote 4 of the 4 RPHs this week needs", "4 / 4", `href="`+mon+`"`, `href="`+tue+`"`, `href="`+wed+`"`, `href="`+thu+`"`)
	expectNone(t, body, "Being written", "/write", "could not be written")

	// Date and time order, one AI call each: Monday and Tuesday and Thursday are one class group so follow on in the DSKP's order
	// (the second 5 Bestari Slot gets the standard after the first, not the same one), the other group starts at the first.
	if got := strings.Join(askedStandards(s), " "); got != "1.1.1 1.1.2 1.1.1 1.2.1" {
		t.Errorf("the writer was asked for standards %s, want 1.1.1 1.1.2 1.1.1 1.2.1 (Monday, Tuesday, Wednesday 5 Cemerlang, Thursday)", got)
	}
	_, body = s.get(thu)
	_, texts := headingsOf(body)
	if len(texts) < 3 || !strings.HasPrefix(texts[2], "1.2.1 ") {
		t.Errorf("Thursday's RPH has %q for its Standard Pembelajaran, want 1.2.1", texts)
	}
	_ = aiwriter.ErrUnavailable
}
