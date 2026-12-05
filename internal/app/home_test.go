package app_test

import (
	"regexp"
	"strings"
	"testing"
)

// homeSections is the home page's own <section>s, split in order; the page text before the first is dropped.
func homeSections(body string) []string {
	return strings.Split(mainOf(body), "<section")[1:]
}

// The hero says what CAVELMS is for, in the reader's language, and "Try it free" goes to Register.
func TestTheHomeHeroSaysBuildAIDashboardsAndPutThemOnlineInBothLanguages(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for lang, want := range map[string][]string{
		"en": {"Build AI dashboards and put them online", "with ChatGPT and Gemini, no programming needed",
			"Save and reuse your best ChatGPT and Gemini prompts in CaveText, free to start.",
			`href="/register"`, "Try it free",
			"HRD Corp registered training provider. Courses lead to a PCC certificate."},
		"ms": {"Bina dashboard AI dan letakkannya dalam talian", "dengan ChatGPT dan Gemini, tanpa perlu pengaturcaraan",
			"Simpan dan guna semula prompt ChatGPT dan Gemini terbaik anda dalam CaveText, percuma untuk bermula.",
			`href="/register"`, "Cuba percuma",
			"Penyedia latihan berdaftar HRD Corp. Kursus membawa kepada sijil PCC."},
	} {
		_, body := s.getAsking("/", lang)
		hero := homeSections(body)[0]
		expectInOrder(t, hero, "<h1", want[0], want[1], want[2], want[3], want[4], want[5])
	}
}

var homeAnchor = regexp.MustCompile(`href="/#([a-z-]+)"`)

// homeWith is a signed-in Learner's site with the Lab and CaveHost switched on or off for them, as the header tests set them.
func homeWith(t *testing.T, lab, cavehost bool) *site {
	t.Helper()
	admin, ada := caveHostSite(t)
	if lab {
		admin.createPlan("Lab Monthly", "30", "3")
		admin.assignPlan("ada@example.com", admin.onlyPlanID())
	}
	if cavehost {
		admin.assignCaveHost("ada@example.com", 30)
	}
	return ada
}

var homeSwitches = []struct {
	name          string
	lab, cavehost bool
}{{"both off", false, false}, {"Lab only", true, false}, {"CaveHost only", false, true}, {"both on", true, true}}

// The dark band of 01 Build, 02 Deploy and 03 Share comes straight after the hero, while at least one of the Lab and CaveHost is on.
func TestTheHomeBandShowsOnlyWhileTheLabOrCaveHostIsOn(t *testing.T) {
	t.Parallel()
	for _, c := range homeSwitches {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := homeWith(t, c.lab, c.cavehost)
			for lang, steps := range map[string][]string{
				"en": {"01", "Build", "Start from your own data: an Excel or CSV file, or a Google Sheet.",
					"02", "Deploy", "Put it online and it gets its own link.",
					"03", "Share", "Send the link to your boss or team. Add new data and it updates."},
				"ms": {"01", "Bina", "Mulakan dengan data anda sendiri: fail Excel atau CSV, atau Google Sheet.",
					"02", "Deploy", "Letakkan dalam talian dan ia mendapat pautannya sendiri.",
					"03", "Kongsi", "Hantar pautan kepada bos atau pasukan anda. Tambah data baharu dan ia dikemas kini."},
			} {
				_, body := s.getAsking("/", lang)
				if !c.lab && !c.cavehost {
					expectNone(t, mainOf(body), steps[2], steps[5], steps[8])
					continue
				}
				expectInOrder(t, mainOf(body), "<h1", steps[2], steps[5], steps[8])
				expectInOrder(t, homeSections(body)[1], steps...)
			}
		})
	}
}

