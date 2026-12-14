package app_test

import (
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// yearTakwim is a Group B Takwim for 2026 as the Admin's form posts it: term 1 from 5 January to 20 March (M1 to M11), a school
// holiday to 29 March, term 2 from 30 March to 10 April (M12 and M13), a public holiday of Selangor on Monday 9 March and one
// of Johor on Monday 16 March.
func yearTakwim() url.Values {
	form := groupBYear()
	form["public_date"] = []string{"2026-03-09", "2026-03-16"}
	form["public_name"] = []string{"Hari Contoh", "Hari Johor"}
	form["public_states_0"] = []string{"selangor"}
	form["public_states_1"] = []string{"johor"}
	return withDo(form, "save")
}

// teacherWithTakwim is myScheduleAdmin in Selangor with the 2026 Takwim saved and a Monday Slot of Sains from the week of 2 March.
func teacherWithTakwim(t *testing.T) *site {
	t.Helper()
	s := myScheduleAdmin(t, "selangor", mon2)
	res, body := s.post("/admin/takwim/2026/B", yearTakwim())
	expectStatus(t, res, body, http.StatusSeeOther, "")
	res, body = s.addSlot(slotForm())
	expectRedirect(t, res, body, "/teachers/schedule")
	return s
}

var yearItems = regexp.MustCompile(`(?s)<h2 id="term-\d+">(.*?)</h2>|<a class="yr-week[^"]*" href="/teachers/week/[^"]*"[^>]*>(.*?)</a>|<p class="yr-holiday">(.*?)</p>`)

// yearOf reads the year page as one line per term heading, School week and holiday band, in order.
func yearOf(t *testing.T, s *site, path, lang string) []string {
	t.Helper()
	res, body := s.getAsking(path, lang)
	expectStatus(t, res, body, http.StatusOK, "")
	var out []string
	for _, m := range yearItems.FindAllStringSubmatch(body, -1) {
		out = append(out, plain(m[1]+m[2]+m[3]))
	}
	return out
}

func expectYear(t *testing.T, s *site, path, lang string, want ...string) {
	t.Helper()
	if got := yearOf(t, s, path, lang); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s shows:\n%s\nwant:\n%s", path, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

var weekItems = regexp.MustCompile(`(?s)<div class="sched-slot[^"]*">(.*?)</div>|<p class="sched-(?:note|none)">(.*?)</p>`)

// weekDaysOf reads the week page as one line per Slot or note, each after its day's heading.
func weekDaysOf(t *testing.T, s *site, path, lang string) []string {
	t.Helper()
	res, body := s.getAsking(path, lang)
	expectStatus(t, res, body, http.StatusOK, "")
	var out []string
	for _, d := range regexp.MustCompile(`(?s)<section class="wk-day[^"]*"[^>]*>(.*?)</section>`).FindAllStringSubmatch(body, -1) {
		name := plain(regexp.MustCompile(`(?s)<h2[^>]*>(.*?)</h2>`).FindStringSubmatch(d[1])[1])
		for _, m := range weekItems.FindAllStringSubmatch(d[1], -1) {
			out = append(out, name+": "+plain(m[1]+m[2]))
		}
	}
	return out
}

func expectWeekPage(t *testing.T, s *site, path, lang string, want ...string) {
	t.Helper()
	if got := weekDaysOf(t, s, path, lang); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s shows:\n%s\nwant:\n%s", path, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestTheSchoolYearIsAGridOfNumberedSchoolWeeksByTermWithHolidayBandsRPHsAndSlotsPerWeekAndTheCurrentWeekMarked(t *testing.T) {
	t.Parallel()
	s := teacherWithTakwim(t)
	// The Slot is from the week of 2 March (M9), so the weeks before have none; Hari Contoh (Selangor) takes M10's only Monday
	// and Hari Johor, another state's, takes nothing from this Teacher.
	expectYear(t, s, "/teachers/year", "en",
		"Term 1",
		"M1 5 Jan – 9 Jan No Slots", "M2 12 Jan – 16 Jan No Slots", "M3 19 Jan – 23 Jan No Slots", "M4 26 Jan – 30 Jan No Slots",
		"M5 2 Feb – 6 Feb No Slots", "M6 9 Feb – 13 Feb No Slots", "M7 16 Feb – 20 Feb No Slots", "M8 23 Feb – 27 Feb No Slots",
		"M9 2 Mar – 6 Mar This week 0 / 1 RPH", "M10 9 Mar – 13 Mar No Slots", "M11 16 Mar – 20 Mar 0 / 1 RPH",
		"School holiday 21 Mar – 29 Mar",
		"Term 2",
		"M12 30 Mar – 3 Apr 0 / 1 RPH", "M13 6 Apr – 10 Apr 0 / 1 RPH")
	_, body := s.get("/teachers/year")
	expectAll(t, body, "School year 2026", "Selangor · Group B · 13 School weeks", `href="/teachers/week/2026-03-02" aria-current="date"`,
		`<a class="yr-week now"`, `href="/teachers/week/2026-03-30"`)
	if n := strings.Count(body, `aria-current="date"`); n != 1 {
		t.Errorf("%d weeks marked as the current one, want 1", n)
	}
	expectNone(t, body, "style=")

	// The same page under its year, and the clock's Malaysia date picks the year: a Friday evening in UTC is Saturday.
	if got, want := yearOf(t, s, "/teachers/year/2026", "en"), yearOf(t, s, "/teachers/year", "en"); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("/teachers/year/2026 shows %v, want what /teachers/year does", got)
	}
	s.application.SetClock(func() time.Time { return time.Date(2026, 12, 31, 17, 0, 0, 0, time.UTC) }) // 1 January 2027 in Malaysia
	_, body = s.get("/teachers/year")
	expectAll(t, body, "School year 2027")
}

func TestAWeekShowsItsDaysWithTheirSlotsAndNoneOnHolidaysOrTheTeachersStatesPublicHolidays(t *testing.T) {
	t.Parallel()
	s := teacherWithTakwim(t)
	s.addSlot(slotForm("day", "3", "subject", "Matematik", "year", "Y5", "classes", "5 Dinamik", "murid", "32"))
	expectWeekPage(t, s, "/teachers/week/2026-03-02", "en",
		"Monday 2 Mar: 07:30 – 08:30 Sains · Year 4 5 Bestari", "Tuesday 3 Mar: No Slots",
		"Wednesday 4 Mar: 07:30 – 08:30 Matematik · Year 5 5 Dinamik 32 murid", "Thursday 5 Mar: No Slots", "Friday 6 Mar: No Slots")
	_, body := s.get("/teachers/week/2026-03-02")
	expectAll(t, body, "School week M9", "2 Mar 2026 – 6 Mar 2026", "Term 1", "0 / 2")

	// Hari Contoh is Selangor's: the Teacher's Monday has no Slot and says why, while Wednesday's is unchanged.
	expectWeekPage(t, s, "/teachers/week/2026-03-09", "en",
		"Monday 9 Mar: Public holiday: Hari Contoh", "Tuesday 10 Mar: No Slots",
		"Wednesday 11 Mar: 07:30 – 08:30 Matematik · Year 5 5 Dinamik 32 murid", "Thursday 12 Mar: No Slots", "Friday 13 Mar: No Slots")
	// Hari Johor is not.
	_, body = s.get("/teachers/week/2026-03-16")
	expectAll(t, body, "07:30 – 08:30", "Sains")
	expectNone(t, body, "Hari Johor")

	// A week of school holiday has no days at all.
	res, body := s.get("/teachers/week/2026-03-23")
	expectStatus(t, res, body, http.StatusOK, "School holiday")
	expectAll(t, body, "Week of 23 Mar 2026")
	expectNone(t, body, `<section class="wk-day`, "Sains", "School week M")
}

func TestAWeekStepsToThePreviousAndNextWeekAndBackToTheCurrentOne(t *testing.T) {
	t.Parallel()
	s := teacherWithTakwim(t)
	_, body := s.get("/teachers/week/2026-03-09")
	expectAll(t, body, `href="/teachers/week/2026-03-02" aria-label="Previous week"`, `href="/teachers/week/2026-03-16" aria-label="Next week"`,
		`href="/teachers/week/2026-03-02">This week`, `href="/teachers/year/2026"`, "Whole year")
	// Any day of a week is that week, and a weekend is the next.
	expectWeekPage(t, s, "/teachers/week/2026-03-04", "en", weekDaysOf(t, s, "/teachers/week/2026-03-02", "en")...)
	_, body = s.get("/teachers/week/2026-03-07")
	expectAll(t, body, "School week M10", `aria-label="Previous week"`)
	// Steps run through the school holiday week, which shows as one, and across the year's end.
	_, body = s.get("/teachers/week/2026-03-16")
	expectAll(t, body, `href="/teachers/week/2026-03-23" aria-label="Next week"`)
	_, body = s.get("/teachers/week/2026-12-28")
	expectAll(t, body, `href="/teachers/week/2026-12-21" aria-label="Previous week"`, `href="/teachers/week/2027-01-04" aria-label="Next week"`)

	for _, path := range []string{"/teachers/week/soon", "/teachers/week/2026-02-30", "/teachers/week/2026-3-2", "/teachers/week/", "/teachers/year/1999", "/teachers/year/2101", "/teachers/year/abc"} {
		if res, _ := s.get(path); res.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s got %d, want 404", path, res.StatusCode)
		}
	}
}

