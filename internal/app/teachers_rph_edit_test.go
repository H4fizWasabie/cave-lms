package app_test

import (
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/testutil"
)

var rphBox = regexp.MustCompile(`(?s)<textarea id="rph-[a-z_]+" name="([a-z_]+)"[^>]*>(.*?)</textarea>`)

// editorForm is the editor's form as the page has it: every heading by name with its text, what the browser would post unchanged.
func editorForm(t *testing.T, s *site, address string) url.Values {
	t.Helper()
	res, body := s.get(address)
	expectStatus(t, res, body, http.StatusOK, "")
	form := url.Values{}
	for _, m := range rphBox.FindAllStringSubmatch(body, -1) {
		form.Set(m[1], strings.TrimPrefix(html.UnescapeString(m[2]), "\n"))
	}
	if len(form) != 12 {
		t.Fatalf("the RPH page has %d headings to edit, want 12", len(form))
	}
	return form
}

// writtenRPH is rphAdmin's Slot on 2 March with its RPH written from 1.1.1, and the RPH's address.
func writtenRPH(t *testing.T) (*site, string) {
	t.Helper()
	s := rphAdmin(t)
	address := slotAddress(t, s, "2026-03-02", 0)
	res, body := writeRPH(t, s, address, "1.1.1")
	expectRedirect(t, res, body, address)
	return s, address
}

func TestATeacherEditsAnyHeadingAsPlainTextAndSavingItMarksTheRPHEditedButTypingTheReflectionAloneDoesNot(t *testing.T) {
	t.Parallel()
	s, address := writtenRPH(t)
	_, body := s.get(address)
	expectNone(t, body, "· edited")

	// Reflecting alone is not editing the plan.
	form := editorForm(t, s, address)
	form.Set("reflection", "Nine of 32 murid did not finish.")
	res, body := s.post(address, form)
	expectRedirect(t, res, body, address)
	_, body = s.get(address)
	expectAll(t, body, "Nine of 32 murid did not finish.")
	expectNone(t, body, "· edited")

	// Every other heading is editable, as plain text: markup is shown as typed, and a browser's line breaks are kept as one.
	form.Set("objectives", "My own <b>objective</b>\r\nsecond line")
	form.Set("topic", "A topic of my own")
	form.Set("standard_pembelajaran", "1.1.1 Reworded")
	res, body = s.post(address, form)
	expectRedirect(t, res, body, address)
	_, body = s.get(address)
	expectAll(t, body, "· edited", "My own &lt;b&gt;objective&lt;/b&gt;\nsecond line")
	expectNone(t, body, "<b>objective</b>")
	_, texts := headingsOf(body)
	if texts[0] != "A topic of my own" || texts[2] != "1.1.1 Reworded" || texts[3] != "My own <b>objective</b>\nsecond line" || texts[11] != "Nine of 32 murid did not finish." {
		t.Errorf("after the edit the headings read %q", texts)
	}
	if n := len(s.ai.RPHRequests()); n != 1 {
		t.Errorf("the writer was asked %d times, want only the one write: editing is free", n)
	}
}

func TestAnEditWithAHeadingTooLongIsRefusedWithTheTextTheTeacherTypedAndNothingSaved(t *testing.T) {
	t.Parallel()
	s, address := writtenRPH(t)
	form := editorForm(t, s, address)
	form.Set("objectives", strings.Repeat("é", 4001))
	form.Set("bbm", "Kept in the box")
	res, body := s.post(address, form)
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "at most 4000 characters")
	expectAll(t, body, "Kept in the box")
	_, body = s.get(address)
	_, texts := headingsOf(body)
	if texts[3] != testutil.FakeRPH.Objectives || texts[8] != testutil.FakeRPH.BBM {
		t.Errorf("a refused edit changed the RPH: %q", texts)
	}
	expectNone(t, body, "· edited")

	form.Set("objectives", strings.Repeat("é", 4000)) // exactly the limit is fine
	res, body = s.post(address, form)
	expectRedirect(t, res, body, address)
}

func TestOnlyTheTeachersOwnRPHCanBeEditedAndAnUnwrittenSlotHasNoneToEdit(t *testing.T) {
	t.Parallel()
	s, address := writtenRPH(t)
	form := editorForm(t, s, address)
	if res, _ := s.post(slotAddress(t, s, "2026-03-09", 0), form); res.StatusCode != http.StatusNotFound {
		t.Errorf("POST to an unwritten Slot's RPH got %d, want 404", res.StatusCode)
	}
	admin := s
	admin.application.OpenPreview()
	other := newDSKPTeacher(admin)
	other.post("/teachers/profile", url.Values{"subjects": {"Sains"}, "years": {"Y4"}, "state": {"selangor"}})
	for _, suffix := range []string{"", "/delete", "/rewrite", "/copy"} {
		if res, _ := other.post(address+suffix, form); res.StatusCode != http.StatusNotFound {
			t.Errorf("POST %s to another Teacher's RPH got %d, want 404", suffix, res.StatusCode)
		}
	}
	if res, _ := s.get(address); res.StatusCode != http.StatusOK {
		t.Errorf("the Teacher's own RPH got %d after another Teacher's attempts, want it kept", res.StatusCode)
	}
	if n := len(s.ai.RPHRequests()); n != 1 {
		t.Errorf("the writer was asked %d times, want only the one write", n)
	}
}
