package app_test

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
)

// dayOff marks the date a Day off, as the week's button posts it; undoDayOff takes the mark back.
func (s *site) dayOff(date string) (*http.Response, string) {
	s.t.Helper()
	return s.post("/teachers/day-off/"+date, url.Values{})
}

func (s *site) undoDayOff(date string) (*http.Response, string) {
	s.t.Helper()
	return s.post("/teachers/day-off/"+date+"/delete", url.Values{})
}

func TestATeacherMarksASchoolDayAsADayOffAndItsSlotsNeedNoRPHAndLeaveTheWeeksCountUntilTheyUndoIt(t *testing.T) {
	t.Parallel()
	s := teacherWithTakwim(t)
	s.addSlot(slotForm("day", "3", "subject", "Matematik", "year", "Y5", "classes", "5 Dinamik"))
	_, body := s.get("/teachers/week/2026-03-02")
	expectAll(t, body, "0 / 2", `action="/teachers/day-off/2026-03-02"`, `action="/teachers/day-off/2026-03-04"`)
	expectNone(t, body, "/delete")

	res, body := s.dayOff("2026-03-02")
	expectRedirect(t, res, body, "/teachers/week/2026-03-02")
	expectWeekPage(t, s, "/teachers/week/2026-03-02", "en",
		"Monday 2 Mar: Day off: no RPH needed", "Monday 2 Mar: 07:30 – 08:30 Sains · Year 4 5 Bestari", "Tuesday 3 Mar: No Slots",
		"Wednesday 4 Mar: 07:30 – 08:30 Matematik · Year 5 5 Dinamik", "Thursday 5 Mar: No Slots", "Friday 6 Mar: No Slots")
	_, body = s.get("/teachers/week/2026-03-02")
	expectAll(t, body, "0 / 1", `action="/teachers/day-off/2026-03-02/delete"`, `action="/teachers/day-off/2026-03-04"`)
	expectNone(t, body, `action="/teachers/day-off/2026-03-02"`)
	// The grid counts the same, and only that week's.
	got := yearOf(t, s, "/teachers/year", "en")
	for _, want := range []string{"M9 2 Mar – 6 Mar This week 0 / 1 RPH", "M11 16 Mar – 20 Mar 0 / 2 RPH"} {
		if !slices.Contains(got, want) {
			t.Errorf("year lacks %q in %v", want, got)
		}
	}

	// Marking again changes nothing; a week whose every Slot is off has none left to count.
	res, body = s.dayOff("2026-03-02")
	expectRedirect(t, res, body, "/teachers/week/2026-03-02")
	s.dayOff("2026-03-04")
	if got := yearOf(t, s, "/teachers/year", "en"); !slices.Contains(got, "M9 2 Mar – 6 Mar This week No Slots") {
		t.Errorf("year with every Slot of M9 off shows %v", got)
	}

	// Undo brings the Slots back into the count, and undoing what is not marked is no harm.
	for _, d := range []string{"2026-03-02", "2026-03-04", "2026-03-04"} {
		res, body = s.undoDayOff(d)
		expectRedirect(t, res, body, "/teachers/week/"+d)
	}
	_, body = s.get("/teachers/week/2026-03-02")
	expectAll(t, body, "0 / 2")
	expectNone(t, body, "no RPH needed", "/delete")
	if got := yearOf(t, s, "/teachers/year", "en"); !slices.Contains(got, "M9 2 Mar – 6 Mar This week 0 / 2 RPH") {
		t.Errorf("year after undo shows %v", got)
	}
}

func TestOnlyASchoolDayCanBeADayOffNotAHolidayAPublicHolidayAWeekendOrABadDate(t *testing.T) {
	t.Parallel()
	s := teacherWithTakwim(t)
	for _, date := range []string{
		"2026-03-09", // Hari Contoh, a public holiday of Selangor
		"2026-03-24", // school holiday
		"2026-04-13", // after the last term
		"2026-03-07", // Saturday
		"2026-03-08", // Sunday
	} {
		res, body := s.dayOff(date)
		expectStatus(t, res, body, http.StatusUnprocessableEntity, "")
	}
	// Hari Johor is another state's, so this Teacher has school that day.
	res, body := s.dayOff("2026-03-16")
	expectRedirect(t, res, body, "/teachers/week/2026-03-16")
	for _, date := range []string{"soon", "2026-02-30", "2026-3-2"} {
		for _, path := range []string{"/teachers/day-off/" + date, "/teachers/day-off/" + date + "/delete"} {
			if res, _ := s.post(path, url.Values{}); res.StatusCode != http.StatusNotFound {
				t.Errorf("POST %s got %d, want 404", path, res.StatusCode)
			}
		}
	}
	// A refused date leaves no mark behind.
	for _, path := range []string{"/teachers/week/2026-03-09", "/teachers/week/2026-03-23", "/teachers/week/2026-03-02"} {
		_, body = s.get(path)
		expectNone(t, body, "no RPH needed", "/delete")
	}
}

func TestADayOffFollowsTheTeachersStatesSchoolDaysInAWeekWithNoTakwim(t *testing.T) {
	t.Parallel()
	s := myScheduleAdmin(t, "kedah", wed4) // Group A: Sunday to Thursday, and no Takwim, so every one of them has school
	s.addSlot(slotForm("day", "0"))
	res, body := s.dayOff("2026-03-06") // Friday
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "")
	res, body = s.dayOff("2026-03-01")
	expectRedirect(t, res, body, "/teachers/week/2026-03-01")
	expectWeekPage(t, s, "/teachers/week/2026-03-01", "en",
		"Sunday 1 Mar: Day off: no RPH needed", "Sunday 1 Mar: 07:30 – 08:30 Sains · Year 4 5 Bestari", "Monday 2 Mar: No Slots", "Tuesday 3 Mar: No Slots",
		"Wednesday 4 Mar: No Slots", "Thursday 5 Mar: No Slots")
}

func TestADayOffIsTheTeachersOwnAndOnlyTheAdminPreviewCanMakeOne(t *testing.T) {
	t.Parallel()
	admin := teacherWithTakwim(t)
	other := admin.second()
	other.loginAsNewLearner("Bea", "bea@example.com", teachersPassword)
	other.saveTeacherProfile("Sains", "Y4")
	for _, path := range []string{"/teachers/day-off/2026-03-02", "/teachers/day-off/2026-03-02/delete"} {
		if res, _ := other.post(path, url.Values{}); res.StatusCode != http.StatusNotFound {
			t.Errorf("POST %s by a Teacher got %d, want 404", path, res.StatusCode)
		}
	}
	// Without a state there is no school day to mark.
	nostate := myScheduleAdmin(t, "", wed4)
	res, body := nostate.dayOff("2026-03-02")
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "")
}

func TestADayOffIsInMalayWhenTheLanguageIsMalay(t *testing.T) {
	t.Parallel()
	s := teacherWithTakwim(t)
	s.dayOff("2026-03-02")
	if got := weekDaysOf(t, s, "/teachers/week/2026-03-02", "ms"); got[0] != "Isnin 2 Mac: Hari tidak mengajar: tiada RPH diperlukan" {
		t.Errorf("Malay Day off shows %q", got[0])
	}
	_, body := s.getAsking("/teachers/week/2026-03-02", "ms")
	expectAll(t, body, "Batalkan hari tidak mengajar")
	_, body = s.getAsking("/teachers/week/2026-03-04", "ms")
	expectAll(t, body, "Tandakan hari tidak mengajar")
}