func TestWithNoTakwimForTheYearTheWeeksArePlainUnnumberedAndHaveNoHolidays(t *testing.T) {
	t.Parallel()
	s := myScheduleAdmin(t, "kedah", wed4) // Group A: Sunday to Thursday
	s.addSlot(slotForm("day", "0"))
	got := yearOf(t, s, "/teachers/year", "en")
	if len(got) != 53 {
		t.Fatalf("%d plain weeks, want the 53 whose last school day is in 2026", len(got))
	}
	for i, want := range map[int]string{0: "28 Dec – 1 Jan No Slots", 9: "1 Mar – 5 Mar This week 0 / 1 RPH", 10: "8 Mar – 12 Mar 0 / 1 RPH", 52: "27 Dec – 31 Dec 0 / 1 RPH"} {
		if got[i] != want {
			t.Errorf("week %d shows %q, want %q", i, got[i], want)
		}
	}
	_, body := s.get("/teachers/year")
	expectAll(t, body, "School year 2026", "no Takwim for 2026", `href="/teachers/week/2025-12-28"`, `href="/teachers/week/2026-03-01" aria-current="date"`)
	expectNone(t, body, "Term 1", "School holiday", "<b>M")

	expectWeekPage(t, s, "/teachers/week/2026-03-01", "en",
		"Sunday 1 Mar: 07:30 – 08:30 Sains · Year 4 5 Bestari", "Monday 2 Mar: No Slots", "Tuesday 3 Mar: No Slots", "Wednesday 4 Mar: No Slots", "Thursday 5 Mar: No Slots")
	_, body = s.get("/teachers/week/2026-03-01")
	expectAll(t, body, "Week of 1 Mar 2026")
	expectNone(t, body, "School week M", "Term")

	// The Takwim, once entered, gives the weeks their numbers: the same Slot, the same week.
	res, body := s.post("/admin/takwim/2026/A", url.Values{"do": {"save"}, "term_start": {"2026-01-04"}, "term_end": {"2026-06-18"}})
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = s.get("/teachers/week/2026-03-01")
	expectAll(t, body, "School week M9")
	if got := weekDaysOf(t, s, "/teachers/week/2026-03-01", "en"); got[0] != "Sunday 1 Mar: 07:30 – 08:30 Sains · Year 4 5 Bestari" {
		t.Errorf("the numbered week starts %q", got[0])
	}
	if got := yearOf(t, s, "/teachers/year", "en"); got[0] != "Term 1" || got[1] != "M1 4 Jan – 8 Jan No Slots" {
		t.Errorf("year starts %v, want the numbered Takwim", got[:2])
	}
}

