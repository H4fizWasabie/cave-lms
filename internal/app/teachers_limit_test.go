package app_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/aiwriter"
	"github.com/H4fizWasabie/cave-lms/internal/testutil"
)

// limitTeacher is Ada, a Selangor Teacher on the trial with one Monday Slot of Sains for Year 4, and the Admin's site she shares
// (the clock on Monday 2 March 2026). addr(n) is the address of that Slot's RPH n weeks after the clock's week: writing them all
// happens in the clock's School week, whatever date each RPH is for.
func limitTeacher(t *testing.T) (admin, ada *site, addr func(n int) string) {
	t.Helper()
	admin = rphAdmin(t)
	admin.application.OpenPreview()
	ada = newDSKPTeacher(admin)
	res, body := ada.post("/teachers/profile", url.Values{"subjects": {"Sains"}, "years": {"Y4"}, "state": {"selangor"}})
	expectRedirect(t, res, body, "/teachers")
	ada.addSlot(slotForm())
	ref := strings.TrimPrefix(slotRef(t, ada, 0), "/teachers/schedule/")
	return admin, ada, func(n int) string {
		return "/teachers/rph/" + mon2.AddDate(0, 0, 7*n).Format(time.DateOnly) + "/" + ref
	}
}

// writeN writes the RPHs of addr(from) up to addr(to-1), each of which must succeed.
func writeN(t *testing.T, s *site, addr func(int) string, from, to int) {
	t.Helper()
	for n := from; n < to; n++ {
		res, body := writeRPH(t, s, addr(n), "1.1.1")
		expectRedirect(t, res, body, addr(n))
	}
}

func TestATeacherOnTheTrialWritesTenRPHsInAllAndSeesHowManyAreLeftThenIsRefusedWithTheReason(t *testing.T) {
	t.Parallel()
	_, ada, addr := limitTeacher(t)
	_, body := ada.get(addr(0) + "/write")
	ids, _ := spBoxes(body)
	sp := ids["1.1.1"]
	_, body = ada.get("/teachers/week/2026-03-02")
	expectAll(t, body, "10 of 10 trial RPHs left")
	_, body = ada.get(addr(0) + "/write")
	expectAll(t, body, "10 of 10 trial RPHs left")
	writeN(t, ada, addr, 0, 3)
	_, body = ada.get("/teachers/week/2026-03-09") // any week shows the allowance
	expectAll(t, body, "7 of 10 trial RPHs left")

	// A week later the trial's count is not renewed.
	ada.application.SetClock(func() time.Time { return mon9 })
	writeN(t, ada, addr, 3, 10)
	_, body = ada.get("/teachers/week/2026-03-09")
	expectAll(t, body, "0 of 10 trial RPHs left")

	// The eleventh is refused with the reason, before the AI is asked, and nothing is stored.
	asked := len(ada.ai.RPHRequests())
	_, body = ada.get(addr(10) + "/write")
	expectAll(t, body, "You have used all 10 RPHs of your free trial")
	expectNone(t, body, `type="submit"`)
	res, body := ada.post(addr(10)+"/write", url.Values{"sp": {sp}})
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "You have used all 10 RPHs of your free trial")
	if n := len(ada.ai.RPHRequests()); n != asked {
		t.Errorf("the writer was asked %d times past the limit, want none", n-asked)
	}
	expectNotFound(t, ada, addr(10))
}

func TestATeacherWithProWritesFortyRPHsInASchoolWeekWhateverTheirDatesAndTheLimitRenewsWithTheNextWeek(t *testing.T) {
	t.Parallel()
	admin, ada, addr := limitTeacher(t)
	admin.ageTrial(20)
	admin.giveTeacherPro("ada@example.com", "month")
	_, body := ada.get(addr(0) + "/write")
	ids, _ := spBoxes(body)

	writeN(t, ada, addr, 0, 39)
	_, body = ada.get("/teachers/week/2026-03-02")
	expectAll(t, body, "1 of 40 RPHs left this week")
	writeN(t, ada, addr, 39, 40)
	_, body = ada.get("/teachers/week/2026-03-02")
	expectAll(t, body, "0 of 40 RPHs left this week")

	res, body := ada.post(addr(40)+"/write", url.Values{"sp": {ids["1.1.1"]}})
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "You have used all 40 RPHs CAVELMS writes in a School week")
	expectAll(t, body, "9 March 2026") // when it opens again: the next School week

	// A Saturday already belongs to the next School week, whose count is whole again.
	ada.application.SetClock(func() time.Time { return at("2026-03-07 12:00") })
	_, body = ada.get("/teachers/week/2026-03-09")
	expectAll(t, body, "40 of 40 RPHs left this week")
	ada.application.SetClock(func() time.Time { return mon9 })
	writeN(t, ada, addr, 40, 41)
	_, body = ada.get("/teachers/week/2026-03-09")
	expectAll(t, body, "39 of 40 RPHs left this week")
}

