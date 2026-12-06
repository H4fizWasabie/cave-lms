package app_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/config"
)

const demoLink = "https://demo.example.test/dashboards/procurement"

var demoLabels = map[string]string{"en": "See a live demo", "ms": "Lihat demo langsung"}

// demoSite is a site whose Admin set the live demo link, which may be empty.
func demoSite(t *testing.T, link string) *site {
	t.Helper()
	return newSite(t, func(c *config.Config) { c.HomeDemoURL = link })
}

// closingBand is the home page's closing band: the section with the "Ready to build" title.
func closingBand(t *testing.T, body, title string) string {
	t.Helper()
	_, band, ok := strings.Cut(mainOf(body), title)
	if !ok {
		t.Fatalf("home page has no %q", title)
	}
	band, _, _ = strings.Cut(band, "</section>")
	return band
}

var closingTitles = map[string]string{"en": "Ready to build your first AI dashboard?", "ms": "Bersedia membina dashboard AI pertama anda?"}

// With no demo link set there is no "See a live demo" button anywhere.
func TestTheHomePageHasNoLiveDemoButtonWhileNoDemoLinkIsSet(t *testing.T) {
	t.Parallel()
	s := demoSite(t, "")
	for lang, label := range demoLabels {
		_, body := s.getAsking("/", lang)
		expectNone(t, mainOf(body), label, "target=\"_blank\"")
	}
}

// With a demo link set, the hero and the closing band each show a secondary "See a live demo" button, beside "Get started" and "See pricing", that opens it.
func TestTheHeroAndTheClosingBandOfferALiveDemoThatOpensTheDemoLinkInBothLanguages(t *testing.T) {
	t.Parallel()
	s := demoSite(t, demoLink)
	button := `<a class="btn btn-ghost btn-lg" href="` + demoLink + `" target="_blank" rel="noopener">`
	for lang, label := range demoLabels {
		_, body := s.getAsking("/", lang)
		try := map[string]string{"en": "Get started", "ms": "Mulakan"}[lang]
		for name, section := range map[string]string{"hero": homeSections(body)[0], "closing band": closingBand(t, body, closingTitles[lang])} {
			expectInOrder(t, section, `href="/register"`, try, button, label)
			if n := strings.Count(section, "See a live demo") + strings.Count(section, "Lihat demo langsung"); n != 1 {
				t.Errorf("%s %s has %d live demo buttons, want 1", lang, name, n)
			}
		}
		if n := strings.Count(mainOf(body), demoLink); n != 2 {
			t.Errorf("%s home page links the demo %d times, want in the hero and the closing band", lang, n)
		}
	}
}

// A demo link that is not an https:// link is ignored, so the page never carries one that could run a script or leave a browser on plain http.
func TestADemoLinkThatIsNotHTTPSIsIgnored(t *testing.T) {
	t.Parallel()
	for _, link := range []string{"http://demo.example.test/d", "javascript:alert(1)", "//demo.example.test/d", "ftp://demo.example.test/d", "https://", "https:///d", "demo.example.test/d", "https://demo.example.test/d d", "https://u:p@demo.example.test/d"} {
		s := demoSite(t, link)
		for lang, label := range demoLabels {
			_, body := s.getAsking("/", lang)
			expectNone(t, mainOf(body), label, "demo.example.test", "javascript:")
		}
	}
}

var mp4URL = regexp.MustCompile(`href="(/static/home-demo-(?:lab|cavehost|teachers)\.mp4\?v=[0-9a-f]+)"`)

// The video section is always there, straight after the 01/02/03 band, before the ways in: a row of tabs, Lab, CaveHost then Teachers Portal with
// the first selected, over one panel per demo, each the demo's still with a labelled play button that is a link to the video file on
// CAVELMS itself without scripts, and no player until it is pressed.
func TestTheVideoSectionFollowsTheBandWithTabsOverOnePanelPerDemoInBothLanguages(t *testing.T) {
	t.Parallel()
	s := demoSite(t, "")
	for lang, want := range map[string][]string{
		"en": {"See it in action", "Short demos with Malay captions. Pick one and press play.", "Lab", "Teachers Portal",
			"Play the Lab demo video", "Lab demo, 1 minute", "Play the Teachers Portal demo video", "Teachers Portal demo, 1 minute",
			"CaveHost", "Play the CaveHost demo video", "CaveHost demo, 1 minute"},
		"ms": {"Lihat cara ia berfungsi", "Demo ringkas dengan kapsyen Bahasa Melayu. Pilih satu dan tekan main.", "Lab", "Teachers Portal",
			"Main video demo Lab", "Demo Lab, 1 minit", "Main video demo Teachers Portal", "Demo Teachers Portal, 1 minit",
			"CaveHost", "Main video demo CaveHost", "Demo CaveHost, 1 minit"},
	} {
		_, body := s.getAsking("/", lang)
		ways := map[string]string{"en": "Ways in. Pick the one that fits you.", "ms": "Pilih jalan masuk yang sesuai dengan anda."}[lang]
		steps := map[string]string{"en": "Send the link to your boss or team", "ms": "Hantar pautan kepada bos atau pasukan anda"}[lang]
		expectInOrder(t, mainOf(body), steps, want[0], ways)
		sections := homeSections(body)
		if n := len(sections); n != 8 {
			t.Fatalf("%s home page has %d sections, want 8", lang, n)
		}
		video := sections[2]
		expectInOrder(t, video, `<h2`, want[0], want[1],
			`role="tablist" hidden`,
			`role="tab" id="home-tab-lab" aria-selected="true" aria-controls="home-panel-lab"`, want[2],
			`role="tab" id="home-tab-cavehost" aria-selected="false" aria-controls="home-panel-cavehost"`, want[8],
			`role="tab" id="home-tab-teachers" aria-selected="false" aria-controls="home-panel-teachers"`, want[3],
			`role="tabpanel" id="home-panel-lab" aria-labelledby="home-tab-lab"`,
			`<a class="home-player" href="/static/home-demo-lab.mp4?v=`, `data-video="/static/home-demo-lab.mp4?v=`, `aria-label="`+want[4],
			`<img src="/static/home-demo-lab.webp?v=`, want[5],
			`role="tabpanel" id="home-panel-cavehost" aria-labelledby="home-tab-cavehost"`,
			`<a class="home-player" href="/static/home-demo-cavehost.mp4?v=`, `data-video="/static/home-demo-cavehost.mp4?v=`, `aria-label="`+want[9],
			`<img src="/static/home-demo-cavehost.webp?v=`, want[10],
			`role="tabpanel" id="home-panel-teachers" aria-labelledby="home-tab-teachers"`,
			`<a class="home-player" href="/static/home-demo-teachers.mp4?v=`, `data-video="/static/home-demo-teachers.mp4?v=`, `aria-label="`+want[6],
			`<img src="/static/home-demo-teachers.webp?v=`, want[7], `home-video.js?v=`)
		if n := len(mp4URL.FindAllString(video, -1)); n != 3 {
			t.Errorf("%s video section links %d fingerprinted demo MP4s, want 3:\n<section%s", lang, n, video)
		}
		expectNone(t, video, "<iframe", "<video", "btn-solid", "btn-gold", "tabindex", "spreadsheet", "helaian data", "step by step", "langkah demi langkah", "Coach Adam")
		expectNone(t, body, "youtube", "YouTube")
	}
}

