package app_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// homeSections is the home page's own <section>s, split in order; the page text before the first is dropped.
func homeSections(body string) []string {
	return strings.Split(mainOf(body), "<section")[1:]
}

// The hero says what CAVELMS is for, in the reader's language, and "Get started" goes to Register and "See pricing" to Pricing.
func TestTheHomeHeroSaysBuildAIDashboardsAndPutThemOnlineInBothLanguages(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for lang, want := range map[string][]string{
		"en": {"Build AI dashboards and put them online", "with ChatGPT and Gemini, no programming needed",
			"Save and reuse your best ChatGPT and Gemini prompts in CaveText, free to start.",
			`href="/register"`, "Get started", `btn-ghost btn-lg" href="/pricing"`, "See pricing",
			"HRD Corp registered training provider. Courses lead to a PCC certificate."},
		"ms": {"Bina dashboard AI dan letakkannya dalam talian", "dengan ChatGPT dan Gemini, tanpa perlu pengaturcaraan",
			"Simpan dan guna semula prompt ChatGPT dan Gemini terbaik anda dalam CaveText, percuma untuk bermula.",
			`href="/register"`, "Mulakan", `btn-ghost btn-lg" href="/pricing"`, "Lihat harga",
			"Penyedia latihan berdaftar HRD Corp. Kursus membawa kepada sijil PCC."},
	} {
		_, body := s.getAsking("/", lang)
		hero := homeSections(body)[0]
		expectInOrder(t, hero, "<h1", want[0], want[1], want[2], want[3], want[4], want[5], want[6], want[7])
		expectNone(t, hero, "Try it free", "Cuba percuma")
	}
}

var homeAnchor = regexp.MustCompile(`href="/#([a-z-]+)"`)

// The dark band of 01 Build, 02 Deploy and 03 Share comes straight after the hero, for every reader.
func TestTheHomeBandShowsForEveryone(t *testing.T) {
	t.Parallel()
	for _, r := range readers(t) {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			for lang, steps := range map[string][]string{
				"en": {"01", "Build", "Start from your own data: an Excel or CSV file, or a Google Sheet.",
					"02", "Deploy", "Put it online and it gets its own link.",
					"03", "Share", "Send the link to your boss or team. Add new data and it updates."},
				"ms": {"01", "Bina", "Mulakan dengan data anda sendiri: fail Excel atau CSV, atau Google Sheet.",
					"02", "Deploy", "Letakkan dalam talian dan ia mendapat pautannya sendiri.",
					"03", "Kongsi", "Hantar pautan kepada bos atau pasukan anda. Tambah data baharu dan ia dikemas kini."},
			} {
				_, body := r.s.getAsking("/", lang)
				expectInOrder(t, mainOf(body), "<h1", steps[2], steps[5], steps[8])
				band := homeSections(body)[1]
				expectInOrder(t, band, steps...)
				// The number is part of the heading, in no kicker of its own (DESIGN.md, No Kicker Rule).
				for _, n := range []string{"01", "02", "03"} {
					if !regexp.MustCompile(`<h2><span class="home-num" aria-hidden="true">` + n + `</span>`).MatchString(band) {
						t.Errorf("%s band: the heading for step %s has no number inside it:\n%s", lang, n, band)
					}
				}
				expectNone(t, band, `<p class="home-num"`)
			}
		})
	}
}

