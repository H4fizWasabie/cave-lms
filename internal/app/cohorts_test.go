package app_test

import (
	"context"
	"database/sql"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/app"
)

const password = "correct horse battery"

// cohortSite is a site with its Admin logged in.
func cohortSite(t *testing.T) *site {
	t.Helper()
	s := newSite(t)
	s.loginAsNewAdmin("Abah", "admin@example.com", password)
	return s
}

func (s *site) number(query string, args ...any) int64 {
	s.t.Helper()
	var n int64
	if err := s.db.QueryRow(query, args...).Scan(&n); err != nil {
		s.t.Fatalf("%s: %v", query, err)
	}
	return n
}

// run is exec with arguments.
func (s *site) run(query string, args ...any) {
	s.t.Helper()
	if _, err := s.db.Exec(query, args...); err != nil {
		s.t.Fatalf("%s: %v", query, err)
	}
}

func id(n int64) string { return strconv.FormatInt(n, 10) }

// posted posts form to path as the logged-in Admin and expects the redirect that follows a saved change.
func (s *site) posted(path string, form url.Values) {
	s.t.Helper()
	res, body := s.post(path, form)
	expectStatus(s.t, res, body, http.StatusSeeOther, "")
}

func schoolForm(name, state string) url.Values {
	return url.Values{"name": {name}, "state": {state}}
}

func (s *site) addSchool(name, state string) int64 {
	s.t.Helper()
	s.posted("/admin/schools", schoolForm(name, state))
	return s.number(`SELECT id FROM schools WHERE name = $1 AND state = $2`, name, state)
}

func cohortForm(track, name, startsOn string, org string) url.Values {
	return url.Values{"track": {track}, "name": {name}, "starts_on": {startsOn}, "organisation_id": {org}}
}

func (s *site) addCohort(track, name, org string) int64 {
	s.t.Helper()
	s.posted("/admin/cohorts", cohortForm(track, name, "2027-03-01", org))
	return s.number(`SELECT id FROM cohorts WHERE name = $1`, name)
}

func inviteForm(name, email, role string, school int64) url.Values {
	f := url.Values{"name": {name}, "email": {email}, "role": {role}}
	if school != 0 {
		f.Set("school_id", id(school))
	}
	return f
}

// invite gives the role on Cohort cohort and returns the grant's ID.
func (s *site) invite(cohort int64, name, email, role string, school int64) int64 {
	s.t.Helper()
	s.posted("/admin/cohorts/"+id(cohort)+"/people", inviteForm(name, email, role, school))
	return s.number(`SELECT max(id) FROM cohort_roles`)
}

func (s *site) inviteRep(org, name, email string) int64 {
	s.t.Helper()
	s.posted("/admin/organisations/"+org+"/representatives", url.Values{"name": {name}, "email": {email}})
	return s.number(`SELECT max(id) FROM cohort_roles`)
}

// accept sets the invited account's password with the link it was sent and logs it in, in its own browser.
func (s *site) accept(email string) *site {
	s.t.Helper()
	c := s.second()
	link := c.lastEmailLinkPath(email, "/reset-password")
	res, body := c.resetPassword(resetToken(s.t, link), password)
	expectStatus(s.t, res, body, http.StatusOK, "Your password has been changed")
	res, body = c.login(email, password)
	expectStatus(s.t, res, body, http.StatusSeeOther, "")
	return c
}

func (s *site) accountID(email string) int64 {
	s.t.Helper()
	return s.number(`SELECT id FROM learners WHERE lower(email) = lower($1)`, email)
}

// cohortFixture is two Organisations, three Academy Cohorts, two ADAM 6M Cohorts and two Schools.
type cohortFixture struct {
	orgA, orgB                   string
	a1, a2, b1, x, y             int64
	schoolOne, schoolTwo, missng int64
}

func (s *site) cohortFixture() cohortFixture {
	s.t.Helper()
	f := cohortFixture{missng: 999999}
	// addOrganisation takes the last by name, so these are added in that order.
	f.orgA = s.addOrganisation("Akademi Rekaan", pngFile)
	f.orgB = s.addOrganisation("Institut Contoh", pngFile)
	f.a1 = s.addCohort("academy", "Kohort Satu", f.orgA)
	f.a2 = s.addCohort("academy", "Kohort Dua", f.orgA)
	f.b1 = s.addCohort("academy", "Kohort Tiga", f.orgB)
	f.x = s.addCohort("adam6m", "Kohort Empat", "")
	f.y = s.addCohort("adam6m", "Kohort Lima", "")
	f.schoolOne = s.addSchool("SMK Rekaan Satu", "selangor")
	f.schoolTwo = s.addSchool("SMK Rekaan Dua", "kedah")
	return f
}