func TestAFailedWriteDoesNotCountAndTheTeacherIsToldTheirLimitIsUntouched(t *testing.T) {
	t.Parallel()
	_, ada, addr := limitTeacher(t)
	ada.ai.ReplyRPHs(testutil.FakeRPHReply{Err: aiwriter.ErrUnavailable})
	res, body := writeRPH(t, ada, addr(0), "1.1.1")
	expectStatus(t, res, body, http.StatusServiceUnavailable, "your limit is untouched")
	_, body = ada.get("/teachers/week/2026-03-02")
	expectAll(t, body, "10 of 10 trial RPHs left")
	writeN(t, ada, addr, 0, 1)
	_, body = ada.get("/teachers/week/2026-03-02")
	expectAll(t, body, "9 of 10 trial RPHs left")
}

func TestTwoWritesAtTheLimitAtOnceLetOnlyOnePassAndAFailureGivesItsPlaceBack(t *testing.T) {
	t.Parallel()
	_, ada, addr := limitTeacher(t)
	writeN(t, ada, addr, 0, 9)

	// The tenth is being written (the AI has not answered) when another is pressed: it is refused, not written too.
	hold := make(chan struct{})
	ada.ai.ReplyRPHs(testutil.FakeRPHReply{RPH: testutil.FakeRPH, Hold: hold})
	_, body := ada.get(addr(9) + "/write")
	ids, _ := spBoxes(body)
	var wg sync.WaitGroup
	wg.Add(1)
	var first *http.Response
	go func() {
		defer wg.Done()
		first, _ = ada.post(addr(9)+"/write", url.Values{"sp": {ids["1.1.1"]}})
	}()
	for len(ada.ai.RPHRequests()) < 10 {
		time.Sleep(5 * time.Millisecond)
	}
	res, body := ada.post(addr(10)+"/write", url.Values{"sp": {ids["1.1.1"]}})
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "You have used all 10 RPHs")
	close(hold)
	wg.Wait()
	if first.StatusCode != http.StatusSeeOther {
		t.Errorf("the write in progress got %d, want 303", first.StatusCode)
	}
	if n := len(ada.ai.RPHRequests()); n != 10 {
		t.Errorf("the writer was asked %d times, want 10", n)
	}

	// A write in progress that fails gives its place back.
	_, ada2, addr2 := limitTeacher(t)
	writeN(t, ada2, addr2, 0, 9)
	ada2.ai.ReplyRPHs(testutil.FakeRPHReply{Err: aiwriter.ErrUnavailable})
	res, body = writeRPH(t, ada2, addr2(9), "1.1.1")
	expectStatus(t, res, body, http.StatusServiceUnavailable, "")
	writeN(t, ada2, addr2, 9, 10)
}

func TestWritesAtTheSameMomentWithOnePlaceLeftLetExactlyOnePass(t *testing.T) {
	t.Parallel()
	_, ada, addr := limitTeacher(t)
	writeN(t, ada, addr, 0, 9)

	// Twenty presses reach the limit together, with one place left: one is let through, and the count shows it.
	if got := ada.application.ReserveRPHWrites(context.Background(), ada.learnerID("ada@example.com"), 20); got != 1 {
		t.Errorf("%d writes passed the last place at once, want 1", got)
	}
	_, body := ada.get("/teachers/week/2026-03-02")
	expectAll(t, body, "0 of 10 trial RPHs left")
}