// Ways in lists the Lab, CaveHost, CaveText and Teachers Portal, each with who it is for, one sentence and a button; the Lab and
// CaveHost rows only while those are on.
func TestTheWaysInListsEachProductWithItsButtonAndFollowsTheSwitches(t *testing.T) {
	t.Parallel()
	type row struct{ who, sentence, button string }
	rows := map[string]map[string]row{
		"en": {
			"lab":      {"For anyone who wants to build", "Turn Excel data into a dashboard and put it online with its own link. Paid, with the Lab Plan.", `href="/lab">Open the Lab<`},
			"cavehost": {"For a live page with no code", "Share a Google Sheet and we build a page from it that updates with the sheet. Paid, with the Pro Plan.", `href="/cavehost">See CaveHost<`},
			"cavetext": {"For everyone, free to start", "Save and reuse your best ChatGPT and Gemini prompts. Master prompts with CaveText Pro.", `href="/cavetext">Open CaveText<`},
			"teachers": {"For teachers, 14 days free", "RPH prompts from any DSKP and One Page Report (OPR) prompts, in BM or English.", `href="/teachers">Start the trial<`},
		},
		"ms": {
			"lab":      {"Untuk sesiapa yang ingin membina", "Tukarkan data Excel menjadi dashboard dan letakkannya dalam talian dengan pautannya sendiri. Berbayar, dengan Pelan Lab.", `href="/lab">Buka Lab<`},
			"cavehost": {"Untuk halaman langsung tanpa kod", "Kongsi Google Sheet dan kami bina halaman daripadanya yang dikemas kini bersama helaian itu. Berbayar, dengan Pelan Pro.", `href="/cavehost">Lihat CaveHost<`},
			"cavetext": {"Untuk semua orang, percuma untuk bermula", "Simpan dan guna semula prompt ChatGPT dan Gemini terbaik anda. Master prompt dengan CaveText Pro.", `href="/cavetext">Buka CaveText<`},
			"teachers": {"Untuk guru, percuma 14 hari", "Prompt RPH daripada mana-mana DSKP dan prompt One Page Report (OPR), dalam BM atau Bahasa Inggeris.", `href="/teachers">Mulakan percubaan<`},
		},
	}
	titles := map[string]string{"en": "Ways in. Pick the one that fits you.", "ms": "Pilih jalan masuk yang sesuai dengan anda."}
	for _, c := range homeSwitches {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := homeWith(t, c.lab, c.cavehost)
			for lang, byProduct := range rows {
				_, body := s.getAsking("/", lang)
				_, ways, ok := strings.Cut(mainOf(body), titles[lang])
				if !ok {
					t.Fatalf("%s home page has no %q", lang, titles[lang])
				}
				ways, _, _ = strings.Cut(ways, "</section>")
				var shown []string
				for _, p := range []string{"lab", "cavehost", "cavetext", "teachers"} {
					if (p == "lab" && !c.lab) || (p == "cavehost" && !c.cavehost) {
						expectNone(t, ways, byProduct[p].who, byProduct[p].sentence, `href="/`+p+`"`)
						continue
					}
					shown = append(shown, byProduct[p].who, byProduct[p].sentence, byProduct[p].button)
				}
				expectInOrder(t, ways, shown...)
			}
		})
	}
}

// After the ways in come the closing band with "Try it free", the accreditation logos and the Coach Adam block, which the footer links to.
func TestTheHomePageEndsWithTheClosingBandTheLogosAndCoachAdam(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for lang, want := range map[string][]string{
		"en": {"Ways in. Pick the one that fits you.", "Ready to build your first AI dashboard?", "Register for free in a minute.", `href="/register"`, "Try it free",
			`alt="HRD Corp logo"`, `alt="ePerolehan logo"`, `alt="JPK logo"`, `id="coach"`, "Coach Adam Daniel", "Strategic Intelligence Architect"},
		"ms": {"Pilih jalan masuk yang sesuai dengan anda.", "Bersedia membina dashboard AI pertama anda?", "Daftar percuma dalam masa seminit.", `href="/register"`, "Cuba percuma",
			`alt="Logo HRD Corp"`, `alt="Logo ePerolehan"`, `alt="Logo JPK"`, `id="coach"`, "Coach Adam Daniel", "Strategic Intelligence Architect"},
	} {
		_, body := s.getAsking("/", lang)
		expectInOrder(t, mainOf(body), want...)
		// A Visitor with no Lab or CaveHost sees these sections, in this order.
		if n := len(homeSections(body)); n != 5 {
			t.Errorf("%s home page has %d sections, want the hero, ways in, closing band, logos and Coach Adam", lang, n)
		}
	}
}

// The home page is about dashboards: none of the old sections or the eBook and online-class buttons are left.
func TestTheHomePageHasNoEbookOfferOnlineClassesOrTheOldSections(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAsNewAdmin("Abah", "admin@example.com", "correct horse battery")
	s.upload(map[string]string{"title": "Taster ebook", "promotional": "on", "visibility": "everyone"}, pngFile)
	for _, lang := range []string{"en", "ms"} {
		_, body := s.getAsking("/", lang)
		expectNone(t, mainOf(body), "Join Online Classes", "Sertai Kelas Dalam Talian", "Explore eBooks", "Terokai eBook", "format=ebook",
			"What Can You Learn", "Apa Yang Boleh Dipelajari", "LEARN → APPLY → BUILD → SUSTAIN", "Past programmes", "Program terdahulu",
			"Accreditation Slot for HRD Corp Trainer", "pcc-badge.webp", "Taster ebook", "g-grid", "Placeholder", "[N]")
	}
}

