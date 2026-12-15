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
}

func TestWriteMyWeekSkipsWrittenSlotsDaysOffAndSlotsWithNoDSKPAndWritesNothingToOverwrite(t *testing.T) {
	t.Parallel()
	s := weekWriter(t)
	s.addSlot(slotForm("day", "5", "subject", "Matematik", "year", "Y5")) // no DSKP for it
	mon, tue, wed, thu, fri := slotAddress(t, s, "2026-03-02", 0), slotAddress(t, s, "2026-03-03", 1), slotAddress(t, s, "2026-03-04", 2), slotAddress(t, s, "2026-03-05", 3), slotAddress(t, s, "2026-03-06", 4)
	res, body := writeRPH(t, s, mon, "1.1.1")
	expectRedirect(t, res, body, mon)
	s.dayOff("2026-03-03")

	res, body = writeMyWeek(s, "2026-03-02")
	expectRedirect(t, res, body, "/teachers/week/2026-03-02")
	s.application.WaitForDSKPReads()
	_, body = s.get("/teachers/week/2026-03-02")
	expectAll(t, body, "Wrote 2 of the 2 RPHs this week needs", "3 / 4", `href="`+wed+`"`, `href="`+thu+`"`, "No DSKP yet")
	expectNone(t, body, tue+"/write", fri+"/write", "Write my week")
	// Monday's own RPH is kept as it was and Wednesday and Thursday follow on from it: one AI call each, three in all.
	if got := strings.Join(askedStandards(s), " "); got != "1.1.1 1.1.1 1.1.2" {
		t.Errorf("the writer was asked for standards %s, want 1.1.1 (Monday's own) then 1.1.1 (Wednesday, another class) and 1.1.2 (Thursday)", got)
	}
	expectNotFound(t, s, tue)
	expectNotFound(t, s, fri)
}

func TestWriteMyWeekWritesNothingOnAPublicHolidayOrInASchoolHolidayWeek(t *testing.T) {
	t.Parallel()
	s := weekWriter(t)
	// Monday 9 March is a public holiday of Selangor: the week's other three Slots are written, Monday's is not.
	res, body := writeMyWeek(s, "2026-03-09")
	expectRedirect(t, res, body, "/teachers/week/2026-03-09")
	s.application.WaitForDSKPReads()
	_, body = s.get("/teachers/week/2026-03-09")
	expectAll(t, body, "Wrote 3 of the 3 RPHs this week needs", "3 / 3")
	if n := len(s.ai.RPHRequests()); n != 3 {
		t.Errorf("the writer was asked %d times for the week of a public holiday, want 3", n)
	}
	expectNotFound(t, s, slotAddress(t, s, "2026-03-09", 0))

	// A school holiday week has no days: nothing is written and no run is told.
	res, body = writeMyWeek(s, "2026-03-23")
	expectRedirect(t, res, body, "/teachers/week/2026-03-23")
	s.application.WaitForDSKPReads()
	_, body = s.get("/teachers/week/2026-03-23")
	expectNone(t, body, "Wrote", "Writing")
	if n := len(s.ai.RPHRequests()); n != 3 {
		t.Errorf("the writer was asked %d times in all, want still 3", n)
	}
}

// limitWeek is limitTeacher with a Slot of 5 Bestari on Tuesday, Wednesday and Thursday as well as Monday, and the trial's
// ten RPHs left to spend: the week of 2 March has four Slots to write.
func limitWeek(t *testing.T) (ada *site, addr func(n int) string) {
	t.Helper()
	_, ada, addr = limitTeacher(t)
	for _, day := range []string{"2", "3", "4"} {
		ada.addSlot(slotForm("day", day))
	}
	return ada, addr
}

func TestWriteMyWeekTellsBeforeStartingThatItWritesOnlyWhatTheLimitHasRoomForAndWritesThatMany(t *testing.T) {
	t.Parallel()
	ada, addr := limitWeek(t)
	writeN(t, ada, addr, 1, 8) // seven of the trial's ten, in later weeks
	thu := slotAddress(t, ada, "2026-03-05", 3)

	_, body := ada.get("/teachers/week/2026-03-02")
	expectAll(t, body, "3 of 10 trial RPHs left", "Write my week", "Write my week will write 3 of the 4 RPHs this week needs: that is all your limit has room for.")
	res, body := writeMyWeek(ada, "2026-03-02")
	expectRedirect(t, res, body, "/teachers/week/2026-03-02")
	ada.application.WaitForDSKPReads()

	_, body = ada.get("/teachers/week/2026-03-02")
	expectAll(t, body, "Wrote 3 of the 4 RPHs this week needs.", "Your limit had room for only that many.", "0 of 10 trial RPHs left", "3 / 4", `href="`+thu+`/write"`)
	if n := len(ada.ai.RPHRequests()); n != 10 {
		t.Errorf("the writer was asked %d times, want 10 (seven earlier and the three that fit)", n)
	}

	// With none left, a press writes none and says so, and the AI is not asked.
	res, body = writeMyWeek(ada, "2026-03-02")
	expectRedirect(t, res, body, "/teachers/week/2026-03-02")
	_, body = ada.get("/teachers/week/2026-03-02")
	expectAll(t, body, "Wrote 0 of the 1 RPHs this week needs.", "Your limit had room for only that many.")
	if n := len(ada.ai.RPHRequests()); n != 10 {
		t.Errorf("the writer was asked %d times past the limit, want none", n-10)
	}
}

