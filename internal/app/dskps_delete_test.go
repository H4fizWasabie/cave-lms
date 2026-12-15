package app_test

import (
	"net/http"
	"path"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/aiwriter"
	"github.com/H4fizWasabie/cave-lms/internal/testutil"
)

// dskpExists reports whether the library has a DSKP of id.
func dskpExists(t *testing.T, s *site, id string) bool {
	t.Helper()
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM dskps WHERE id = $1`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n == 1
}

func TestTheAdminDeletesAFailedLibraryDSKPAndEverythingPointingAtItLetsGo(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	teacher := newDSKPTeacher(s)
	s.ai.ReplyDSKPs(testutil.FakeDSKPReply{Err: aiwriter.ErrOverLimit})
	failed := s.uploadedDSKP("Sains", "Y4")
	s.application.WaitForDSKPReads()
	id := path.Base(failed)

	_, body := s.get(failed)
	expectAll(t, body, "Failed", `action="`+failed+`/delete"`, "Delete")
	_, body = s.get("/admin/dskps")
	expectAll(t, body, `href="`+failed+`"`)

	// What refers to it: an edition's replaces_id and a Teacher's last DSKP are cleared, its standards go with it.
	for _, q := range []string{
		`INSERT INTO dskps (owner_id, subject, year, language, state, replaces_id) SELECT NULL, 'Sains', 'Y4', 'ms', 'draft', $1::bigint`,
		`INSERT INTO dskp_sks (dskp_id, position, grouping, topic, code, text) VALUES ($1::bigint, 1, 'T', 'T', '1', 'x')`,
		`UPDATE teacher_profiles SET last_dskp_id = $1::bigint`,
	} {
		if _, err := s.db.Exec(q, id); err != nil {
			t.Fatal(err)
		}
	}

	res, body := s.post(failed+"/delete", nil)
	expectRedirect(t, res, body, "/admin/dskps")
	if dskpExists(t, s, id) {
		t.Fatal("the failed DSKP is still in the library")
	}
	res, body = s.get(failed)
	expectStatus(t, res, body, http.StatusNotFound, "")
	var left int
	if err := s.db.QueryRow(`SELECT (SELECT count(*) FROM dskps WHERE replaces_id IS NOT NULL) + (SELECT count(*) FROM dskp_sks) + (SELECT count(*) FROM teacher_profiles WHERE last_dskp_id IS NOT NULL)`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("%d references to the deleted DSKP were left", left)
	}
	res, body = s.post(failed+"/delete", nil) // already gone
	expectStatus(t, res, body, http.StatusNotFound, "")
	_, body = teacher.get("/teachers")
	expectNone(t, body, "Sains")
}

func TestOnlyAFailedLibraryDSKPCanBeDeletedAndOnlyByTheAdmin(t *testing.T) {
	t.Parallel()
	s := newDSKPAdmin(t)
	teacher := newProDSKPTeacher(s)

	published := s.publishedDSKP("Sains", "Y4")
	draft := s.uploadedDSKP("Sejarah", "Y5")
	s.application.WaitForDSKPReads()
	release := s.ai.HoldDSKPs()
	reading := s.uploadedDSKP("Geografi", "Y5")
	s.ai.ReplyDSKPs(testutil.FakeDSKPReply{Err: aiwriter.ErrUnavailable})
	teacher.uploadOwnDSKP("Fizik", "F4", "en", pdfFile)
	own := teacher.ownDSKPID()

	for _, p := range []string{published, draft, reading, "/admin/dskps/" + own, "/admin/dskps/999999", "/admin/dskps/nope"} {
		res, body := s.post(p+"/delete", nil)
		expectStatus(t, res, body, http.StatusNotFound, "")
	}
	for _, id := range []string{path.Base(published), path.Base(draft), path.Base(reading), own} {
		if !dskpExists(t, s, id) {
			t.Errorf("DSKP %s was deleted", id)
		}
	}
	_, body := s.get(published)
	expectNone(t, body, `/delete"`)

	res, body := teacher.post(published+"/delete", nil)
	expectStatus(t, res, body, http.StatusForbidden, "")
	release()
	s.application.WaitForDSKPReads()
}
