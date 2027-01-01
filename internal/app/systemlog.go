package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// systemLogDays is how long a System log line is kept.
const systemLogDays = 30

// systemLogPage is how many lines /admin/log shows at a time.
const systemLogPage = 100

// serverError records err in the System log against the request that failed, then answers 500 with the
// error page. It renders without render, which may be what failed: a Learner lookup that failed counts as
// a Visitor, and a page that cannot be drawn falls back to plain text. A request the visitor walked away from
// (their browser closed the connection) is no error of the site's, so it is neither logged nor answered.
func (a *App) serverError(w http.ResponseWriter, r *http.Request, err error) {
	if walkedAway(r, err) {
		return
	}
	a.logError(r, err)
	if a.onPagesHost(r) {
		a.pagesMessage(w, r, http.StatusInternalServerError, "error.title", "error")
		return
	}
	l, lookupErr := a.currentLearner(r)
	saved := ""
	if lookupErr != nil {
		l = nil
	} else if l != nil {
		saved = l.Lang
	}
	lang := requestLanguage(saved, r)
	if a.onCaveTextHost(r) {
		lang = caveTextLanguage(r)
	}
	c := a.newChrome(r, lang)
	p := &page{chrome: c, Learner: l, Title: text.T(lang, "error.title"), Message: text.T(lang, "error"), Retry: retryPath(r), OfferHome: true}
	var buf bytes.Buffer
	if err := a.pages["message"].ExecuteTemplate(&buf, "layout", p); err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	_, _ = buf.WriteTo(w)
}

// retryPath is where the error page's Try again goes: the same address for a GET, the page a POST's form was on when
// that is on this site, else "" (no link; Go to the home page stays).
func retryPath(r *http.Request) string {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return r.URL.RequestURI()
	}
	u, err := url.Parse(r.Referer())
	if err != nil || u.Host != r.Host {
		return ""
	}
	return localPath(u.RequestURI())
}

// notFound answers 404 with the not-found page in the request's language.
func (a *App) notFound(w http.ResponseWriter, r *http.Request) {
	if a.onPagesHost(r) {
		a.pagesMessage(w, r, http.StatusNotFound, "notfound.title", "notfound")
		return
	}
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusNotFound, "message", page{Title: text.T(lang, "notfound.title"), Message: text.T(lang, "notfound")})
}

// walkedAway reports whether err is only r being cancelled because the browser closed the connection.
func walkedAway(r *http.Request, err error) bool {
	return r != nil && errors.Is(err, context.Canceled) && r.Context().Err() != nil
}

// logError records an error in the System log. r gives the method and path, never the query string,
// so tokens in links stay out of the log; it is nil for an error outside a request. A request the
// visitor walked away from is not logged.
func (a *App) logError(r *http.Request, err error) {
	if walkedAway(r, err) {
		return
	}
	method, path := "", ""
	if r != nil {
		method, path = r.Method, r.URL.Path
	}
	a.writeLog("error", err.Error(), method, path)
}

// pupilInPath is the part of a path that names a pupil: any segment after /pupils/ with a digit in it.
var pupilInPath = regexp.MustCompile(`/pupils/[^/]*[0-9][^/]*`)

// logInfo records a line about the site's own running, such as a start-up.
func (a *App) logInfo(format string, args ...any) {
	a.writeLog("info", fmt.Sprintf(format, args...), "", "")
}