func TestOnlyTheRightAccountsSeeACohort(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	f := s.cohortFixture()
	s.invite(f.a1, "Jurulatih Satu", "trainer@example.com", "trainer", 0)
	s.invite(f.x, "Guru Satu", "teacher@example.com", "monitoring_teacher", f.schoolOne)
	s.invite(f.x, "Guru Dua", "teacher2@example.com", "monitoring_teacher", f.schoolTwo)
	s.inviteRep(f.orgA, "Wakil Satu", "rep@example.com")
	trainer, teacher, rep := s.accept("trainer@example.com"), s.accept("teacher@example.com"), s.accept("rep@example.com")
	plain := s.second()
	plain.loginAsNewLearner("Ada", "ada@example.com", password)
	visitor := s.second()

	all := []int64{f.a1, f.a2, f.b1, f.x, f.y, f.missng}
	for who, c := range map[string]struct {
		browser *site
		email   string
		sees    []int64
	}{
		"Admin":                       {s, "admin@example.com", []int64{f.a1, f.a2, f.b1, f.x, f.y}},
		"Trainer":                     {trainer, "trainer@example.com", []int64{f.a1}},
		"Monitoring teacher":          {teacher, "teacher@example.com", []int64{f.x}},
		"Organisation representative": {rep, "rep@example.com", []int64{f.a1, f.a2}},
		"plain account":               {plain, "ada@example.com", nil},
	} {
		learner := s.accountID(c.email)
		_, missing := c.browser.get("/my-cohorts/" + id(f.missng))
		for _, cohort := range all {
			seen := slices.Contains(c.sees, cohort)
			ok, whole, schools, err := s.application.CohortAccess(context.Background(), learner, who == "Admin", cohort)
			if err != nil {
				t.Fatal(err)
			}
			wantSchools := []int64(nil)
			if who == "Monitoring teacher" && seen {
				wantSchools = []int64{f.schoolOne} // never the other School of the same Cohort
			}
			if ok != seen || whole != (seen && wantSchools == nil) || !slices.Equal(schools, wantSchools) {
				t.Errorf("%s, Cohort %d: access = %v, whole %v, Schools %v; want %v, Schools %v", who, cohort, ok, whole, schools, seen, wantSchools)
			}
			res, body := c.browser.get("/my-cohorts/" + id(cohort))
			want := http.StatusNotFound
			if seen {
				want = http.StatusOK
			}
			if res.StatusCode != want {
				t.Errorf("%s, Cohort %d: page = %d, want %d", who, cohort, res.StatusCode, want)
			}
			// A Cohort that exists but is not theirs answers exactly like one that does not.
			if !seen && strings.ReplaceAll(body, "/my-cohorts/"+id(cohort), "/my-cohorts/"+id(f.missng)) != missing {
				t.Errorf("%s, Cohort %d: the Not found page differs from a missing Cohort's:\n%s", who, cohort, body)
			}
		}
	}
	for _, path := range []string{"/my-cohorts", "/my-cohorts/" + id(f.a1), "/my-cohorts/" + id(f.missng)} {
		res, body := visitor.get(path)
		expectStatus(t, res, body, http.StatusSeeOther, "")
		if loc := res.Header.Get("Location"); loc != "/login?next="+url.QueryEscape(path) {
			t.Errorf("Visitor at %s sent to %q", path, loc)
		}
	}
	for _, path := range []string{"/my-cohorts/0", "/my-cohorts/-1", "/my-cohorts/abc"} {
		res, body := plain.get(path)
		expectStatus(t, res, body, http.StatusNotFound, "")
	}

	// Each lists their own, with a monitoring teacher's own School only.
	_, body := teacher.get("/my-cohorts")
	expectAll(t, body, "Kohort Empat", "SMK Rekaan Satu", "ADAM 6M")
	expectNone(t, body, "SMK Rekaan Dua", "Kohort Lima", "Kohort Satu")
	_, body = teacher.get("/my-cohorts/" + id(f.x))
	expectAll(t, body, "SMK Rekaan Satu", "Monitoring teacher")
	expectNone(t, body, "SMK Rekaan Dua")
	_, body = rep.get("/my-cohorts")
	expectAll(t, body, "Kohort Satu", "Kohort Dua", "The Cave Academy")
	expectNone(t, body, "Kohort Tiga", "Kohort Empat")
	_, body = s.get("/my-cohorts") // the Admin holds no role, so has none of their own
	expectAll(t, body, "You have no cohorts yet.")
	expectNone(t, body, "Kohort Satu", `href="/my-cohorts"`)
	res, body := plain.get("/my-cohorts")
	expectStatus(t, res, body, http.StatusOK, "You have no cohorts yet.")

	s.invite(f.x, "Abah", "admin@example.com", "monitoring_teacher", f.schoolTwo)
	for _, path := range []string{"/my-cohorts", "/my-cohorts/" + id(f.x)} {
		_, body = s.get(path)
		expectAll(t, body, "Kohort Empat", "SMK Rekaan Dua", `href="/my-cohorts"`)
		expectNone(t, body, "SMK Rekaan Satu")
	}

	// The menu link is only for an account with a role.
	_, body = trainer.get("/courses")
	expectAll(t, body, `href="/my-cohorts"`)
	_, body = plain.get("/courses")
	expectNone(t, body, `href="/my-cohorts"`)
}