func TestThePortalHomeAsksForAStateBeforeItShowsAYearOrAWeek(t *testing.T) {
	t.Parallel()
	s := myScheduleAdmin(t, "", wed4)
	for _, path := range []string{"/teachers/year", "/teachers/year/2026", "/teachers/week/2026-03-02"} {
		res, body := s.get(path)
		expectStatus(t, res, body, http.StatusOK, "Choose your state")
		expectAll(t, body, `href="/teachers/profile"`)
		expectNone(t, body, `class="yr-week`, `<section class="wk-day`)
	}
	_, body := s.getAsking("/teachers/year", "ms")
	expectAll(t, body, "Pilih negeri anda")
}

func TestTheYearSwitcherOffersLastYearThisYearNextYearAndEveryYearWithATakwim(t *testing.T) {
	t.Parallel()
	s := myScheduleAdmin(t, "selangor", wed4)
	s.post("/admin/takwim/2023/B", url.Values{"do": {"save"}, "term_start": {"2023-01-02"}, "term_end": {"2023-03-10"}})
	s.post("/admin/takwim/2024/A", url.Values{"do": {"save"}, "term_start": {"2024-01-07"}, "term_end": {"2024-03-10"}}) // Group A's: not this Teacher's
	_, body := s.get("/teachers/year")
	expectInOrder(t, body, `href="/teachers/year/2023"`, `href="/teachers/year/2025"`, `href="/teachers/year/2026" aria-current="page"`, `href="/teachers/year/2027"`)
	expectNone(t, body, `href="/teachers/year/2024"`)

	// A past year, with its Takwim, is its own grid, with no week marked as the current one.
	expectYear(t, s, "/teachers/year/2023", "en", "Term 1", "M1 2 Jan – 6 Jan No Slots", "M2 9 Jan – 13 Jan No Slots", "M3 16 Jan – 20 Jan No Slots", "M4 23 Jan – 27 Jan No Slots",
		"M5 30 Jan – 3 Feb No Slots", "M6 6 Feb – 10 Feb No Slots", "M7 13 Feb – 17 Feb No Slots", "M8 20 Feb – 24 Feb No Slots", "M9 27 Feb – 3 Mar No Slots", "M10 6 Mar – 10 Mar No Slots")
	_, body = s.get("/teachers/year/2023")
	expectAll(t, body, `href="/teachers/year/2023" aria-current="page"`)
	expectNone(t, body, `aria-current="date"`, "yr-week now")
	// A year with none is plain weeks.
	_, body = s.get("/teachers/year/2027")
	expectAll(t, body, "School year 2027", "no Takwim for 2027", `href="/teachers/week/2027-01-04"`)
}