// Ways in lists the Lab, CaveHost, CaveText and Teachers Portal for everyone, each with who it is for, one sentence and a button. The
// Lab and CaveHost buttons go to their pages for a reader they are open to and to Pricing for everyone else.
func TestTheWaysInListsEachProductWithItsButtonForEveryone(t *testing.T) {
	t.Parallel()
	type row struct{ who, sentence, button, label string }
	rows := map[string]map[string]row{
		"en": {
			"lab":      {"For anyone who wants to build", "Turn Excel data into a dashboard and put it online with its own link. Paid, with the Lab Plan.", `>Open the Lab<`, ""},
			"cavehost": {"For a live page with no code", "Share a Google Sheet and we build a page from it that updates with the sheet. Paid, with the Pro Plan.", `>See CaveHost<`, ""},
			"cavetext": {"For everyone, free to start", "Save and reuse your best ChatGPT and Gemini prompts. Master prompts with CaveText Pro.", `href="/cavetext">Open CaveText<`, ""},
			"teachers": {"For teachers, 14 days free", "RPH prompts from any DSKP and One Page Report (OPR) prompts, in BM or English.", `href="/teachers">Start the trial<`, ""},
		},
		"ms": {
			"lab":      {"Untuk sesiapa yang ingin membina", "Tukarkan data Excel menjadi dashboard dan letakkannya dalam talian dengan pautannya sendiri. Berbayar, dengan Pelan Lab.", `>Buka Lab<`, ""},
			"cavehost": {"Untuk halaman langsung tanpa kod", "Kongsi Google Sheet dan kami bina halaman daripadanya yang dikemas kini bersama helaian itu. Berbayar, dengan Pelan Pro.", `>Lihat CaveHost<`, ""},
			"cavetext": {"Untuk semua orang, percuma untuk bermula", "Simpan dan guna semula prompt ChatGPT dan Gemini terbaik anda. Master prompt dengan CaveText Pro.", `href="/cavetext">Buka CaveText<`, ""},
			"teachers": {"Untuk guru, percuma 14 hari", "Prompt RPH daripada mana-mana DSKP dan prompt One Page Report (OPR), dalam BM atau Bahasa Inggeris.", `href="/teachers">Mulakan percubaan<`, ""},
		},
	}
	titles := map[string]string{"en": "Ways in. Pick the one that fits you.", "ms": "Pilih jalan masuk yang sesuai dengan anda."}
	for _, r := range readers(t) {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			for lang, byProduct := range rows {
				_, body := r.s.getAsking("/", lang)
				_, ways, ok := strings.Cut(mainOf(body), titles[lang])
				if !ok {
					t.Fatalf("%s home page has no %q", lang, titles[lang])
				}
				ways, _, _ = strings.Cut(ways, "</section>")
				var shown []string
				for _, p := range []string{"lab", "cavehost", "cavetext", "teachers"} {
					button := byProduct[p].button
					switch p {
					case "lab":
						button = `href="` + goesTo(r.lab, "/lab") + `"` + button
					case "cavehost":
						button = `href="` + goesTo(r.cavehost, "/cavehost") + `"` + button
					}
					shown = append(shown, byProduct[p].who, byProduct[p].sentence, button)
				}
				expectInOrder(t, ways, shown...)
				if !r.lab {
					expectNone(t, ways, `href="/lab"`)
				}
				if !r.cavehost {
					expectNone(t, ways, `href="/cavehost"`)
				}
			}
		})
	}
}