func TestAFailedWriteInWriteMyWeekLeavesItsSlotEmptyToWriteAgainAndCostsNoPlaceInTheLimit(t *testing.T) {
	t.Parallel()
	ada, _ := limitWeek(t)
	tue := slotAddress(t, ada, "2026-03-03", 1)
	ada.ai.ReplyRPHs(testutil.FakeRPHReply{RPH: testutil.FakeRPH}, testutil.FakeRPHReply{Err: aiwriter.ErrUnavailable})

	res, body := writeMyWeek(ada, "2026-03-02")
	expectRedirect(t, res, body, "/teachers/week/2026-03-02")
	ada.application.WaitForDSKPReads()
	_, body = ada.get("/teachers/week/2026-03-02")
	expectAll(t, body, "Wrote 3 of the 4 RPHs this week needs.", "1 could not be written and stay empty", "Could not be written.", `href="`+tue+`/write"`, "7 of 10 trial RPHs left", "3 / 4")
	// The failed Slot's standard is asked again for the Slot after it, as nothing was stored for it.
	if got := strings.Join(askedStandards(ada), " "); got != "1.1.1 1.1.2 1.1.2 1.2.1" {
		t.Errorf("the writer was asked for standards %s, want 1.1.1 1.1.2 1.1.2 1.2.1", got)
	}

	// Write on the failed Slot works, and the week no longer calls it a failure.
	res, body = writeRPH(t, ada, tue, "1.1.2")
	expectRedirect(t, res, body, tue)
	_, body = ada.get("/teachers/week/2026-03-02")
	expectAll(t, body, "4 / 4", "6 of 10 trial RPHs left")
	expectNone(t, body, "could not be written", "Could not be written.")
}

func TestWriteMyWeekIsInMalayWhenTheLanguageIsMalay(t *testing.T) {
	t.Parallel()
	ada, _ := limitWeek(t)
	_, body := ada.getAsking("/teachers/week/2026-03-02", "ms")
	expectAll(t, body, "Tulis minggu saya")
	hold := make(chan struct{})
	ada.ai.ReplyRPHs(testutil.FakeRPHReply{RPH: testutil.FakeRPH, Hold: hold})
	writeMyWeek(ada, "2026-03-02")
	for len(ada.ai.RPHRequests()) < 1 {
		time.Sleep(5 * time.Millisecond)
	}
	_, body = ada.getAsking("/teachers/week/2026-03-02", "ms")
	expectAll(t, body, "Menulis 4 daripada 4 RPH yang diperlukan minggu ini", "muat semula halaman ini", "Sedang ditulis")
	close(hold)
	ada.application.WaitForDSKPReads()
	_, body = ada.getAsking("/teachers/week/2026-03-02", "ms")
	expectAll(t, body, "Telah menulis 4 daripada 4 RPH yang diperlukan minggu ini.", "4 / 4")
}

func TestWriteMyWeekIsAnAdminPreviewAndLeadsALapsedTeacherToPayingWithoutWriting(t *testing.T) {
	t.Parallel()
	admin := rphAdmin(t)
	ada := newDSKPTeacher(admin) // the preview is not open to her
	res, _ := ada.post(weekWritePath, url.Values{})
	if res.StatusCode != http.StatusNotFound {
		t.Errorf("Write my week in the preview answered %d to a Teacher, want 404", res.StatusCode)
	}

	admin, lapsed, _ := limitTeacher(t)
	admin.ageTrial(20)
	res, body := writeMyWeek(lapsed, "2026-03-02")
	expectRedirect(t, res, body, "/teachers")
	_, body = lapsed.get("/teachers/week/2026-03-02")
	expectNone(t, body, "Write my week")
	if n := len(lapsed.ai.RPHRequests()); n != 0 {
		t.Errorf("the writer was asked %d times for a lapsed Teacher, want none", n)
	}
}
