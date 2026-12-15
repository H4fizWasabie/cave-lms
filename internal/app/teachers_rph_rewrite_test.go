package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/aiwriter"
	"github.com/H4fizWasabie/cave-lms/internal/testutil"
)

var rewritten = aiwriter.RPH{Objectives: "New objectives", SuccessCriteria: "New criteria", ActivityStart: "New start", ActivityDevelopment: "New development",
	ActivityClosing: "New closing", BBM: "New BBM", EMK: "New EMK", Assessment: "New assessment"}

func TestRewritingAnRPHAsksTheAIAgainForTheSameStandardsReplacesItsHeadingsAndKeepsTheReflection(t *testing.T) {
	t.Parallel()
	s := rphAdmin(t)
	address := slotAddress(t, s, "2026-03-02", 0)
	res, body := writeRPH(t, s, address, "1.1.1", "1.2.1")
	expectRedirect(t, res, body, address)
	form := editorForm(t, s, address)
	form.Set("objectives", "Objectives I typed myself")
	form.Set("reflection", "Typed after the lesson.")
	res, body = s.post(address, form)
	expectRedirect(t, res, body, address)
	_, body = s.get(address)
	expectAll(t, body, `action="`+address+`/rewrite"`, "Rewrite", "· edited")

	s.ai.ReplyRPHs(testutil.FakeRPHReply{RPH: rewritten})
	res, body = s.post(address+"/rewrite", url.Values{})
	expectRedirect(t, res, body, address)
	_, body = s.get(address)
	_, texts := headingsOf(body)
	want := []string{rewritten.Objectives, rewritten.SuccessCriteria, rewritten.ActivityStart, rewritten.ActivityDevelopment, rewritten.ActivityClosing,
		rewritten.BBM, rewritten.EMK, rewritten.Assessment, "Typed after the lesson."}
	if strings.Join(texts[3:], "|") != strings.Join(want, "|") {
		t.Errorf("after the rewrite the headings read %q, want the new AI headings and the reflection typed", texts)
	}
	if !strings.Contains(texts[2], "1.1.1") || !strings.Contains(texts[2], "1.2.1") {
		t.Errorf("the rewritten RPH's Standard Pembelajaran reads %q, want both standards still", texts[2])
	}
	expectNone(t, body, "· edited") // the AI's headings are fresh, so nothing of it is the Teacher's edit

	// The AI was told the same thing both times.
	got := s.ai.RPHRequests()
	if len(got) != 2 || got[0].Language != got[1].Language || got[0].Subject != got[1].Subject || got[0].Year != got[1].Year || got[0].Minutes != got[1].Minutes ||
		len(got[1].Standards) != 2 || got[0].Standards[0] != got[1].Standards[0] || got[0].Standards[1] != got[1].Standards[1] {
		t.Errorf("the writer was asked %#v, want the same request twice", got)
	}
}

func TestAFailedRewriteKeepsTheOldRPHAndSaysSo(t *testing.T) {
	t.Parallel()
	s, address := writtenRPH(t)
	for name, reply := range map[string]testutil.FakeRPHReply{"an outage": {Err: aiwriter.ErrUnavailable}, "a spent limit": {Err: aiwriter.ErrOverLimit}} {
		s.ai.ReplyRPHs(reply)
		res, body := s.post(address+"/rewrite", url.Values{})
		expectStatus(t, res, body, http.StatusServiceUnavailable, "could not rewrite this RPH")
		expectAll(t, body, testutil.FakeRPH.Objectives)
		_, body = s.get(address)
		if _, texts := headingsOf(body); texts[3] != testutil.FakeRPH.Objectives {
			t.Errorf("after %s the objectives read %q, want the old ones", name, texts[3])
		}
	}
	s.ai.ReplyRPHs(testutil.FakeRPHReply{}, testutil.FakeRPHReply{}) // blank headings twice
	res, body := s.post(address+"/rewrite", url.Values{})
	expectStatus(t, res, body, http.StatusServiceUnavailable, "could not rewrite this RPH")
}

func TestAnRPHWhoseSlotWasRemovedCanBeRewrittenButNotOneWhoseDSKPIsGone(t *testing.T) {
	t.Parallel()
	s := myScheduleAdmin(t, "selangor", mon2)
	dskp := s.publishedDSKP("Sains", "Y4")
	res, body := s.addSlot(slotForm())
	expectRedirect(t, res, body, "/teachers/schedule")
	address := slotAddress(t, s, "2026-03-02", 0)
	res, body = writeRPH(t, s, address, "1.1.1")
	expectRedirect(t, res, body, address)
	s.post("/teachers/schedule/"+refOfAddress(address)+"/delete", nil)

	s.ai.ReplyRPHs(testutil.FakeRPHReply{RPH: rewritten})
	res, body = s.post(address+"/rewrite", url.Values{})
	expectRedirect(t, res, body, address)
	if _, texts := headingsOf(pageOf(s, address)); texts[3] != rewritten.Objectives {
		t.Errorf("a removed Slot's RPH reads %q after a rewrite, want the new objectives", texts[3])
	}

	// With the DSKP unpublished there is nothing to write from: no AI call, and the RPH is as it was.
	res, body = s.post(dskp+"/unpublish", nil)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	before := len(s.ai.RPHRequests())
	res, body = s.post(address+"/rewrite", url.Values{})
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "no longer has the DSKP")
	if n := len(s.ai.RPHRequests()); n != before {
		t.Errorf("the writer was asked %d more times for an RPH with no DSKP, want none", n-before)
	}
	if _, texts := headingsOf(pageOf(s, address)); texts[3] != rewritten.Objectives {
		t.Errorf("a refused rewrite changed the objectives to %q", texts[3])
	}
}

func TestOnlyTheTeachersOwnWrittenRPHCanBeRewritten(t *testing.T) {
	t.Parallel()
	s, _ := writtenRPH(t)
	if res, _ := s.post(slotAddress(t, s, "2026-03-09", 0)+"/rewrite", url.Values{}); res.StatusCode != http.StatusNotFound {
		t.Errorf("rewriting a Slot with no RPH got %d, want 404", res.StatusCode)
	}
}