// After the ways in come the closing band with "Get started" and "See pricing", the accreditation logos and the Coach Adam block, which the footer links to.
func TestTheHomePageEndsWithTheClosingBandTheLogosAndCoachAdam(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for lang, want := range map[string][]string{
		"en": {"Ways in. Pick the one that fits you.", "Simple yearly prices", "Ready to build your first AI dashboard?", "Registering is free. The Lab needs the Lab Plan.", `href="/register"`, "Get started", `btn-ghost btn-lg" href="/pricing"`, "See pricing",
			`alt="HRD Corp logo"`, `alt="ePerolehan logo"`, `alt="JPK logo"`, `id="coach"`, "Coach Adam Daniel", "Strategic Intelligence Architect"},
		"ms": {"Pilih jalan masuk yang sesuai dengan anda.", "Harga tahunan yang mudah", "Bersedia membina dashboard AI pertama anda?", "Pendaftaran adalah percuma. Lab memerlukan Pelan Lab.", `href="/register"`, "Mulakan", `btn-ghost btn-lg" href="/pricing"`, "Lihat harga",
			`alt="Logo HRD Corp"`, `alt="Logo ePerolehan"`, `alt="Logo JPK"`, `id="coach"`, "Coach Adam Daniel", "Strategic Intelligence Architect"},
	} {
		_, body := s.getAsking("/", lang)
		expectInOrder(t, mainOf(body), want...)
		if n := len(homeSections(body)); n != 8 {
			t.Errorf("%s home page has %d sections, want the hero, band, video, ways in, prices, closing band, logos and Coach Adam", lang, n)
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
		"en": {"Procurement dashboard", "Spend by department", "Google Sheet, synced", "Online", "Its own link", "Live, updated 2 min ago"},
		"ms": {"Dashboard perolehan", "Perbelanjaan mengikut jabatan", "Google Sheet, disegerakkan", "Dalam talian", "Pautannya sendiri", "Langsung, dikemas kini 2 minit lalu"},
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
	for _, r := range readers(t) {
		for _, lang := range []string{"en", "ms"} {
			_, body := r.s.getAsking("/", lang)
			sections := homeSections(body)
			if len(sections) < 7 {
				t.Fatalf("%s sees %d sections in %s, want the hero, band, ways in, prices, closing band, logos and Coach Adam at least", r.name, len(sections), lang)
			}
			for _, sec := range sections {
				if n := strings.Count(sec, "btn-solid") + strings.Count(sec, "btn-gold"); n > 1 {
					t.Errorf("%s: a %s home section has %d primary buttons, want at most 1:\n<section%s", r.name, lang, n, sec)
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
		expectNone(t, block, "coach-creds", "Executive Master", "Generative AI", "ESG")
	}
}

// The hero's three points, about the Lab, CaveHost and CaveText, show for everyone, in order.
func TestTheHomeHeroPointsShowForEveryone(t *testing.T) {
	t.Parallel()
	for _, r := range readers(t) {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			for lang, points := range map[string][]string{
				"en": {"With the Lab Plan, turn an Excel or CSV file into a dashboard in the Lab and give it its own web link.",
					"With the Pro Plan, share a Google Sheet and CaveHost turns it into a live page that updates when the sheet does.",
					"Save and reuse your best ChatGPT and Gemini prompts in CaveText, free to start."},
				"ms": {"Dengan Pelan Lab, tukarkan fail Excel atau CSV menjadi dashboard dalam Lab dan berikan pautan webnya sendiri.",
					"Dengan Pelan Pro, kongsi Google Sheet dan CaveHost menukarkannya menjadi halaman langsung yang dikemas kini apabila helaian itu berubah.",
					"Simpan dan guna semula prompt ChatGPT dan Gemini terbaik anda dalam CaveText, percuma untuk bermula."},
			} {
				_, body := r.s.getAsking("/", lang)
				expectInOrder(t, homeSections(body)[0], points...)
			}
		})
	}
}

// priceStrip is the home page's price strip: the section after the ways in and before the closing band.
func priceStrip(t *testing.T, body, title string) string {
	t.Helper()
	_, strip, ok := strings.Cut(mainOf(body), title)
	if !ok {
		t.Fatalf("home page has no %q:\n%s", title, mainOf(body))
	}
	strip, _, _ = strings.Cut(strip, "</section>")
	return strip
}

// The price strip shows CaveText Pro, the Lab Plan and the Pro Plan for every reader, with the prices the Admin set, the Pro Plan
// marked best value and including CaveHost, and ends with a link to the full Pricing page.
func TestThePriceStripShowsTheThreePlansWithTheAdminsPricesForEveryone(t *testing.T) {
	t.Parallel()
	for _, r := range readers(t) {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			for lang, want := range map[string][]string{
				"en": {"CaveText Pro", "RM25", "a year", "Lab Plan", "RM89", "Pro Plan", "Best value", "RM99", "RM119", "Includes CaveHost", `href="/pricing">See full pricing<`},
				"ms": {"CaveText Pro", "RM25", "setahun", "Pelan Lab", "RM89", "Pelan Pro", "Nilai terbaik", "RM99", "RM119", "Termasuk CaveHost", `href="/pricing">Lihat harga penuh<`},
			} {
				_, body := r.s.getAsking("/", lang)
				title := map[string]string{"en": "Simple yearly prices", "ms": "Harga tahunan yang mudah"}[lang]
				ways, closing := "Ways in. Pick the one that fits you.", "Ready to build your first AI dashboard?"
				if lang == "ms" {
					ways, closing = "Pilih jalan masuk yang sesuai dengan anda.", "Bersedia membina dashboard AI pertama anda?"
				}
				expectInOrder(t, mainOf(body), ways, title, closing)
				strip := priceStrip(t, body, title)
				expectInOrder(t, strip, want...)
				if n := strings.Count(strip, "Best value") + strings.Count(strip, "Nilai terbaik"); n != 1 {
					t.Errorf("%s: the strip marks %d plans best value, want 1", lang, n)
				}
			}
		})
	}
}

// The strip reads the prices the way the Pricing page does: a changed price shows at once, and a running Promo's price shows with it.
func TestThePriceStripFollowsTheAdminsPricesAndAnyRunningPromo(t *testing.T) {
	t.Parallel()
	admin := newSite(t)
	admin.loginAsNewAdmin("Abah", "admin@example.com", "correct horse battery")
	visitor := admin.second()
	res, body := admin.savePrices(map[string]string{"cavetext-pro_price": "31", "lab-plan_price": "95", "pro-plan_price": "130", "pro-plan_normal": ""})
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = visitor.getAsking("/", "en")
	strip := priceStrip(t, body, "Simple yearly prices")
	expectInOrder(t, strip, "CaveText Pro", "RM31", "Lab Plan", "RM95", "Pro Plan", "RM130")
	expectNone(t, strip, "RM25", "RM89", "RM99", "RM119", "<s>", "Use code")

	admin.addPromo("CAVE99", "pro-plan", "99", "2026-01-01", "2099-12-31")
	admin.addPromo("LAB79", "lab-plan", "79", "2026-01-01", "2099-12-31")
	// A card with a running Promo shows its price big, the price it replaces struck through, and the code to type.
	for lang, w := range map[string]struct{ title, normal, use string }{
		"en": {"Simple yearly prices", "Normal price", "Use code"},
		"ms": {"Harga tahunan yang mudah", "Harga biasa", "Guna kod"}} {
		_, body = visitor.getAsking("/", lang)
		strip = priceStrip(t, body, w.title)
		expectInOrder(t, strip, "RM31", "<strong>RM79</strong>", "<s>", w.normal, "RM95", w.use+" <strong>LAB79</strong>",
			"<strong>RM99</strong>", "<s>", w.normal, "RM130", w.use+" <strong>CAVE99</strong>")
		expectNone(t, strip, "promo code", "kod promosi")
	}
}

// The strip names the code of the lowest running public Promo, and never a Hidden Promo's price or code.
func TestThePriceStripNamesTheLowestPublicPromosCodeAndNeverAHiddenOne(t *testing.T) {
	t.Parallel()
	s := promoSite(t) // CAVE99 at RM99 on the RM249 Pro Plan, public
	s.addPromo("CAVE89", "pro-plan", "89", "2026-01-01", "2099-12-31")
	s.addHiddenPromo("TEST10", "9")
	_, body := s.second().getAsking("/", "en")
	strip := priceStrip(t, body, "Simple yearly prices")
	expectInOrder(t, strip, "Pro Plan", "<strong>RM89</strong>", "<s>", "RM249", "Use code <strong>CAVE89</strong>")
	expectNone(t, strip, "CAVE99", "TEST10", "RM99", "RM9 ", "RM9<")
}
