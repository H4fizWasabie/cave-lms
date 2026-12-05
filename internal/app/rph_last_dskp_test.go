package app_test

import (
	"net/http"
	"path"
	"testing"
)

// makeRPH makes an RPH prompt from the DSKP, ticking its first SP.
func makeRPH(t *testing.T, teacher *site, id string) {
	t.Helper()
	_, form := teacher.get("/teachers?dskp=" + id)
	res, body := teacher.post("/teachers/dskps/"+id+"/rph", rphForm(t, form, "1.1.1"))
	expectStatus(t, res, body, http.StatusOK, "Your RPH prompt")
}

func TestTheRPHPromptPageOpensOnTheDSKPOfTheLastRPHPromptAndALinkChoosesAnother(t *testing.T) {
	t.Parallel()
	admin := newDSKPAdmin(t)
	maths := path.Base(admin.publishedDSKP("Matematik", "Y5"))
	history := path.Base(admin.publishedDSKP("Sejarah", "F1")) // not one of her subjects
	teacher := newDSKPTeacher(admin)

	_, body := teacher.get("/teachers")
	expectAll(t, body, `<option value="`+maths+`" selected>`) // a new Teacher: the first of her subjects'

	makeRPH(t, teacher, history)
	_, body = teacher.get("/teachers")
	expectAll(t, body, `<option value="`+history+`" selected>`, `action="/teachers/dskps/`+history+`/rph"`)
	expectNone(t, body, `<option value="`+maths+`" selected>`)

	_, body = teacher.get("/teachers?dskp=" + maths) // a link still wins
	expectAll(t, body, `<option value="`+maths+`" selected>`)
	expectNone(t, body, `<option value="`+history+`" selected>`)

	makeRPH(t, teacher, maths) // the last one made is the one remembered
	_, body = teacher.get("/teachers")
	expectAll(t, body, `<option value="`+maths+`" selected>`)

	// A mistake makes no prompt, so it remembers nothing.
	_, form := teacher.get("/teachers?dskp=" + history)
	bad := rphForm(t, form, "1.1.1")
	bad.Set("date", "")
	res, body := teacher.post("/teachers/dskps/"+history+"/rph", bad)
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Enter the date of the class.")
	_, body = teacher.get("/teachers")
	expectAll(t, body, `<option value="`+maths+`" selected>`)
}

func TestARememberedDSKPThatIsUnpublishedOrDeletedFallsBackToTheFirstOfTheTeachersSubjects(t *testing.T) {
	t.Parallel()
	admin := newDSKPAdmin(t)
	maths := path.Base(admin.publishedDSKP("Matematik", "Y5"))
	historyPage := admin.publishedDSKP("Sejarah", "F1")
	history := path.Base(historyPage)
	ada := newProDSKPTeacher(admin)

	makeRPH(t, ada, history)
	res, body := admin.post(historyPage+"/unpublish", nil)
	expectRedirect(t, res, body, historyPage)
	_, body = ada.get("/teachers")
	expectAll(t, body, `<option value="`+maths+`" selected>`)
	expectNone(t, body, `<option value="`+history+`"`)
	res, body = admin.post(historyPage+"/publish", nil) // published again, it is remembered still
	expectRedirect(t, res, body, historyPage)
	_, body = ada.get("/teachers")
	expectAll(t, body, `<option value="`+history+`" selected>`)

	// Her own upload, deleted after she made a prompt from it.
	ada.uploadOwnDSKP("Sejarah", "Y4", "ms", pdfFile)
	own := ada.ownDSKPID()
	admin.application.WaitForDSKPReads()
	makeRPH(t, ada, own)
	_, body = ada.get("/teachers")
	expectAll(t, body, `<option value="`+own+`" selected>`)
	res, body = ada.post("/teachers/dskps/"+own+"/delete", nil)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	_, body = ada.get("/teachers")
	expectAll(t, body, `<option value="`+maths+`" selected>`)
}

func TestALinkToADSKPTheTeacherCannotOpenOpensTheUsualOneWithANotice(t *testing.T) {
	t.Parallel()
	admin := newDSKPAdmin(t)
	maths := path.Base(admin.publishedDSKP("Matematik", "Y5"))
	historyPage := admin.publishedDSKP("Sejarah", "F1")
	history := path.Base(historyPage)
	ada := newProDSKPTeacher(admin)
	notice := "That DSKP is no longer available, so your usual one is open."

	_, body := ada.get("/teachers")
	expectNone(t, body, notice) // no link, no notice
	_, body = ada.get("/teachers?dskp=" + history)
	expectAll(t, body, `<option value="`+history+`" selected>`)
	expectNone(t, body, notice) // one she may open

	// Someone else's upload.
	bob := admin.second()
	bob.loginAsNewLearner("Bob", "bob@example.com", teachersPassword)
	res, form := bob.saveTeacherProfile("Sejarah", "Y4")
	expectRedirect(t, res, form, "/teachers")
	admin.ageTrial(20)
	admin.giveTeacherPro("bob@example.com", "month")
	bob.uploadOwnDSKP("Sejarah", "Y4", "ms", pdfFile)
	admin.application.WaitForDSKPReads()
	others := bob.ownDSKPID()

	res, body = admin.post(historyPage+"/unpublish", nil)
	expectRedirect(t, res, body, historyPage)
	for _, link := range []string{history, others, "999999", "abc"} { // unpublished, someone else's, missing, not a number
		_, body = ada.get("/teachers?dskp=" + link)
		expectAll(t, body, `<option value="`+maths+`" selected>`, notice)
		expectNone(t, body, `<option value="`+link+`"`)
	}
	_, body = ada.getAsking("/teachers?dskp="+history, "ms")
	expectAll(t, body, "DSKP itu tidak lagi tersedia, jadi DSKP biasa anda dibuka.")
	_, body = ada.get("/teachers?dskp=" + maths)
	expectNone(t, body, notice)
}