func TestTheNewPortalHomeIsAnAdminPreviewAndTodaysHomeIsUnchanged(t *testing.T) {
	t.Parallel()
	admin := myScheduleAdmin(t, "selangor", wed4)
	other := admin.second()
	other.loginAsNewLearner("Bea", "bea@example.com", teachersPassword)
	other.saveTeacherProfile("Sains", "Y4")
	for _, path := range []string{"/teachers/year", "/teachers/year/2026", "/teachers/week/2026-03-02"} {
		res, body := other.get(path)
		expectStatus(t, res, body, http.StatusNotFound, "")
	}
	res, body := other.get("/teachers")
	expectStatus(t, res, body, http.StatusOK, "RPH prompt")
	expectNone(t, body, "School year", `class="yr-week`)
}

func TestTheYearAndWeekAreInMalayWhenTheLanguageIsMalay(t *testing.T) {
	t.Parallel()
	s := teacherWithTakwim(t)
	got := yearOf(t, s, "/teachers/year", "ms")
	for _, want := range []string{"Penggal 1", "M9 2 Mac – 6 Mac Minggu ini 0 / 1 RPH", "M10 9 Mac – 13 Mac Tiada Slot", "Cuti sekolah 21 Mac – 29 Mac", "Penggal 2"} {
		if !slices.Contains(got, want) {
			t.Errorf("Malay year lacks %q in %v", want, got)
		}
	}
	_, body := s.getAsking("/teachers/year", "ms")
	expectAll(t, body, "Tahun persekolahan 2026", "Selangor · Kumpulan B · 13 minggu persekolahan")
	_, body = s.getAsking("/teachers/week/2026-03-09", "ms")
	expectAll(t, body, "Minggu persekolahan M10", "Penggal 1", "Minggu sebelum", "Minggu seterusnya", "Minggu ini", "Setahun")
	if got := weekDaysOf(t, s, "/teachers/week/2026-03-09", "ms"); got[0] != "Isnin 9 Mac: Cuti umum: Hari Contoh" {
		t.Errorf("Malay week starts %q", got[0])
	}
	_, body = s.getAsking("/teachers/week/2026-03-23", "ms")
	expectAll(t, body, "Minggu 23 Mac 2026", "Cuti sekolah")
	_, body = s.getAsking("/teachers/year/2027", "ms")
	expectAll(t, body, "Takwim 2027 belum dimasukkan")
}
