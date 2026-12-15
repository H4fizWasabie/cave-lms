package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestDeletingAnRPHEmptiesItsSlotOnThatDayOnlyAndTheSlotCanBeWrittenAgain(t *testing.T) {
	t.Parallel()
	s, address := writtenRPH(t)
	next := slotAddress(t, s, "2026-03-09", 0)
	res, body := writeRPH(t, s, next, "1.1.2")
	expectRedirect(t, res, body, next)
	_, body = s.get(address)
	expectAll(t, body, `action="`+address+`/delete"`, "Delete")

	res, body = s.post(address+"/delete", url.Values{})
	expectRedirect(t, res, body, "/teachers/week/2026-03-02")
	expectNotFound(t, s, address)
	_, body = s.get("/teachers/week/2026-03-02")
	expectAll(t, body, "0 / 1 RPH", address+"/write")
	expectNone(t, body, "Open RPH")
	if res, _ := s.get(next); res.StatusCode != http.StatusOK {
		t.Errorf("the Slot's RPH of the next week got %d after deleting this week's, want it kept", res.StatusCode)
	}

	// Empty again, the Slot is written again, and what was deleted is gone for good.
	res, body = writeRPH(t, s, address, "1.1.1")
	expectRedirect(t, res, body, address)
	if res, _ := s.post(slotAddress(t, s, "2026-03-16", 0)+"/delete", url.Values{}); res.StatusCode != http.StatusNotFound {
		t.Errorf("deleting a Slot with no RPH got %d, want 404", res.StatusCode)
	}
}

func TestAnRPHWhoseSlotWasRemovedFromMyScheduleIsListedUnderItsDayStillOpensAndIsNotCounted(t *testing.T) {
	t.Parallel()
	s, address := writtenRPH(t)
	ref := strings.TrimPrefix(address, "/teachers/rph/2026-03-02/")
	res, body := s.post("/teachers/schedule/"+ref+"/delete", nil)
	expectRedirect(t, res, body, "/teachers/schedule")

	_, body = s.get("/teachers/week/2026-03-02")
	expectAll(t, body, "No Slots", `href="`+address+`"`, "Sains", "5 Bestari", "07:30 – 08:30", "no longer in My schedule", "No reflection")
	expectNone(t, body, "/ 1 RPH", address+"/write")
	res, body = s.get(address)
	expectStatus(t, res, body, http.StatusOK, "Sains")

	// It stays on its own day: the week after has none of it.
	_, body = s.get("/teachers/week/2026-03-09")
	expectNone(t, body, address, "no longer in My schedule")

	// Its reflection can still be typed, and then it is not marked.
	form := editorForm(t, s, address)
	form.Set("reflection", "Done.")
	res, body = s.post(address, form)
	expectRedirect(t, res, body, address)
	_, body = s.get("/teachers/week/2026-03-02")
	expectAll(t, body, `href="`+address+`"`)
	expectNone(t, body, "No reflection")

	// Deleting it empties the day of it.
	res, body = s.post(address+"/delete", url.Values{})
	expectRedirect(t, res, body, "/teachers/week/2026-03-02")
	_, body = s.get("/teachers/week/2026-03-02")
	expectNone(t, body, address)
}