// writeLog prints the line for journald, then stores it. The request may already be over, so the
// insert gets its own deadline; when the database is down the line survives in journald alone.
func (a *App) writeLog(level, message, method, path string) {
	// Neither the System log nor journald holds which pupil a request was for: erasing one leaves nothing behind.
	path = pupilInPath.ReplaceAllString(path, "/pupils/{pupil}")
	if method != "" {
		log.Printf("%s %s: %s", method, path, message)
	} else {
		log.Print(message)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := a.db.ExecContext(ctx, `INSERT INTO system_log (level, message, method, path) VALUES ($1, $2, $3, $4)`,
		level, message, method, path); err != nil {
		log.Printf("store System log line: %v", err)
	}
}

// pruneSystemLog deletes lines older than systemLogDays.
func (a *App) pruneSystemLog(ctx context.Context) error {
	_, err := a.db.ExecContext(ctx, `DELETE FROM system_log WHERE at < now() - make_interval(days => $1)`, systemLogDays)
	return err
}

// dailyPrune prunes the System log, expired sessions, expired Ebook download links and lapsed Learners' Datasets, and sends the renewal reminders now due, logging any failure.
func (a *App) dailyPrune(ctx context.Context) {
	if err := a.pruneSystemLog(ctx); err != nil {
		a.logError(nil, fmt.Errorf("prune System log: %w", err))
	}
	if _, err := a.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= now()`); err != nil {
		a.logError(nil, fmt.Errorf("prune sessions: %w", err))
	}
	if _, err := a.db.ExecContext(ctx, `DELETE FROM ebook_download_links WHERE expires_at <= now()`); err != nil {
		a.logError(nil, fmt.Errorf("prune Ebook download links: %w", err))
	}
	if n := a.dropDeletedFiles(ctx, nil); n > 0 {
		a.logInfo("Daily prune deleted %d stored files", n)
	}
	if err := a.sendRenewalReminders(ctx); err != nil {
		a.logError(nil, fmt.Errorf("send renewal reminders: %w", err))
	}
	a.deleteLapsedCaveHost(ctx)
	n, err := a.pruneDatasets(ctx)
	if err != nil {
		a.logError(nil, fmt.Errorf("prune Parts: %w", err))
		return
	}
	a.logInfo("Daily prune deleted %d Parts", n)
}

// pruneDaily runs dailyPrune and checkBCLToken once a day until done is closed.
func (a *App) pruneDaily(done <-chan struct{}) {
	tick := time.NewTicker(24 * time.Hour)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return
		case <-tick.C:
			a.survive("Daily prune", func() { a.dailyPrune(context.Background()) })
			a.survive("BCL token check", func() { a.checkBCLToken(context.Background()) })
		}
	}
}

// survive runs one turn of a background loop and logs a panic instead of letting it end the server: net/http recovers
// requests, but nothing recovers these goroutines.
func (a *App) survive(job string, run func()) {
	defer func() {
		if p := recover(); p != nil { // ponytail: no stack trace; add debug.Stack() if a logged panic cannot be traced
			a.logError(nil, fmt.Errorf("%s panicked: %v", job, p))
		}
	}()
	run()
}

// Started records a start-up, which marks each deploy, when the server begins listening on addr.
func (a *App) Started(addr string) {
	a.logInfo("Cave LMS started, listening on %s", addr)
}

// requireOwner guards an Owner page. Everyone else, other Admins included, gets the same 404 as an unknown
// address, so the page's existence is not revealed.
func (a *App) requireOwner(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		learner, err := a.currentLearner(r)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		if learner == nil || !learner.IsOwner {
			a.notFound(w, r)
			return
		}
		h(w, r)
	}
}

type systemLogLine struct {
	At      string
	Level   string
	Message string
	Method  string
	Path    string
}

type systemLogView struct {
	pageBase
	Lines      []systemLogLine
	ErrorsOnly bool
	Page       int
	Newer      int // the page before, or 0 on the first
	Older      int // the page after, or 0 on the last
}

// systemLog lists the System log newest first, systemLogPage lines a page; ?level=error shows errors only.
func (a *App) systemLog(w http.ResponseWriter, r *http.Request) {
	v := &systemLogView{ErrorsOnly: r.URL.Query().Get("level") == "error", Page: 1}
	// 30 days rarely fill more than a few pages; the cap keeps the OFFSET from overflowing.
	if n, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && n > 1 && n <= 100000 {
		v.Page = n
	}
	levels := []string{"error", "info"}
	if v.ErrorsOnly {
		levels = levels[:1]
	}
	rows, err := a.db.QueryContext(r.Context(), `
		SELECT at, level, message, method, path FROM system_log WHERE level = ANY($1)
		ORDER BY at DESC, id DESC LIMIT $2 OFFSET $3`, levels, systemLogPage+1, (v.Page-1)*systemLogPage)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var l systemLogLine
		var at time.Time
		if err := rows.Scan(&at, &l.Level, &l.Message, &l.Method, &l.Path); err != nil {
			a.serverError(w, r, err)
			return
		}
		l.At = at.UTC().Format("2006-01-02 15:04:05 UTC")
		v.Lines = append(v.Lines, l)
	}
	if err := rows.Err(); err != nil {
		a.serverError(w, r, err)
		return
	}
	if len(v.Lines) > systemLogPage {
		v.Lines, v.Older = v.Lines[:systemLogPage], v.Page+1
	}
	v.Newer = v.Page - 1
	a.render(w, r, http.StatusOK, "admin_log", v)
}
