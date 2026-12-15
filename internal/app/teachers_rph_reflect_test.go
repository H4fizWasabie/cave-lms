package app_test

import (
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/aiwriter"
	"github.com/H4fizWasabie/cave-lms/internal/testutil"
)

var phraseButton = regexp.MustCompile(`(?s)<button type="submit" name="phrase" value="(\d+)"[^>]*>(.*?)</button>`)

// phrasesOf reads the reflection's one-click phrases off the editor: their numbers and texts, in order.
func phrasesOf(body string) (numbers, texts []string) {
	for _, m := range phraseButton.FindAllStringSubmatch(body, -1) {
		numbers, texts = append(numbers, m[1]), append(texts, plain(html.UnescapeString(m[2])))
	}
	return numbers, texts
}

func TestAWrittenRPHWithoutAReflectionIsMarkedInTheWeekUntilItsReflectionIsTyped(t *testing.T) {
	t.Parallel()
	s, address := writtenRPH(t)
	_, body := s.get("/teachers/week/2026-03-02")
	expectAll(t, body, "No reflection")
	_, body = s.getAsking("/teachers/week/2026-03-02", "ms")
	expectAll(t, body, "Tiada refleksi")

	form := editorForm(t, s, address)
	form.Set("reflection", "  ")
	res, body := s.post(address, form)
	expectRedirect(t, res, body, address)
	_, body = s.get("/teachers/week/2026-03-02")
	expectAll(t, body, "No reflection") // blanks are no reflection

	form.Set("reflection", "Most murid got it.")
	res, body = s.post(address, form)
	expectRedirect(t, res, body, address)
	_, body = s.get("/teachers/week/2026-03-02")
	expectAll(t, body, "Open RPH", "1 / 1 RPH")
	expectNone(t, body, "No reflection")
}

func TestOneClickReflectionPhrasesStartTheReflectionInTheRPHsLanguageWhateverLanguageThePageIsIn(t *testing.T) {
	t.Parallel()
	s, address := writtenRPH(t) // a Malay RPH
	for _, lang := range []string{"en", "ms"} {
		_, body := s.getAsking(address, lang)
		numbers, texts := phrasesOf(body)
		if len(numbers) != 4 || texts[0] != "___ daripada ___ murid mencapai objektif." {
			t.Errorf("the page in %s offers phrases %v, want four starting with the Malay one", lang, texts)
		}
	}

	// A phrase goes to the end of the reflection on a line of its own and saves what else was typed, so it works without scripts.
	form := editorForm(t, s, address)
	form.Set("bbm", "Typed before the click")
	form.Set("phrase", "4")
	res, body := s.post(address, form)
	expectRedirect(t, res, body, address+"#reflection")
	_, body = s.get(address)
	_, texts := headingsOf(body)
	if texts[8] != "Typed before the click" || texts[11] != "Murid aktif dan bekerjasama." {
		t.Errorf("after a phrase the headings read %q, want what was typed and the phrase as the reflection", texts)
	}
	form = editorForm(t, s, address)
	form.Set("phrase", "2")
	res, body = s.post(address, form)
	expectRedirect(t, res, body, address+"#reflection")
	_, body = s.get(address)
	_, texts = headingsOf(body)
	if texts[11] != "Murid aktif dan bekerjasama.\nObjektif tercapai. Murid dapat ..." {
		t.Errorf("a second phrase reads %q, want it on the next line", texts[11])
	}
	// There are no more phrases than the page offers.
	form.Set("phrase", "9")
	res, body = s.post(address, form)
	expectRedirect(t, res, body, address)
}

func TestTheEditorsActionsAndTheCopyPageAreInMalayWhenTheLanguageIsMalay(t *testing.T) {
	t.Parallel()
	s, address := writtenRPH(t)
	_, body := s.getAsking(address, "ms")
	expectAll(t, body, "Simpan", "Tulis semula", "Salin ke Slot lain", "Padam", "Isi selepas kelas.")
	_, body = s.getAsking(address+"/copy", "ms")
	expectAll(t, body, "Salin ke Slot lain", "Tiada Slot kosong")
	s.ai.ReplyRPHs(testutil.FakeRPHReply{Err: aiwriter.ErrUnavailable})
	s.switchLanguage("ms", "/teachers")
	res, body := s.post(address+"/rewrite", url.Values{})
	expectStatus(t, res, body, http.StatusServiceUnavailable, "tidak dapat menulis semula RPH ini")
	form := editorForm(t, s, address)
	form.Set("bbm", strings.Repeat("x", 4001))
	res, body = s.post(address, form)
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "tidak boleh melebihi 4000 aksara")
}

func TestAnEnglishRPHsPhrasesAreInEnglishOnAMalayPage(t *testing.T) {
	t.Parallel()
	s := myScheduleAdmin(t, "selangor", mon2)
	res, body := s.uploadDSKP("Sains", "Y4", "en", "dskp.pdf", pdfFile)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	s.application.WaitForDSKPReads()
	s.post(res.Header.Get("Location")+"/publish", nil)
	s.addSlot(slotForm("murid", "32"))
	address := slotAddress(t, s, "2026-03-02", 0)
	res, body = writeRPH(t, s, address, "1.1.1")
	expectRedirect(t, res, body, address)

	_, body = s.getAsking(address, "ms")
	_, texts := phrasesOf(body)
	if len(texts) != 4 || texts[0] != "___ of ___ murid met the objective." {
		t.Errorf("an English RPH on a Malay page offers %v, want English phrases", texts)
	}
	expectAll(t, body, "Simpan") // the page's own words stay Malay
}