// The hero draws CAVELMS's own screens, a dashboard, a synced Google Sheet and a published page, with text in the page's language,
// hidden from screen readers, and with no host name made up for the published page's link.
func TestTheDrawnScreensAreLabelledInThePagesLanguageAndHiddenFromScreenReaders(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for lang, labels := range map[string][]string{
		"en": {"Procurement dashboard", "Spend by department", "Google Sheet, synced", "Published", "Its own link", "Live, updated 2 min ago"},
		"ms": {"Dashboard perolehan", "Perbelanjaan mengikut jabatan", "Google Sheet, disegerakkan", "Diterbitkan", "Pautannya sendiri", "Langsung, dikemas kini 2 minit lalu"},
	} {
		_, body := s.getAsking("/", lang)
		hero := homeSections(body)[0]
		before, screens, ok := strings.Cut(hero, `class="screens" aria-hidden="true"`)
		if !ok {
			t.Fatalf("%s hero has no drawn screens hidden from screen readers", lang)
		}
		expectInOrder(t, screens, labels...)
		expectNone(t, before, labels...)
		expectNone(t, screens, ".cavelms.com", "http")
	}
}

func TestEachHomeSectionHasAtMostOnePrimaryButton(t *testing.T) {
	t.Parallel()
	for name, s := range map[string]*site{"a Visitor": newSite(t), "a Learner with the Lab and CaveHost": homeWith(t, true, true)} {
		for _, lang := range []string{"en", "ms"} {
			_, body := s.getAsking("/", lang)
			sections := homeSections(body)
			if len(sections) < 5 {
				t.Fatalf("%s sees %d sections in %s, want the hero, ways in, closing band, logos and Coach Adam at least", name, len(sections), lang)
			}
			for _, sec := range sections {
				if n := strings.Count(sec, "btn-solid") + strings.Count(sec, "btn-gold"); n > 1 {
					t.Errorf("%s: a %s home section has %d primary buttons, want at most 1:\n<section%s", name, lang, n, sec)
				}
			}
		}
	}
}

// The footer's Coach Adam link lands on the Coach Adam block of the home page.
func TestTheFooterLinkToCoachAdamLandsOnItsBlockInBothLanguages(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for _, lang := range []string{"en", "ms"} {
		_, body := s.getAsking("/", lang)
		links := homeAnchor.FindAllStringSubmatch(footerOf(body), -1)
		if len(links) != 1 || links[0][1] != "coach" {
			t.Fatalf("%s footer links to the home sections %q, want just coach", lang, links)
		}
		_, after, ok := strings.Cut(content(body), `id="coach"`)
		if !ok {
			t.Fatalf("%s home page has no section with id coach for the footer's /#coach", lang)
		}
		block, _, _ := strings.Cut(after, "</section>")
		expectInOrder(t, block, "Coach Adam Daniel", "Strategic Intelligence Architect")
	}
}

// The hero's points follow the switches: the Lab point only while the Lab is on, the CaveHost point only while CaveHost is.
func TestTheHomeHeroPointsFollowTheLabAndCaveHostSwitches(t *testing.T) {
	t.Parallel()
	for _, c := range homeSwitches {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := homeWith(t, c.lab, c.cavehost)
			for lang, points := range map[string][3]string{
				"en": {"With the Lab Plan, turn an Excel or CSV file into a dashboard in the Lab and give it its own web link.",
					"With the Pro Plan, share a Google Sheet and CaveHost turns it into a live page that updates when the sheet does.",
					"Save and reuse your best ChatGPT and Gemini prompts in CaveText, free to start."},
				"ms": {"Dengan Pelan Lab, tukarkan fail Excel atau CSV menjadi dashboard dalam Lab dan berikan pautan webnya sendiri.",
					"Dengan Pelan Pro, kongsi Google Sheet dan CaveHost menukarkannya menjadi halaman langsung yang dikemas kini apabila helaian itu berubah.",
					"Simpan dan guna semula prompt ChatGPT dan Gemini terbaik anda dalam CaveText, percuma untuk bermula."},
			} {
				_, body := s.getAsking("/", lang)
				hero := homeSections(body)[0]
				var shown []string
				if c.lab {
					shown = append(shown, points[0])
				}
				if c.cavehost {
					shown = append(shown, points[1])
				}
				expectInOrder(t, hero, append(shown, points[2])...)
				if !c.lab {
					expectNone(t, hero, points[0])
				}
				if !c.cavehost {
					expectNone(t, hero, points[1])
				}
			}
		})
	}
}