func TestARemovedRoleStopsAccessOnTheNextRequest(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	f := s.cohortFixture()
	grant := s.invite(f.a1, "Jurulatih Satu", "trainer@example.com", "trainer", 0)
	trainer := s.accept("trainer@example.com")
	res, body := trainer.get("/my-cohorts/" + id(f.a1))
	expectStatus(t, res, body, http.StatusOK, "Kohort Satu")

	confirmPage := "/admin/grants/" + id(grant) + "/remove"
	res, body = s.get(confirmPage)
	expectStatus(t, res, body, http.StatusOK, "Jurulatih Satu")
	res, body = s.post(confirmPage, nil)
	expectRedirect(t, res, body, confirmPage)
	res, body = trainer.get("/my-cohorts/" + id(f.a1))
	expectStatus(t, res, body, http.StatusOK, "Kohort Satu")

	res, body = s.post(confirmPage, confirming)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	if loc := res.Header.Get("Location"); loc != "/admin/cohorts/"+id(f.a1) {
		t.Fatalf("remove redirected to %q", loc)
	}
	res, body = trainer.get("/my-cohorts/" + id(f.a1))
	expectStatus(t, res, body, http.StatusNotFound, "")
	res, body = s.get(confirmPage)
	expectStatus(t, res, body, http.StatusNotFound, "")
}

func TestInvitingAnAccountThatHasAPasswordOnlyGivesItTheRole(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	f := s.cohortFixture()
	ada := s.second()
	ada.loginAsNewLearner("Ada Lovelace", "ada@example.com", password)

	s.invite(f.a1, "Nama Lain", "ADA@example.com", "trainer", 0)
	expectEmail(t, s.lastEmailTo("ada@example.com"), "You have a new role on CAVELMS", "https://cave.example.invalid/my-cohorts")
	m := s.lastEmailTo("ada@example.com")
	expectAll(t, m.Body, "Trainer", "Kohort Satu")
	expectNone(t, m.Body, "reset-password", "Nama Lain")
	if n := s.number(`SELECT count(*) FROM learners WHERE name = 'Ada Lovelace'`); n != 1 {
		t.Fatal("the invitation changed a verified account's name")
	}
	res, body := ada.get("/my-cohorts/" + id(f.a1))
	expectStatus(t, res, body, http.StatusOK, "Kohort Satu")
	_, body = s.get("/admin/cohorts/" + id(f.a1))
	expectAll(t, body, "Ada Lovelace", "ada@example.com")
	expectNone(t, body, "Send the link again")

	sent := len(s.mail.Messages())
	res, body = s.post("/admin/cohorts/"+id(f.a1)+"/people", inviteForm("Ada", "ada@example.com", "trainer", 0))
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "already has that role")
	if len(s.mail.Messages()) != sent || s.number(`SELECT count(*) FROM cohort_roles`) != 1 {
		t.Fatal("inviting twice sent mail or gave the role twice")
	}
	ada.login("ada@example.com", password)

	// An Admin account can hold grants too.
	s.invite(f.a1, "Abah", "admin@example.com", "trainer", 0)
	_, body = s.get("/my-cohorts")
	expectAll(t, body, "Kohort Satu", `href="/my-cohorts"`)
}

func TestInvitingANewAddressMailsALinkToSetAPasswordThatLivesSevenDays(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	f := s.cohortFixture()
	grant := s.invite(f.x, "Guru Satu", "guru@example.com", "monitoring_teacher", f.schoolOne)

	m := s.lastEmailTo("guru@example.com")
	expectEmail(t, m, "Set your password for your role on CAVELMS", "https://cave.example.invalid/reset-password?token=")
	expectAll(t, m.Body, "Monitoring teacher", "Kohort Empat", "SMK Rekaan Satu", "7 days", "https://cave.example.invalid/forgot-password")
	if n := s.number(`SELECT count(*) FROM one_time_tokens WHERE purpose = 'reset_password'
		AND expires_at > now() + interval '6 days 23 hours' AND expires_at <= now() + interval '7 days'`); n != 1 {
		t.Fatal("the invitation's link does not live 7 days")
	}
	_, body := s.get("/admin/cohorts/" + id(f.x))
	expectAll(t, body, "Guru Satu", "SMK Rekaan Satu", "has not set a password", "Send the link again")

	// Sending the link again replaces it.
	first := resetToken(t, s.lastEmailLinkPath("guru@example.com", "/reset-password"))
	s.posted("/admin/grants/"+id(grant)+"/send", nil)
	second := resetToken(t, s.lastEmailLinkPath("guru@example.com", "/reset-password"))
	if first == second {
		t.Fatal("no new link was sent")
	}
	res, body := s.second().resetPassword(first, password)
	expectStatus(t, res, body, http.StatusBadRequest, "already been used")

	// Once it has expired, "forgot password" works for them.
	s.run(`UPDATE one_time_tokens SET expires_at = now() - interval '1 minute'`)
	res, body = s.second().resetPassword(second, password)
	expectStatus(t, res, body, http.StatusGone, "expired")
	guru := s.second()
	guru.forgotPassword("guru@example.com")
	guru = guru.accept("guru@example.com")
	res, body = guru.get("/my-cohorts/" + id(f.x))
	expectStatus(t, res, body, http.StatusOK, "Kohort Empat")

	// With a password set, there is nothing to send again.
	_, body = s.get("/admin/cohorts/" + id(f.x))
	expectNone(t, body, "Send the link again")
	sent := len(s.mail.Messages())
	res, body = s.post("/admin/grants/"+id(grant)+"/send", nil)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	if len(s.mail.Messages()) != sent {
		t.Fatal("a link was sent to an account that has a password")
	}
	res, body = guru.get("/my-cohorts")
	expectStatus(t, res, body, http.StatusOK, "Kohort Empat")
}