// The home page keeps the site's own policy: no framing of other sites, since the video is the site's own file.
func TestTheHomePagePolicyAllowsNoFraming(t *testing.T) {
	t.Parallel()
	res, _ := demoSite(t, "").get("/")
	csp := res.Header.Get("Content-Security-Policy")
	if strings.Contains(csp, "frame-src") || strings.Contains(csp, "youtube") || !strings.Contains(csp, "default-src 'self'") {
		t.Errorf("home page policy = %q, want the site's own rules with no frame-src", csp)
	}
}

// Each demo video is served from the site with its type, and a Range request, which a browser makes to play and seek, gets a part.
func TestTheDemoVideosAreServedAsMP4AndAnswerARangeRequest(t *testing.T) {
	t.Parallel()
	s := demoSite(t, "")
	_, body := s.get("/")
	links := mp4URL.FindAllStringSubmatch(body, -1)
	if len(links) != 3 {
		t.Fatalf("home page links %d demo videos, want 3:\n%s", len(links), mainOf(body))
	}
	for _, link := range links {
		res, _ := s.get(link[1])
		if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "video/mp4" {
			t.Errorf("GET %s = %d %q, want 200 video/mp4", link[1], res.StatusCode, res.Header.Get("Content-Type"))
		}
		req := s.newRequest(http.MethodGet, link[1], nil)
		req.Header.Set("Range", "bytes=0-99")
		res, part := s.do(req)
		if res.StatusCode != http.StatusPartialContent || len(part) != 100 {
			t.Errorf("GET %s with a Range = %d with %d bytes, want 206 with 100", link[1], res.StatusCode, len(part))
		}
	}
}

// With the demo link set, each home section still has at most one primary button, and the demo buttons are not primary.
func TestEachHomeSectionKeepsAtMostOnePrimaryButtonWithTheDemoLinkSet(t *testing.T) {
	t.Parallel()
	s := demoSite(t, demoLink)
	for lang := range demoLabels {
		_, body := s.getAsking("/", lang)
		sections := homeSections(body)
		if len(sections) != 8 {
			t.Fatalf("%s home page has %d sections, want 8", lang, len(sections))
		}
		for _, sec := range sections {
			if n := strings.Count(sec, "btn-solid") + strings.Count(sec, "btn-gold"); n > 1 {
				t.Errorf("a %s home section has %d primary buttons, want at most 1:\n<section%s", lang, n, sec)
			}
		}
		if strings.Contains(body, `btn-solid btn-lg" href="`+demoLink) || strings.Contains(body, `btn-gold btn-lg" href="`+demoLink) {
			t.Errorf("%s demo button is primary", lang)
		}
	}
}

// The click-to-play and the tabs are one static script, not inline, and the page itself holds none.
func TestTheClickToPlayAndTabsAreAStaticScriptAndTheHomePageHasNoInlineScript(t *testing.T) {
	t.Parallel()
	s := demoSite(t, demoLink)
	_, body := s.get("/")
	src := regexp.MustCompile(`<script src="(/static/home-video\.js\?v=[^"]+)"></script>`).FindStringSubmatch(body)
	if src == nil {
		t.Fatalf("home page does not load home-video.js from a static, fingerprinted URL:\n%s", mainOf(body))
	}
	res, js := s.get(src[1])
	if res.StatusCode != http.StatusOK || !strings.Contains(res.Header.Get("Content-Type"), "javascript") || !strings.Contains(js, "dataset.video") || !strings.Contains(js, "tablist") {
		t.Errorf("GET %s = %d %q, want the click-to-play and tabs script", src[1], res.StatusCode, res.Header.Get("Content-Type"))
	}
	if inline := regexp.MustCompile(`<script(\s[^>]*)?>[^<]`).FindString(body); inline != "" {
		t.Errorf("home page has an inline script %q, which the policy blocks", inline)
	}
}
