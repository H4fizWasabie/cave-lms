package app

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/text"
)

const (
	languageCookie   = "lang"
	languageLifetime = 365 * 24 * time.Hour
)

// chrome is what render fills in for layout.html on every page: the page's language, its own address,
// and which of the header's links are open to the reader.
type chrome struct {
	Lang     string
	Here     string // path and query of this page for the language switch to come back to, or "" for home
	CaveText bool   // the page is on the CaveText website's host: its own header and footer, in place of CAVELMS's
	Prefix   string // on the CaveText website, "/ms" for a Malay page, in front of the page's links
	Twin     string // on the CaveText website, this page's address in the other language
	CAVELMS  string // on the CaveText website, CAVELMS's address, for links to its pages; "" elsewhere
	Portal   bool   // the page is in the Teachers Portal: its own header and footer, in place of CAVELMS's
	Shell    bool   // the page is in the admin shell: an Admin's admin page, with the sidebar in place of the header and footer
	Lab      bool   // the Lab is open to the logged-in Learner, so the header, footer and home page link to it, and to Pricing for anyone else (ADR 0018)
	CaveHost bool   // CaveHost is open to the logged-in Learner, so the header, footer and home page link to it, and to Pricing for anyone else

	// PortalSide puts a Teachers Portal page in the redesigned layout: a sidebar in place of the header's section links (#665).
	// It is an Admin-only preview; the release ticket (#676) turns it on for everyone by changing the one condition in render.
	PortalSide bool
}

func (c *chrome) chromeField() *chrome { return c }

// LabHref and CaveHostHref are where the header, footer and home page send a reader who picks the Lab or CaveHost: its page
// when it is open to them, and Pricing, where it is sold, otherwise.
func (c chrome) LabHref() string {
	if c.Lab {
		return "/lab"
	}
	return "/pricing"
}

func (c chrome) CaveHostHref() string {
	if c.CaveHost {
		return "/cavehost"
	}
	return "/pricing"
}

// newChrome is the header data for a page in lang.
func (a *App) newChrome(r *http.Request, lang string) chrome {
	c := chrome{Lang: lang, Here: here(r)}
	if a.onCaveTextHost(r) {
		c.CaveText, c.Prefix, c.CAVELMS = true, a.sitePrefix(r), a.publicBaseURL
		uri := r.URL.Path
		if r.Method == http.MethodGet {
			uri = r.URL.RequestURI()
		}
		c.Twin = "/ms" + uri
		if lang == "ms" {
			c.Twin = "/" + strings.TrimPrefix(strings.TrimPrefix(uri, "/ms"), "/")
		}
	}
	return c
}

// here is where the language switch on a page comes back to. A page shown in answer to a form post
// sends it home instead, since its address may take only posts.
func here(r *http.Request) string {
	if r.Method != http.MethodGet {
		return ""
	}
	return r.URL.RequestURI()
}

// language is the request's one language: the logged-in Learner's saved one, else the language cookie,
// else the first of Malay or English the browser asks for, else Malay.
func (a *App) language(r *http.Request) (string, error) {
	if a.onCaveTextHost(r) {
		return caveTextLanguage(r), nil
	}
	l, err := a.currentLearner(r)
	if err != nil {
		return "", err
	}
	saved := ""
	if l != nil {
		saved = l.Lang
	}
	return requestLanguage(saved, r), nil
}

// caveTextLanguage is Malay under /ms/ on the CaveText website, as on its static pages, and else English: the host
// ignores the saved language and the language cookie (ADR 0028).
func caveTextLanguage(r *http.Request) string {
	if r.URL.Path == "/ms" || strings.HasPrefix(r.URL.Path, "/ms/") {
		return "ms"
	}
	return "en"
}

// sitePrefix is "/ms" on the CaveText website's Malay pages, which keep their links under it, else "".
func (a *App) sitePrefix(r *http.Request) string {
	if a.onCaveTextHost(r) && caveTextLanguage(r) == "ms" {
		return "/ms"
	}
	return ""
}

// requestLanguage is saved when it is a language Cave speaks, else the language cookie, else the browser's.
// The CaveText API passes the token's Learner's saved language; its requests carry no cookie.
func requestLanguage(saved string, r *http.Request) string {
	if text.Supported(saved) {
		return saved
	}
	if c, err := r.Cookie(languageCookie); err == nil && text.Supported(c.Value) {
		return c.Value
	}
	return text.FromAcceptLanguage(r.Header.Get("Accept-Language"))
}

// switchLanguage is the header's BM | EN form: it remembers the language in a cookie, saves it on the
// logged-in Learner's account, and goes back to the page the form was on.
func (a *App) switchLanguage(w http.ResponseWriter, r *http.Request) {
	lang := r.PostFormValue("lang")
	if !text.Supported(lang) {
		http.Error(w, "unknown language", http.StatusBadRequest)
		return
	}
	l, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if l != nil {
		if _, err := a.db.ExecContext(r.Context(), `UPDATE learners SET language = $1 WHERE id = $2`, lang, l.ID); err != nil {
			a.serverError(w, r, fmt.Errorf("save language: %w", err))
			return
		}
	}
	setLanguageCookie(w, lang)
	next := localPath(r.PostFormValue("next"))
	if next == "" {
		next = "/"
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func setLanguageCookie(w http.ResponseWriter, lang string) {
	http.SetCookie(w, &http.Cookie{
		Name:     languageCookie,
		Value:    lang,
		Path:     "/",
		MaxAge:   int(languageLifetime.Seconds()),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}