func TestInvitingAnAddressSomeoneRegisteredButNeverVerifiedLeavesThemNothing(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	f := s.cohortFixture()
	const email, theirs = "guru@example.com", "someone else's password"
	other := s.second()
	res, body := other.register("Orang Lain", "GURU@Example.com", theirs)
	expectStatus(t, res, body, http.StatusOK, "Check your email")
	var oldVerify string
	const typedFirst = "GURU@Example.com"
	learner := s.accountID(email)
	s.run(`UPDATE learners SET username = 'orang-lain' WHERE id = $1`, learner)
	// Unverified accounts cannot log in, but one left over must end all the same.
	s.run(`INSERT INTO sessions (token_hash, learner_id, expires_at) VALUES ('\x01', $1, now() + interval '1 day')`, learner)

	// The stranger has used up the emails an address may be sent; the invitation still goes.
	for range 4 {
		other.post("/verify/resend", url.Values{"email": {email}})
	}
	oldVerify = other.lastVerifyPath(typedFirst) // the newest link, which works until the invitation
	s.invite(f.a1, "Guru Sebenar", email, "trainer", 0)
	expectEmail(t, s.lastEmailTo(email), "Set your password for your role on CAVELMS", "/reset-password?token=")

	if n := s.number(`SELECT count(*) FROM sessions WHERE learner_id = $1`, learner); n != 0 {
		t.Fatal("its sessions did not end")
	}
	if n := s.number(`SELECT count(*) FROM learners WHERE id = $1 AND name = 'Guru Sebenar' AND email = $2 AND username <> 'orang-lain' AND verified_at IS NULL`, learner, email); n != 1 {
		t.Fatal("the account does not carry the name and address the Admin typed")
	}
	old, err := url.Parse(oldVerify)
	if err != nil {
		t.Fatal(err)
	}
	res, body = other.post("/verify", url.Values{"token": {old.Query().Get("token")}})
	expectStatus(t, res, body, http.StatusBadRequest, "not valid")
	res, body = other.login(email, theirs)
	expectStatus(t, res, body, http.StatusUnauthorized, "Email or password is incorrect")
	res, body = other.get("/my-cohorts")
	expectStatus(t, res, body, http.StatusSeeOther, "")

	// Nobody can have a link mailed that verifies the address without setting a password.
	sent := len(s.mail.Messages())
	s.run(`DELETE FROM one_time_tokens WHERE purpose = 'verify_email'`)
	other.post("/verify/resend", url.Values{"email": {email}})
	if n := s.number(`SELECT count(*) FROM one_time_tokens WHERE purpose = 'verify_email'`); n != 0 || len(s.mail.Messages()) != sent {
		t.Fatal("an invited account was sent a link that only verifies")
	}

	guru := s.accept(email)
	res, body = guru.get("/my-cohorts/" + id(f.a1))
	expectStatus(t, res, body, http.StatusOK, "Kohort Satu")
}

func TestInvitationsRefuseWhatTheTrackDoesNotAllow(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	f := s.cohortFixture()
	sent := len(s.mail.Messages())
	for name, c := range map[string]struct {
		cohort int64
		form   url.Values
		want   string
	}{
		"a monitoring teacher on an Academy Cohort": {f.a1, inviteForm("Guru", "g@example.com", "monitoring_teacher", f.schoolOne), "Choose a role"},
		"a trainer on an ADAM 6M Cohort":            {f.x, inviteForm("Guru", "g@example.com", "trainer", 0), "Choose a role"},
		"a representative on a Cohort":              {f.a1, inviteForm("Guru", "g@example.com", "organisation_rep", 0), "Choose a role"},
		"no School":                                 {f.x, inviteForm("Guru", "g@example.com", "monitoring_teacher", 0), "Choose a school"},
		"a School that does not exist":              {f.x, inviteForm("Guru", "g@example.com", "monitoring_teacher", 999999), "Choose a school"},
		"no name":                                   {f.a1, inviteForm(" ", "g@example.com", "trainer", 0), "Enter the person"},
		"a bad email":                               {f.a1, inviteForm("Guru", "nobody", "trainer", 0), "valid email"},
	} {
		res, body := s.post("/admin/cohorts/"+id(c.cohort)+"/people", c.form)
		if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, c.want) {
			t.Errorf("%s: %d, want 422 containing %q", name, res.StatusCode, c.want)
		}
	}
	if len(s.mail.Messages()) != sent || s.number(`SELECT count(*) FROM cohort_roles`) != 0 || s.number(`SELECT count(*) FROM learners`) != 1 {
		t.Fatal("a refused invitation made something")
	}
}