func TestTheAdminWritesWithoutALimitAndIsShownNone(t *testing.T) {
	t.Parallel()
	admin := rphAdmin(t)
	ref := strings.TrimPrefix(slotRef(t, admin, 0), "/teachers/schedule/")
	addr := func(n int) string {
		return "/teachers/rph/" + mon2.AddDate(0, 0, 7*n).Format(time.DateOnly) + "/" + ref
	}
	writeN(t, admin, addr, 0, 41)
	_, body := admin.get("/teachers/week/2026-03-02")
	expectNone(t, body, "RPHs left")
	_, body = admin.get(addr(41) + "/write")
	expectNone(t, body, "RPHs left")
}

func TestATeacherWhoseTrialAndProHaveEndedStillReadsTheirRPHsAndWriteLeadsToPaying(t *testing.T) {
	t.Parallel()
	admin, ada, addr := limitTeacher(t)
	writeN(t, ada, addr, 0, 1)
	admin.ageTrial(20)

	for _, page := range []string{addr(0), "/teachers/week/2026-03-02", "/teachers/year"} {
		res, body := ada.get(page)
		expectStatus(t, res, body, http.StatusOK, "")
	}
	_, body := ada.get(addr(0))
	expectAll(t, body, "Objektif")
	_, body = ada.get("/teachers/week/2026-03-02")
	expectAll(t, body, `href="`+addr(0)+`"`, "Open RPH", "Your free trial has ended")
	expectNone(t, body, "RPHs left", addr(0)+"/write")

	// Write on a Slot leads to the pay page.
	res, body := ada.get(addr(1) + "/write")
	expectRedirect(t, res, body, "/teachers")
	_, body = ada.get("/teachers")
	expectAll(t, body, "Continue with Teachers Portal Pro")

	// A Teacher who had Pro and let it end is told so.
	admin.giveTeacherPro("ada@example.com", "month")
	if _, err := admin.db.Exec(`UPDATE teacher_pro_periods SET starts_at = now() - interval '40 days', ends_at = now() - interval '10 days'`); err != nil {
		t.Fatal(err)
	}
	_, body = ada.get("/teachers/week/2026-03-02")
	expectAll(t, body, "Your Teachers Portal Pro has ended")
}

func TestTheRPHLimitIsInMalayWhenTheLanguageIsMalay(t *testing.T) {
	t.Parallel()
	_, ada, addr := limitTeacher(t)
	_, body := ada.getAsking("/teachers/week/2026-03-02", "ms")
	expectAll(t, body, "10 daripada 10 RPH percubaan tinggal")
	writeN(t, ada, addr, 0, 10)
	_, body = ada.getAsking(addr(10)+"/write", "ms")
	expectAll(t, body, "Anda telah menggunakan semua 10 RPH")
}

func TestARewriteCountsAgainstTheLimitAndIsRefusedPastItWhileAFailedOneGivesItsPlaceBack(t *testing.T) {
	t.Parallel()
	_, ada, addr := limitTeacher(t)
	writeN(t, ada, addr, 0, 9)
	res, body := ada.post(addr(0)+"/rewrite", url.Values{}) // the tenth write is a rewrite
	expectRedirect(t, res, body, addr(0))
	_, body = ada.get("/teachers/week/2026-03-02")
	expectAll(t, body, "0 of 10 trial RPHs left")

	asked := len(ada.ai.RPHRequests())
	res, body = ada.post(addr(1)+"/rewrite", url.Values{})
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "You have used all 10 RPHs of your free trial")
	if n := len(ada.ai.RPHRequests()); n != asked {
		t.Errorf("the writer was asked %d times past the limit, want none", n-asked)
	}
}

func TestAFailedRewriteDoesNotCountAgainstTheLimit(t *testing.T) {
	t.Parallel()
	_, ada, addr := limitTeacher(t)
	writeN(t, ada, addr, 0, 1)
	ada.ai.ReplyRPHs(testutil.FakeRPHReply{Err: aiwriter.ErrUnavailable})
	res, body := ada.post(addr(0)+"/rewrite", url.Values{})
	expectStatus(t, res, body, http.StatusServiceUnavailable, "")
	_, body = ada.get("/teachers/week/2026-03-02")
	expectAll(t, body, "9 of 10 trial RPHs left")
}
