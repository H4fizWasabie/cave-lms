package app_test

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Mondays of March 2026: Group B's School weeks start on them, and Group A's on the Sunday before.
var (
	mon2, mon9, mon16 = at("2026-03-02"), at("2026-03-09"), at("2026-03-16")
	wed4              = at("2026-03-04 12:00")
)

// at is a Malaysia-time moment, "2026-03-02" meaning its midday.
func at(s string) time.Time {
	if len(s) == len("2026-03-02") {
		s += " 12:00"
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", s, time.FixedZone("MYT", 8*60*60))
	if err != nil {
		panic(err)
	}
	return t
}

// myScheduleAdmin is the Admin, who sees the redesigned portal while it is a preview (#665), with a Teacher profile of
// Sains and Matematik, Year 4 and 5, in the state given ("" for none), and the clock at now.
func myScheduleAdmin(t *testing.T, state string, now time.Time) *site {
	t.Helper()
	s := newDSKPAdmin(t)
	res, body := s.post("/teachers/profile", url.Values{"subjects": {"Sains, Matematik"}, "years": {"Y4", "Y5"}, "state": {state}})
	expectRedirect(t, res, body, "/teachers")
	s.application.SetClock(func() time.Time { return now })
	return s
}

// slotForm is a valid Slot form for Monday 07:30 to 08:30, Sains in Year 4 for 5 Bestari, with changes applied.
func slotForm(changes ...string) url.Values {
	v := url.Values{"day": {"1"}, "start": {"07:30"}, "end": {"08:30"}, "subject": {"Sains"}, "year": {"Y4"}, "classes": {"5 Bestari"}, "murid": {""}}
	for i := 0; i+1 < len(changes); i += 2 {
		v.Set(changes[i], changes[i+1])
	}
	return v
}

func (s *site) addSlot(form url.Values) (*http.Response, string) {
	s.t.Helper()
	return s.post("/teachers/schedule", form)
}

var (
	scheduleDay  = regexp.MustCompile(`(?s)<section class="sched-day"[^>]*>(.*?)</section>`)
	scheduleSlot = regexp.MustCompile(`(?s)<a class="sched-slot[^"]*" href="/teachers/schedule/(\d+)">(.*?)</a>`)
	htmlTag      = regexp.MustCompile(`(?s)<[^>]*>`)
)

func plain(s string) string {
	return strings.Join(strings.Fields(htmlTag.ReplaceAllString(s, " ")), " ")
}

// scheduleOf reads My schedule's page as "Monday: 07:30 – 08:30 Sains · Year 4 5 Bestari" lines, one per Slot, and the day
// heading alone for a day with none, in order.
func scheduleOf(t *testing.T, body string) []string {
	t.Helper()
	var out []string
	for _, d := range scheduleDay.FindAllStringSubmatch(body, -1) {
		name := plain(regexp.MustCompile(`(?s)<h2[^>]*>(.*?)</h2>`).FindStringSubmatch(d[1])[1])
		slots := scheduleSlot.FindAllStringSubmatch(d[1], -1)
		if len(slots) == 0 {
			out = append(out, name)
		}
		for _, sl := range slots {
			out = append(out, name+": "+plain(sl[2]))
		}
	}
	return out
}

func expectSchedule(t *testing.T, s *site, lang string, want ...string) {
	t.Helper()
	res, body := s.getAsking("/teachers/schedule", lang)
	expectStatus(t, res, body, http.StatusOK, "")
	if got := scheduleOf(t, body); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("My schedule shows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// slotRef is the address of the Slot at index i on My schedule's page, in page order.
func slotRef(t *testing.T, s *site, i int) string {
	t.Helper()
	_, body := s.get("/teachers/schedule")
	slots := scheduleSlot.FindAllStringSubmatch(body, -1)
	if i >= len(slots) {
		t.Fatalf("page has %d Slots, want one at %d", len(slots), i)
	}
	return "/teachers/schedule/" + slots[i][1]
}

func (s *site) learnerID(email string) int64 {
	s.t.Helper()
	var id int64
	if err := s.db.QueryRow(`SELECT id FROM learners WHERE email = $1`, email).Scan(&id); err != nil {
		s.t.Fatal(err)
	}
	return id
}

// weekOf is the Slots in force in the School week starting on start, as the one function later tickets will ask.
func weekOf(t *testing.T, s *site, start string) []string {
	t.Helper()
	got, err := s.application.ScheduleOfWeek(context.Background(), s.learnerID("admin@example.com"), start)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func expectWeek(t *testing.T, s *site, start string, want ...string) {
	t.Helper()
	if got := weekOf(t, s, start); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("week of %s has:\n%s\nwant:\n%s", start, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestATeacherPicksTheirStateInTheTeacherProfileAndItIsKept(t *testing.T) {
	t.Parallel()
	teacher := newTeacher(t) // saved without a state: allowed, My schedule asks for it later
	_, body := teacher.get("/teachers/profile")
	expectAll(t, body, `<select id="state" name="state"`, `<option value="kedah">Kedah</option>`, `<option value="selangor">Selangor</option>`, `<option value="" selected>`)

	res, body := teacher.post("/teachers/profile", url.Values{"subjects": {"Sains"}, "years": {"Y4"}, "state": {"kedah"}})
	expectRedirect(t, res, body, "/teachers")
	_, body = teacher.get("/teachers/profile")
	expectAll(t, body, `<option value="kedah" selected>Kedah</option>`)

	res, body = teacher.post("/teachers/profile", url.Values{"subjects": {"Fizik"}, "years": {"Y4"}, "state": {"atlantis"}})
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "")
	expectAll(t, body, `value="Fizik"`, `role="alert"`)
	_, body = teacher.get("/teachers/profile")
	expectAll(t, body, `<option value="kedah" selected>Kedah</option>`, `value="Sains"`)

	_, body = teacher.getAsking("/teachers/profile", "ms")
	expectAll(t, body, `for="state">Negeri</label>`)
}

func TestMyScheduleAsksForAStateBeforeItShowsTheWeek(t *testing.T) {
	t.Parallel()
	s := myScheduleAdmin(t, "", wed4)
	res, body := s.get("/teachers/schedule")
	expectStatus(t, res, body, http.StatusOK, "My schedule")
	expectAll(t, body, `href="/teachers/profile"`, "Choose your state")
	expectNone(t, body, `name="classes"`, `class="sched-day"`)
	res, body = s.addSlot(slotForm())
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Choose your state")
	_, body = s.getAsking("/teachers/schedule", "ms")
	expectAll(t, body, "Pilih negeri anda")

	nobody := newDSKPAdmin(t) // an Admin with no Teacher profile at all is asked the same
	res, body = nobody.get("/teachers/schedule")
	expectStatus(t, res, body, http.StatusOK, "Choose your state")
}

func TestMyScheduleRunsSundayToThursdayForAGroupAStateAndMondayToFridayForGroupB(t *testing.T) {
	t.Parallel()
	a := myScheduleAdmin(t, "kedah", wed4)
	expectSchedule(t, a, "en", "Sunday", "Monday", "Tuesday", "Wednesday", "Thursday")
	expectSchedule(t, a, "ms", "Ahad", "Isnin", "Selasa", "Rabu", "Khamis")
	_, body := a.get("/teachers/schedule")
	expectAll(t, body, `<option value="0">Sunday</option>`, `<option value="4">Thursday</option>`)
	expectNone(t, body, `<option value="5">`)

	b := myScheduleAdmin(t, "selangor", wed4)
	expectSchedule(t, b, "en", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday")
	_, body = b.get("/teachers/schedule")
	expectNone(t, body, `<option value="0">`)

	// Group A's Sunday is a school day: a Slot can be put on it.
	res, body := a.addSlot(slotForm("day", "0"))
	expectRedirect(t, res, body, "/teachers/schedule")
	expectSchedule(t, a, "en", "Sunday: 07:30 – 08:30 Sains · Year 4 5 Bestari", "Monday", "Tuesday", "Wednesday", "Thursday")
	res, body = b.addSlot(slotForm("day", "0")) // and Group B's is not
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "")
}

func TestATeacherAddsEditsAndRemovesSlotsWithSeveralClassesInOne(t *testing.T) {
	t.Parallel()
	s := myScheduleAdmin(t, "selangor", wed4)
	for _, f := range []url.Values{
		slotForm("day", "2", "start", "10:30", "end", "11:30", "subject", "matematik", "year", "Y5", "classes", " 5 Dinamik ,5 Bestari,,  5 dinamik ", "murid", "32"),
		slotForm("start", "08:30", "end", "09:30"),
		slotForm(),
	} {
		res, body := s.addSlot(f)
		expectRedirect(t, res, body, "/teachers/schedule")
	}
	// Slots sit under their day, in time order; the subject takes the profile's spelling and the classes are tidied.
	expectSchedule(t, s, "en",
		"Monday: 07:30 – 08:30 Sains · Year 4 5 Bestari",
		"Monday: 08:30 – 09:30 Sains · Year 4 5 Bestari",
		"Tuesday: 10:30 – 11:30 Matematik · Year 5 5 Dinamik, 5 Bestari 32 murid",
		"Wednesday", "Thursday", "Friday")

	// Edit: the form opens filled in, and a save changes the one Slot.
	edit := slotRef(t, s, 2)
	_, body := s.get(edit)
	expectAll(t, body, `value="10:30"`, `value="11:30"`, `value="5 Dinamik, 5 Bestari"`, `value="32"`, `<option value="2" selected>`, `<option value="Matematik" selected>`, `<option value="Y5" selected>`)
	res, body := s.post(edit, slotForm("day", "4", "start", "11:00", "end", "12:00", "subject", "Matematik", "year", "Y5", "classes", "5 Dinamik", "murid", ""))
	expectRedirect(t, res, body, "/teachers/schedule")
	expectSchedule(t, s, "en",
		"Monday: 07:30 – 08:30 Sains · Year 4 5 Bestari",
		"Monday: 08:30 – 09:30 Sains · Year 4 5 Bestari",
		"Tuesday", "Wednesday",
		"Thursday: 11:00 – 12:00 Matematik · Year 5 5 Dinamik",
		"Friday")

	// Remove one of the two Mondays.
	res, body = s.post(slotRef(t, s, 0)+"/delete", url.Values{})
	expectRedirect(t, res, body, "/teachers/schedule")
	expectSchedule(t, s, "en",
		"Monday: 08:30 – 09:30 Sains · Year 4 5 Bestari",
		"Tuesday", "Wednesday",
		"Thursday: 11:00 – 12:00 Matematik · Year 5 5 Dinamik",
		"Friday")
}

func TestMyScheduleRefusesABadSlotWithTheTypedValuesKeptInEnglishAndMalay(t *testing.T) {
	t.Parallel()
	s := myScheduleAdmin(t, "selangor", wed4)
	long := strings.Repeat("k", 61)
	for _, c := range []struct {
		name          string
		form          url.Values
		en, ms, field string
	}{
		{"end before start", slotForm("start", "09:00", "end", "08:00"), "The end must be after the start.", "Masa tamat mesti selepas masa mula.", "end"},
		{"end as start", slotForm("start", "09:00", "end", "09:00"), "The end must be after the start.", "Masa tamat mesti selepas masa mula.", "end"},
		{"no start", slotForm("start", ""), "Enter a start time and an end time.", "Masukkan masa mula dan masa tamat.", "start"},
		{"day off the school week", slotForm("day", "6"), "Pick a day of your school week.", "Pilih hari dalam minggu persekolahan anda.", "day"},
		{"day not a number", slotForm("day", "monday"), "Pick a day of your school week.", "Pilih hari dalam minggu persekolahan anda.", "day"},
		{"subject not in the profile", slotForm("subject", "Fizik"), "Pick one of the subjects in your Teacher profile.", "Pilih salah satu mata pelajaran dalam profil guru anda.", "subject"},
		{"year not in the profile", slotForm("year", "Y1"), "Pick one of the years in your Teacher profile.", "Pilih salah satu tahun dalam profil guru anda.", "year"},
		{"no class", slotForm("classes", " , "), "Enter one class, or up to 20 separated by commas, each up to 60 characters.", "Masukkan satu kelas, atau sehingga 20 diasingkan dengan koma, setiap satu sehingga 60 aksara.", "classes"},
		{"too many classes", slotForm("classes", "1A, 1B, 1C, 1D, 1E, 1F, 1G, 1H, 1I, 1J, 1K, 1L, 1M, 1N, 1O, 1P, 1Q, 1R, 1S, 1T, 1U"), "Enter one class, or up to 20 separated by commas, each up to 60 characters.", "Masukkan satu kelas, atau sehingga 20 diasingkan dengan koma, setiap satu sehingga 60 aksara.", "classes"},
		{"class too long", slotForm("classes", long), "Enter one class, or up to 20 separated by commas, each up to 60 characters.", "Masukkan satu kelas, atau sehingga 20 diasingkan dengan koma, setiap satu sehingga 60 aksara.", "classes"},
		{"murid zero", slotForm("murid", "0"), "Enter the number of murid as a whole number from 1 to 200, or leave it blank.", "Masukkan bilangan murid sebagai nombor bulat dari 1 hingga 200, atau biarkan kosong.", "murid"},
		{"murid negative", slotForm("murid", "-3"), "Enter the number of murid as a whole number from 1 to 200, or leave it blank.", "Masukkan bilangan murid sebagai nombor bulat dari 1 hingga 200, atau biarkan kosong.", "murid"},
		{"murid too many", slotForm("murid", "201"), "Enter the number of murid as a whole number from 1 to 200, or leave it blank.", "Masukkan bilangan murid sebagai nombor bulat dari 1 hingga 200, atau biarkan kosong.", "murid"},
		{"murid not a number", slotForm("murid", "ramai"), "Enter the number of murid as a whole number from 1 to 200, or leave it blank.", "Masukkan bilangan murid sebagai nombor bulat dari 1 hingga 200, atau biarkan kosong.", "murid"},
	} {
		for lang, want := range map[string]string{"en": c.en, "ms": c.ms} {
			res, body := s.postAsking("/teachers/schedule", lang, c.form)
			expectStatus(t, res, body, http.StatusUnprocessableEntity, want)
			expectAll(t, body, `id="`+c.field+`-err"`, `aria-invalid="true"`, `value="`+c.form.Get("start")+`"`)
			if c.name == "class too long" {
				continue
			}
			expectAll(t, body, `value="`+c.form.Get("classes")+`"`)
		}
		if t.Failed() {
			t.Fatalf("case %q", c.name)
		}
	}
	expectSchedule(t, s, "en", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday")

	res, body := s.addSlot(slotForm("murid", "200"))
	expectRedirect(t, res, body, "/teachers/schedule")
	// A refused edit comes back as the edit form, with what was typed, and changes nothing.
	edit := slotRef(t, s, 0)
	res, body = s.post(edit, slotForm("start", "09:00", "end", "08:00", "classes", "6 Cerdik"))
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "The end must be after the start.")
	expectAll(t, body, `value="6 Cerdik"`, `action="`+edit+`"`)
	expectSchedule(t, s, "en", "Monday: 07:30 – 08:30 Sains · Year 4 5 Bestari 200 murid", "Tuesday", "Wednesday", "Thursday", "Friday")
}

func TestASlotIsFoundOnlyInTheTeachersOwnScheduleAndTheNewPortalStaysAnAdminPreview(t *testing.T) {
	t.Parallel()
	admin := myScheduleAdmin(t, "selangor", wed4)
	admin.addSlot(slotForm())
	mine := slotRef(t, admin, 0)

	other := admin.second()
	other.loginAsNewLearner("Bea", "bea@example.com", teachersPassword)
	other.saveTeacherProfile("Sains", "Y4")
	for _, c := range []struct{ method, path string }{
		{"GET", "/teachers/schedule"}, {"POST", "/teachers/schedule"}, {"GET", mine}, {"POST", mine}, {"POST", mine + "/delete"},
	} {
		var res *http.Response
		var body string
		if c.method == "GET" {
			res, body = other.get(c.path)
		} else {
			res, body = other.post(c.path, slotForm())
		}
		expectStatus(t, res, body, http.StatusNotFound, "")
	}
	// The Admin's own Slot is not the Admin's when another account's ref is asked, nor when it never existed.
	for _, path := range []string{"/teachers/schedule/999999", "/teachers/schedule/abc"} {
		res, body := admin.get(path)
		expectStatus(t, res, body, http.StatusNotFound, "")
		res, body = admin.post(path+"/delete", url.Values{})
		expectStatus(t, res, body, http.StatusNotFound, "")
	}
	expectSchedule(t, admin, "en", "Monday: 07:30 – 08:30 Sains · Year 4 5 Bestari", "Tuesday", "Wednesday", "Thursday", "Friday")
}

func TestAChangeAppliesFromTheCurrentSchoolWeekAndEarlierWeeksKeepTheirSlots(t *testing.T) {
	t.Parallel()
	s := myScheduleAdmin(t, "selangor", mon2)
	s.addSlot(slotForm())                                   // week of 2 March: Monday Sains
	s.addSlot(slotForm("day", "2", "subject", "Matematik")) // and Tuesday Matematik
	expectWeek(t, s, "2026-03-02", "Mon 07:30-08:30 Sains Y4 5 Bestari", "Tue 07:30-08:30 Matematik Y4 5 Bestari")
	expectWeek(t, s, "2026-02-23") // nothing before the first Slot

	s.application.SetClock(func() time.Time { return mon9.Add(26 * time.Hour) }) // Tuesday the 10th
	_, body := s.get("/teachers/schedule")
	expectAll(t, body, "applies from the week starting 9 March 2026")
	s.post(slotRef(t, s, 0), slotForm("start", "09:00", "end", "10:00", "classes", "5 Cemerlang"))
	s.post(slotRef(t, s, 1)+"/delete", url.Values{})
	s.addSlot(slotForm("day", "5", "classes", "6 Cerdik"))

	expectWeek(t, s, "2026-03-02", "Mon 07:30-08:30 Sains Y4 5 Bestari", "Tue 07:30-08:30 Matematik Y4 5 Bestari") // last week unchanged
	expectWeek(t, s, "2026-03-09", "Mon 09:00-10:00 Sains Y4 5 Cemerlang", "Fri 07:30-08:30 Sains Y4 6 Cerdik")
	expectWeek(t, s, "2026-03-16", "Mon 09:00-10:00 Sains Y4 5 Cemerlang", "Fri 07:30-08:30 Sains Y4 6 Cerdik") // later weeks carry on

	// Two changes in one week are one version: the second builds on the first, and nothing is left between.
	var versions int
	if err := s.db.QueryRow(`SELECT count(*) FROM teacher_schedules`).Scan(&versions); err != nil {
		t.Fatal(err)
	}
	if versions != 2 {
		t.Errorf("%d versions after changes in two weeks, want 2", versions)
	}

	// Removing every Slot is a change too: the weeks from now on are empty, the earlier ones are not.
	s.application.SetClock(func() time.Time { return mon16 })
	s.post(slotRef(t, s, 0)+"/delete", url.Values{})
	s.post(slotRef(t, s, 0)+"/delete", url.Values{})
	expectWeek(t, s, "2026-03-16")
	expectWeek(t, s, "2026-03-09", "Mon 09:00-10:00 Sains Y4 5 Cemerlang", "Fri 07:30-08:30 Sains Y4 6 Cerdik")
}

func TestAGroupAWeekStartsOnSundayAndChangingGroupMidWeekKeepsTheSlots(t *testing.T) {
	t.Parallel()
	s := myScheduleAdmin(t, "kedah", wed4) // Wednesday 4 March: Group A's week began on Sunday the 1st
	s.addSlot(slotForm("day", "0"))
	expectWeek(t, s, "2026-03-01", "Sun 07:30-08:30 Sains Y4 5 Bestari")
	expectWeek(t, s, "2026-02-22")

	// The Teacher moves to a Group B state the same week: its School week began on Monday the 2nd. The Slot is still there,
	// shown apart on its Sunday, which Group B has no school on, and can be moved to a school day.
	res, body := s.post("/teachers/profile", url.Values{"subjects": {"Sains, Matematik"}, "years": {"Y4", "Y5"}, "state": {"selangor"}})
	expectRedirect(t, res, body, "/teachers")
	expectSchedule(t, s, "en", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Sunday: 07:30 – 08:30 Sains · Year 4 5 Bestari")
	res, body = s.post(slotRef(t, s, 0), slotForm("day", "0")) // saved as it is, it is still not a school day
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Pick a day of your school week.")
	res, body = s.post(slotRef(t, s, 0), slotForm("day", "1"))
	expectRedirect(t, res, body, "/teachers/schedule")
	expectSchedule(t, s, "en", "Monday: 07:30 – 08:30 Sains · Year 4 5 Bestari", "Tuesday", "Wednesday", "Thursday", "Friday")
	expectWeek(t, s, "2026-03-02", "Mon 07:30-08:30 Sains Y4 5 Bestari")
}

func TestWeekendsBelongToTheNextSchoolWeek(t *testing.T) {
	t.Parallel()
	s := myScheduleAdmin(t, "selangor", at("2026-03-07 10:30")) // Saturday in Group B: its next School week starts on Monday the 9th
	s.addSlot(slotForm())
	expectWeek(t, s, "2026-03-02")
	expectWeek(t, s, "2026-03-09", "Mon 07:30-08:30 Sains Y4 5 Bestari")
	_, body := s.get("/teachers/schedule")
	expectAll(t, body, "applies from the week starting 9 March 2026")

	// Friday evening in UTC is already Saturday in Malaysia: the date is the Malaysia date.
	s2 := myScheduleAdmin(t, "selangor", time.Date(2026, 3, 6, 17, 0, 0, 0, time.UTC)) // 01:00 Saturday the 7th in Malaysia
	s2.addSlot(slotForm())
	expectWeek(t, s2, "2026-03-02")
	expectWeek(t, s2, "2026-03-09", "Mon 07:30-08:30 Sains Y4 5 Bestari")
}

func TestMyScheduleIsInMalayWhenTheLanguageIsMalay(t *testing.T) {
	t.Parallel()
	s := myScheduleAdmin(t, "selangor", wed4)
	s.addSlot(slotForm("murid", "32"))
	_, body := s.getAsking("/teachers/schedule", "ms")
	expectAll(t, body, "Jadual saya", "berkuat kuasa mulai minggu bermula 2 Mac 2026", "Tambah Slot", "Hari", "Mula", "Tamat", "Mata pelajaran", "Tahun", "Kelas", "Bilangan murid")
	expectAll(t, body, "Isnin", "Jumaat", "Sains", "Tahun 4", "32 murid")
	_, body = s.getAsking(slotRef(t, s, 0), "ms")
	expectAll(t, body, "Ubah Slot", "Buang Slot")
	_, body = s.get(slotRef(t, s, 0))
	expectAll(t, body, "Edit Slot", "Remove Slot")
}

func TestSlotsKeepOneSubjectColourAndTheNewPortalUsesAPhoneFirstWeek(t *testing.T) {
	t.Parallel()
	s := myScheduleAdmin(t, "selangor", wed4)
	s.addSlot(slotForm("subject", "Matematik"))
	s.addSlot(slotForm("day", "2"))
	_, body := s.get("/teachers/schedule")
	// The profile lists Sains first and Matematik second, so they keep the first and second hue.
	expectAll(t, body, `class="sched-slot s2" href=`, `class="sched-slot s1" href=`)
	expectInOrder(t, body, `<section class="sched-day"`, `class="sched-slot s2"`, `class="sched-slot s1"`)
	if strings.Contains(body, "style=") {
		t.Error("the week uses inline styles, which the Content Security Policy refuses")
	}
}