func TestTheDatabaseRefusesGrantsAndCohortsThatBreakTheirRules(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	f := s.cohortFixture()
	s.invite(f.a1, "Jurulatih", "t@example.com", "trainer", 0)
	who := s.accountID("t@example.com")
	org, _ := strconv.ParseInt(f.orgA, 10, 64)
	for name, c := range map[string]struct {
		role                string
		cohort, school, org any
	}{
		"the same grant twice":                      {"trainer", f.a1, nil, nil},
		"a trainer on an ADAM 6M Cohort":            {"trainer", f.x, nil, nil},
		"a monitoring teacher on an Academy Cohort": {"monitoring_teacher", f.a1, f.schoolOne, nil},
		"a monitoring teacher with no School":       {"monitoring_teacher", f.x, nil, nil},
		"a trainer with a School":                   {"trainer", f.a2, f.schoolOne, nil},
		"a trainer with no Cohort":                  {"trainer", nil, nil, nil},
		"a representative of no Organisation":       {"organisation_rep", nil, nil, nil},
		"a representative with a Cohort":            {"organisation_rep", f.a1, nil, org},
		"no such role":                              {"owner", nil, nil, org},
	} {
		_, err := s.db.Exec(`INSERT INTO cohort_roles (learner_id, role, cohort_id, school_id, organisation_id) VALUES ($1, $2, $3, $4, $5)`,
			who, c.role, c.cohort, c.school, c.org)
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for name, q := range map[string]string{
		"an Academy Cohort with no Organisation": `INSERT INTO cohorts (track, name, starts_on) VALUES ('academy', 'X', '2027-01-01')`,
		"an ADAM 6M Cohort with one":             `INSERT INTO cohorts (track, name, starts_on, organisation_id) VALUES ('adam6m', 'X', '2027-01-01', ` + f.orgA + `)`,
		"a blank Cohort name":                    `INSERT INTO cohorts (track, name, starts_on) VALUES ('adam6m', '', '2027-01-01')`,
		"a blank School name":                    `INSERT INTO schools (name, state) VALUES ('', 'kedah')`,
		"the same School in another case":        `INSERT INTO schools (name, state) VALUES ('smk rekaan satu', 'selangor')`,
	} {
		if _, err := s.db.Exec(q); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestSchoolsAreKeptByNameAndState(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	s.addSchool("SMK Rekaan", "selangor")
	s.addSchool("SMK Rekaan", "kedah") // the same name in another state
	res, body := s.post("/admin/schools", schoolForm("smk rekaan", "selangor"))
	expectStatus(t, res, body, http.StatusConflict, "already a school with this name")
	res, body = s.post("/admin/schools", schoolForm(" ", "selangor"))
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Enter the name")
	res, body = s.post("/admin/schools", schoolForm("SMK Lain", "narnia"))
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Choose a state")
	res, body = s.get("/admin/schools")
	expectStatus(t, res, body, http.StatusOK, "SMK Rekaan")
	expectAll(t, body, "Selangor", "Kedah")
	res, body = s.get("/admin/schools/999999/edit")
	expectStatus(t, res, body, http.StatusNotFound, "")
}

func TestTheCohortPagesShowDayAndPhaseAndKeepTheTrack(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	f := s.cohortFixture()
	clock := func(day string) {
		at, err := time.Parse(time.RFC3339, day+"T12:00:00+08:00")
		if err != nil {
			t.Fatal(err)
		}
		s.application.SetClock(func() time.Time { return at })
	}
	clock("2027-02-28")
	res, body := s.get("/admin/cohorts")
	expectStatus(t, res, body, http.StatusOK, "Starts on 1 March 2027")
	_, body = s.get("/admin/cohorts/" + id(f.a1) + "/edit")
	expectNone(t, body, "every phase date moves")
	clock("2027-04-11")
	res, body = s.get("/admin/cohorts")
	expectStatus(t, res, body, http.StatusOK, "Day 42 · Phase 2")
	expectAll(t, body, "Akademi Rekaan", "Institut Contoh", "ADAM 6M")
	_, body = s.getAsking("/admin/cohorts", "ms")
	expectAll(t, body, "Hari 42 · Fasa 2", "Kohort")
	_, body = s.get("/admin/cohorts/" + id(f.a1) + "/edit")
	expectAll(t, body, "every phase date moves")
	expectNone(t, body, `name="track"`)
	clock("2027-05-30")
	res, body = s.get("/admin/cohorts/" + id(f.a1))
	expectStatus(t, res, body, http.StatusOK, "Ended")

	// The track is fixed, and an ADAM 6M Cohort never takes an Organisation.
	s.posted("/admin/cohorts/"+id(f.x), cohortForm("academy", "Kohort Empat", "2027-03-02", f.orgA))
	if n := s.number(`SELECT count(*) FROM cohorts WHERE id = $1 AND track = 'adam6m' AND organisation_id IS NULL AND starts_on = '2027-03-02'`, f.x); n != 1 {
		t.Fatal("the edit changed the track or gave an Organisation")
	}
	for name, form := range map[string]url.Values{
		"no track":        cohortForm("", "K", "2027-03-01", ""),
		"no name":         cohortForm("adam6m", " ", "2027-03-01", ""),
		"no date":         cohortForm("adam6m", "K", "", ""),
		"a silly year":    cohortForm("adam6m", "K", "0000-01-01", ""),
		"no Organisation": cohortForm("academy", "K", "2027-03-01", ""),
		"a missing one":   cohortForm("academy", "K", "2027-03-01", "999999"),
	} {
		if res, _ := s.post("/admin/cohorts", form); res.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d, want 422", name, res.StatusCode)
		}
	}
}

func TestOnlyWhatNothingRefersToCanBeDeleted(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	f := s.cohortFixture()
	teacher := s.invite(f.x, "Guru", "g@example.com", "monitoring_teacher", f.schoolOne)
	rep := s.inviteRep(f.orgB, "Wakil", "w@example.com")

	refused := func(path, why string) {
		t.Helper()
		res, body := s.post(path, confirming)
		expectStatus(t, res, body, http.StatusConflict, why)
	}
	refused("/admin/cohorts/"+id(f.x)+"/delete", "still has people")
	refused("/admin/schools/"+id(f.schoolOne)+"/delete", "still has monitoring teachers")
	refused("/admin/organisations/"+f.orgA+"/delete", "has cohorts")
	s.posted("/admin/cohorts/"+id(f.b1)+"/delete", confirming)
	refused("/admin/organisations/"+f.orgB+"/delete", "has representatives")

	s.posted("/admin/grants/"+id(teacher)+"/remove", confirming)
	res, body := s.post("/admin/grants/"+id(rep)+"/remove", confirming)
	expectStatus(t, res, body, http.StatusSeeOther, "")
	if loc := res.Header.Get("Location"); loc != "/admin/organisations/"+f.orgB+"/edit" {
		t.Fatalf("removing a representative redirected to %q", loc)
	}
	path := "/admin/cohorts/" + id(f.x) + "/delete"
	res, body = s.get(path)
	expectStatus(t, res, body, http.StatusOK, "Kohort Empat")
	res, body = s.post(path, nil)
	expectRedirect(t, res, body, path)
	s.posted(path, confirming)
	s.posted("/admin/schools/"+id(f.schoolOne)+"/delete", confirming)
	s.posted("/admin/organisations/"+f.orgB+"/delete", confirming)
	if n := s.number(`SELECT (SELECT count(*) FROM cohorts WHERE id IN ($1, $2)) + (SELECT count(*) FROM schools WHERE id = $3)`, f.x, f.b1, f.schoolOne); n != 0 {
		t.Fatalf("%d rows were not deleted", n)
	}
}

// historyRows counts the Change history lines of one kind.
func (s *site) historyRows(action, entity string, entityID int64) int64 {
	s.t.Helper()
	return s.number(`SELECT count(*) FROM change_history WHERE action = $1 AND entity = $2 AND entity_id = $3`, action, entity, entityID)
}

func TestEveryChangeIsInTheHistoryOnceWithoutNamesOfPeople(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	org := s.addOrganisation("Institut Contoh", pngFile)
	school := s.addSchool("SMK Rekaan", "selangor")
	cohort := s.addCohort("academy", "Kohort Satu", org)
	grant := s.invite(cohort, "Zulkifli Rekaan", "zul@example.com", "trainer", 0)

	s.posted("/admin/schools/"+id(school), schoolForm("SMK Rekaan", "selangor"))             // nothing changes
	s.posted("/admin/cohorts/"+id(cohort), cohortForm("", "Kohort Satu", "2027-03-01", org)) // nothing changes
	s.posted("/admin/schools/"+id(school), schoolForm("SMK Rekaan Baharu", "kedah"))
	s.posted("/admin/cohorts/"+id(cohort), cohortForm("", "Kohort Satu", "2027-04-01", org))
	s.posted("/admin/grants/"+id(grant)+"/remove", confirming)
	s.posted("/admin/cohorts/"+id(cohort)+"/delete", confirming)
	s.posted("/admin/schools/"+id(school)+"/delete", confirming)

	for _, c := range []struct {
		entity string
		id     int64
		update int64
	}{{"school", school, 1}, {"cohort", cohort, 1}, {"cohort_role", grant, 0}} {
		if s.historyRows("create", c.entity, c.id) != 1 || s.historyRows("update", c.entity, c.id) != c.update || s.historyRows("delete", c.entity, c.id) != 1 {
			t.Errorf("%s: want one line for each create and delete and %d for the updates", c.entity, c.update)
		}
	}
	if n := s.number(`SELECT count(*) FROM change_history`); n != 8 {
		t.Errorf("%d lines, want 8", n)
	}
	admin := s.accountID("admin@example.com")
	if n := s.number(`SELECT count(*) FROM change_history WHERE actor_id <> $1`, admin); n != 0 {
		t.Errorf("%d lines have another actor than the Admin", n)
	}
	if n := s.number(`SELECT count(*) FROM change_history h WHERE h::text ~* 'zulkifli|zul@|abah|admin@'`); n != 0 {
		t.Errorf("%d lines hold a person's name or email", n)
	}

	res, body := s.get("/admin/changes")
	expectStatus(t, res, body, http.StatusOK, "Change history")
	expectAll(t, body, "Abah", "Zulkifli Rekaan", "Added", "Changed", "Deleted", "Trainer", "The Cave Academy", "Institut Contoh",
		"Kohort Satu", "SMK Rekaan Baharu", "Selangor", "Kedah", "1 March 2027", "1 April 2027")
	expectNone(t, body, `{"`, ">cohort_role<", "organisation_id", "changes.", "roles.trainer", "starts_on", "learner_id")
	_, body = s.getAsking("/admin/changes", "ms")
	expectAll(t, body, "Sejarah perubahan", "Ditambah", "Diubah", "Dipadam", "Jurulatih", "Kohort", "Sekolah", "1 April 2027")
	expectNone(t, body, "changes.")
	_, body = s.get("/admin/changes?kind=school")
	expectAll(t, body, "SMK Rekaan Baharu")
	expectNone(t, body, "Zulkifli Rekaan", "Institut Contoh")

	// Deleting the accounts of the one who did it and the one it was about leaves the history readable.
	other := s.second()
	other.loginAsNewAdmin("Bea", "bea@example.com", password)
	s.run(`DELETE FROM learners WHERE email IN ('admin@example.com', 'zul@example.com')`)
	res, body = other.get("/admin/changes")
	expectStatus(t, res, body, http.StatusOK, "account no longer exists")
	expectNone(t, body, "Zulkifli Rekaan", "Abah")
}

func TestTheHistoryIsShownAHundredLinesAPage(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	s.run(`INSERT INTO change_history (actor_id, action, entity, entity_id, after)
		SELECT 1, 'create', 'school', n, jsonb_build_object('name', 'Sekolah ' || n, 'state', 'kedah') FROM generate_series(1, 101) n`)
	res, body := s.get("/admin/changes?kind=school")
	expectStatus(t, res, body, http.StatusOK, `href="/admin/changes?page=2&amp;kind=school"`)
	res, body = s.get("/admin/changes?kind=school&page=2")
	expectStatus(t, res, body, http.StatusOK, "Sekolah 1")
	expectNone(t, body, "Sekolah 101", "page=3")
}

func TestTheHistoryCannotBeChangedOrRemoved(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	s.addSchool("SMK Rekaan", "selangor")
	for _, q := range []string{`UPDATE change_history SET actor_id = 0`, `DELETE FROM change_history`, `TRUNCATE change_history`} {
		if _, err := s.db.Exec(q); err == nil {
			t.Errorf("%s was accepted", q)
		}
	}
	if n := s.number(`SELECT count(*) FROM change_history`); n != 1 {
		t.Fatalf("%d lines left, want 1", n)
	}
}

func TestAChangeIsNotSavedWhenItsHistoryFails(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	f := s.cohortFixture()
	grant := s.invite(f.a1, "Jurulatih", "t@example.com", "trainer", 0)
	state := func() string {
		var out string
		if err := s.db.QueryRow(`SELECT concat_ws(' ',
			(SELECT jsonb_agg(to_jsonb(s) ORDER BY id) FROM schools s),
			(SELECT jsonb_agg(to_jsonb(c) ORDER BY id) FROM cohorts c),
			(SELECT jsonb_agg(to_jsonb(g) ORDER BY id) FROM cohort_roles g),
			(SELECT jsonb_agg(to_jsonb(l) ORDER BY id) FROM learners l),
			(SELECT count(*) FROM one_time_tokens))`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	s.run(`CREATE FUNCTION refuse_history() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'refused'; END $$`)
	s.run(`CREATE TRIGGER refuse_history BEFORE INSERT ON change_history FOR EACH ROW EXECUTE FUNCTION refuse_history()`)
	before, sent := state(), len(s.mail.Messages())
	for path, form := range map[string]url.Values{
		"/admin/schools":                                      schoolForm("SMK Baharu", "kedah"),
		"/admin/schools/" + id(f.schoolOne):                   schoolForm("SMK Lain", "kedah"),
		"/admin/schools/" + id(f.schoolOne) + "/delete":       confirming,
		"/admin/cohorts":                                      cohortForm("adam6m", "Kohort Baharu", "2027-01-01", ""),
		"/admin/cohorts/" + id(f.y):                           cohortForm("", "Kohort Lain", "2027-01-01", ""),
		"/admin/cohorts/" + id(f.y) + "/delete":               confirming,
		"/admin/cohorts/" + id(f.x) + "/people":               inviteForm("Guru", "g@example.com", "monitoring_teacher", f.schoolOne),
		"/admin/organisations/" + f.orgA + "/representatives": {"name": {"Wakil"}, "email": {"w@example.com"}},
		"/admin/grants/" + id(grant) + "/remove":              confirming,
	} {
		if res, body := s.post(path, form); res.StatusCode != http.StatusInternalServerError {
			t.Errorf("%s = %d, want 500: %s", path, res.StatusCode, body)
		}
	}
	if after := state(); after != before {
		t.Errorf("something was saved without its history:\n%s\n%s", before, after)
	}
	if len(s.mail.Messages()) != sent {
		t.Error("mail was sent for a change that was not saved")
	}
}

func TestDeletingAnAccountRecordsTheRolesItTakes(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	f := s.cohortFixture()
	s.invite(f.a1, "Abah", "admin@example.com", "trainer", 0)
	s.inviteRep(f.orgA, "Abah", "admin@example.com")
	s.run(`DELETE FROM learners WHERE email = 'admin@example.com'`) // docs/runbook.md, Data requests
	var n sql.NullInt64
	if err := s.db.QueryRow(`SELECT count(*) FROM cohort_roles`).Scan(&n); err != nil || n.Int64 != 0 {
		t.Fatalf("%d grants left (%v)", n.Int64, err)
	}
	// The same records as when the Admin gave them, now as delete lines by nobody.
	if n := s.number(`SELECT count(*) FROM change_history d JOIN change_history c ON c.entity = d.entity
		AND c.entity_id = d.entity_id AND c.action = 'create' AND c.after = d.before
		WHERE d.action = 'delete' AND d.entity = 'cohort_role' AND d.actor_id = 0 AND d.after IS NULL`); n != 2 {
		t.Errorf("%d delete lines match the two roles given, want 2", n)
	}
}

func TestTheCohortMigrationGoesDownAndUpAgain(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	f := s.cohortFixture()
	s.invite(f.a1, "Jurulatih", "t@example.com", "trainer", 0)
	ctx := context.Background()
	if err := app.MigrateDownTo(ctx, s.db, 184); err != nil {
		t.Fatal(err)
	}
	if n := s.number(`SELECT count(*) FROM pg_tables WHERE schemaname = current_schema()
		AND tablename IN ('schools', 'cohorts', 'cohort_roles', 'change_history')`); n != 0 {
		t.Fatalf("%d tables left after Down", n)
	}
	if err := app.MigrateUp(ctx, s.db); err != nil {
		t.Fatal(err)
	}
	s.addSchool("SMK Rekaan", "kedah")
}

// A Monitoring teacher who is also a Teacher may only ever open the Teachers Portal, so it links to their Cohorts.
func TestTheTeachersPortalLinksToCohortsOnlyForThoseWithARole(t *testing.T) {
	t.Parallel()
	s := newTeacher(t)
	const link = `href="/my-cohorts"`
	_, body := s.get("/teachers")
	expectNone(t, body, link)
	for _, q := range []string{
		`INSERT INTO organisations (name, logo_key) VALUES ('Rekaan', 'x')`,
		`INSERT INTO cohort_roles (learner_id, role, organisation_id) SELECT l.id, 'organisation_rep', o.id FROM learners l, organisations o`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	_, body = s.get("/teachers")
	expectAll(t, body, link)
}

// whileBlocked starts request while tx holds a lock it needs, and returns once the database says it is waiting, with a
// function that waits for its status.
func (s *site) whileBlocked(request func() *http.Response) func() int {
	s.t.Helper()
	status := make(chan int, 1)
	go func() { status <- request().StatusCode }()
	deadline := time.Now().Add(20 * time.Second)
	for s.number(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 0 {
		if time.Now().After(deadline) {
			s.t.Fatal("the request never waited for the lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
	return func() int { return <-status }
}

func TestSettingAPasswordAndANewLinkDoNotWaitForEachOther(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	f := s.cohortFixture()
	s.invite(f.a1, "Jurulatih", "t@example.com", "trainer", 0)
	token := resetToken(t, s.lastEmailLinkPath("t@example.com", "/reset-password"))
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	// What sending the link again does, in its order: the account, then its tokens.
	if _, err := tx.Exec(`SELECT 1 FROM learners WHERE email = 't@example.com' FOR UPDATE`); err != nil {
		t.Fatal(err)
	}
	c := s.second()
	status := s.whileBlocked(func() *http.Response { res, _ := c.resetPassword(token, password); return res })
	if _, err := tx.Exec(`SET LOCAL lock_timeout = '2s'`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`DELETE FROM one_time_tokens WHERE learner_id = $1`, s.accountID("t@example.com")); err != nil {
		t.Fatalf("the waiting request holds the token: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := status(); got != http.StatusBadRequest {
		t.Errorf("the replaced link answered %d, want 400", got)
	}
}

func TestSavingWhatAnotherAdminJustDeletedIsNotFound(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	f := s.cohortFixture()
	for _, c := range []struct {
		table, path string
		id          int64
		form        url.Values
	}{
		{"cohorts", "/admin/cohorts/", f.y, cohortForm("adam6m", "Nama baharu", "2027-03-01", "")},
		{"schools", "/admin/schools/", f.schoolTwo, schoolForm("Nama baharu", "kedah")},
	} {
		tx, err := s.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err := tx.Exec(`DELETE FROM `+c.table+` WHERE id = $1`, c.id); err != nil {
			t.Fatal(err)
		}
		status := s.whileBlocked(func() *http.Response { res, _ := s.post(c.path+id(c.id), c.form); return res })
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		if got := status(); got != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", c.table, got)
		}
	}
}

func TestNamesTheDatabaseCannotHoldAreRefused(t *testing.T) {
	t.Parallel()
	s := cohortSite(t)
	f := s.cohortFixture()
	for _, name := range []string{"a\x00b", "a\xffb"} {
		for path, form := range map[string]url.Values{
			"/admin/cohorts":                         cohortForm("adam6m", name, "2027-03-01", ""),
			"/admin/schools":                         schoolForm(name, "kedah"),
			"/admin/cohorts/" + id(f.a1) + "/people": inviteForm(name, "n@example.com", "trainer", 0),
		} {
			res, body := s.post(path, form)
			expectStatus(t, res, body, http.StatusUnprocessableEntity, "")
		}
	}
}
