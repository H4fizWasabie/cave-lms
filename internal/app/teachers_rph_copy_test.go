package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/testutil"
)

// copyRPH presses Copy here on the Slot with ref on date, from the copy page of the RPH at address.
func copyRPH(s *site, address, date, ref string) (*http.Response, string) {
	return s.post(address+"/copy", url.Values{"date": {date}, "ref": {ref}})
}

// refOfAddress is the Slot ref at the end of an RPH's address.
func refOfAddress(address string) string { return address[strings.LastIndex(address, "/")+1:] }

func TestCopyingAnRPHToAnotherSlotOfTheWeekTakesThatSlotsDateTimeClassesAndMuridAndLeavesTheReflectionBehind(t *testing.T) {
	t.Parallel()
	s, src := writtenRPH(t)
	form := editorForm(t, s, src)
	form.Set("reflection", "Mine, for 5 Bestari.")
	res, body := s.post(src, form)
	expectRedirect(t, res, body, src)
	res, body = s.addSlot(slotForm("day", "3", "classes", "5 Cemerlang", "murid", "28", "start", "09:00", "end", "10:00"))
	expectRedirect(t, res, body, "/teachers/schedule")
	dst := slotAddress(t, s, "2026-03-04", 1)

	_, body = s.get(src + "/copy")
	expectAll(t, body, "Copy to another Slot", "Wednesday", "09:00 – 10:00", "5 Cemerlang", `name="date" value="2026-03-04"`, `name="ref" value="`+refOfAddress(dst)+`"`)
	expectNone(t, body, `name="ref" value="`+refOfAddress(src)+`"`) // the Slot it is copied from is written, so no target

	res, body = copyRPH(s, src, "2026-03-04", refOfAddress(dst))
	expectRedirect(t, res, body, dst)
	_, body = s.get(dst)
	expectAll(t, body, "Wednesday 4 Mar 2026", "09:00 – 10:00", "5 Cemerlang", "28 murid")
	expectNone(t, body, "07:30 – 08:30", "32 murid")
	_, got := headingsOf(body)
	_, want := headingsOf(pageOf(s, src))
	for i := range got[:11] {
		if got[i] != want[i] {
			t.Errorf("the copy's heading %d reads %q, want the original's %q", i, got[i], want[i])
		}
	}
	if got[11] != "" {
		t.Errorf("the copy's reflection is %q, want it empty: it is about another lesson", got[11])
	}
	_, texts := headingsOf(pageOf(s, src))
	if texts[11] != "Mine, for 5 Bestari." {
		t.Errorf("the original's reflection is %q after copying, want it kept", texts[11])
	}

	// A copy is no write: the AI was asked once, and the week counts both RPHs.
	if n := len(s.ai.RPHRequests()); n != 1 {
		t.Errorf("the writer was asked %d times, want only the one write", n)
	}
	_, body = s.get("/teachers/week/2026-03-02")
	expectAll(t, body, "2 / 2 RPH")
	// The copy counts as taught to its class: its next lesson follows on.
	expectTicked(t, s, slotAddress(t, s, "2026-03-11", 1), "1.1.2")
	// With both Slots full there is nowhere left to copy it to this week.
	_, body = s.get(src + "/copy")
	expectAll(t, body, "No empty Slot")
}

func pageOf(s *site, address string) string {
	_, body := s.get(address)
	return body
}

func TestAnRPHCanBeCopiedToASlotOfAnotherWeekFoundByStepping(t *testing.T) {
	t.Parallel()
	s, src := writtenRPH(t)
	_, body := s.get(src + "/copy")
	expectAll(t, body, `href="`+src+`/copy?week=2026-03-09"`, `href="`+src+`/copy?week=2026-02-23"`)
	expectAll(t, body, "No empty Slot")

	_, body = s.get(src + "/copy?week=2026-03-09")
	next := slotAddress(t, s, "2026-03-09", 0)
	expectAll(t, body, "Week of 9 Mar", "Monday", "07:30 – 08:30", `name="date" value="2026-03-09"`, `name="ref" value="`+refOfAddress(next)+`"`)
	res, body := copyRPH(s, src, "2026-03-09", refOfAddress(next))
	expectRedirect(t, res, body, next)
	_, body = s.get(next)
	expectAll(t, body, "Monday 9 Mar 2026", "32 murid", testutil.FakeRPH.Objectives)
}

func TestACopyIsRefusedForASlotThatIsFullNotASchoolDayADayOffAnotherSubjectOrYearOrNotThere(t *testing.T) {
	t.Parallel()
	s, src := writtenRPH(t)
	s.addSlot(slotForm("day", "3", "start", "09:00", "end", "10:00"))
	s.addSlot(slotForm("day", "3", "start", "10:00", "end", "11:00", "subject", "Matematik"))
	s.addSlot(slotForm("day", "3", "start", "11:00", "end", "12:00", "year", "Y5"))
	s.addSlot(slotForm("day", "4", "start", "09:00", "end", "10:00"))
	wed, maths, y5, thu := slotAddress(t, s, "2026-03-04", 1), slotAddress(t, s, "2026-03-04", 2), slotAddress(t, s, "2026-03-04", 3), slotAddress(t, s, "2026-03-05", 4)

	// Another subject's or year's Slot is not offered, and not accepted.
	_, body := s.get(src + "/copy")
	expectAll(t, body, "09:00 – 10:00")
	expectNone(t, body, "10:00 – 11:00", "11:00 – 12:00")
	for _, target := range []struct{ date, address string }{{"2026-03-04", maths}, {"2026-03-04", y5}} {
		res, body := copyRPH(s, src, target.date, refOfAddress(target.address))
		expectStatus(t, res, body, http.StatusUnprocessableEntity, "cannot take this RPH")
		expectNotFound(t, s, target.address)
	}
	// A Day off is not offered, and not accepted.
	s.dayOff("2026-03-05")
	_, body = s.get(src + "/copy")
	expectNone(t, body, `value="2026-03-05"`)
	res, body := copyRPH(s, src, "2026-03-05", refOfAddress(thu))
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "cannot take this RPH")
	// A Slot that is not on that day, a date that is none, and a Slot ref that is no number are refused.
	for _, v := range []url.Values{{"date": {"2026-03-06"}, "ref": {refOfAddress(wed)}}, {"date": {"soon"}, "ref": {refOfAddress(wed)}}, {"date": {"2026-03-04"}, "ref": {"x"}}, {}} {
		res, body = s.post(src+"/copy", v)
		expectStatus(t, res, body, http.StatusUnprocessableEntity, "cannot take this RPH")
	}
	// A Slot that already has an RPH is not overwritten.
	res, body = writeRPH(t, s, wed, "1.1.2")
	expectRedirect(t, res, body, wed)
	res, body = copyRPH(s, src, "2026-03-04", refOfAddress(wed))
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "cannot take this RPH")
	_, texts := headingsOf(pageOf(s, wed))
	if !strings.Contains(texts[2], "1.1.2") {
		t.Errorf("the full Slot's RPH now reads %q, want it left alone", texts[2])
	}
	// Nothing was written for the refused ones, and the AI was asked for the two writes only.
	if n := len(s.ai.RPHRequests()); n != 2 {
		t.Errorf("the writer was asked %d times, want 2", n)
	}
	// An RPH that is not there cannot be copied.
	if res, _ := copyRPH(s, slotAddress(t, s, "2026-03-09", 0), "2026-03-04", refOfAddress(wed)); res.StatusCode != http.StatusNotFound {
		t.Errorf("copying a Slot with no RPH got %d, want 404", res.StatusCode)
	}
}
