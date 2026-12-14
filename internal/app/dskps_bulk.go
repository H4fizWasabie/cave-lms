package app

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/H4fizWasabie/cave-lms/internal/aiwriter"
	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// Bulk DSKP upload: the Admin sends many PDFs at once, the AI reads each one's cover for its subject, year and language,
// the Admin confirms or corrects them, and each confirmed one is then read for its standards in the background and left a
// draft, as a single upload is (readDSKP). Until it is confirmed an upload is only in memory, as the Admin's PDF always
// is: nothing of the file reaches the disk or the database, so a restart forgets what was not confirmed.
const (
	maxBulkFiles = 20        // PDFs in one upload: up to 20 x 30 MB are held in memory
	bulkKeep     = time.Hour // how long an upload waits for the Admin
	maxBulkName  = 100       // characters of a file's name that are shown
)

// Where an upload of a bulk upload stands.
const (
	bulkReading = "reading" // its cover is being read
	bulkReady   = "ready"   // its cover is read and the Admin has not confirmed it
	bulkFailed  = "failed"  // it was refused or its cover could not be read; Failure names why
)

type bulkItem struct {
	ID      int // from 1, in the order the files were sent
	Name    string
	PDF     []byte // until it is confirmed, or failed
	State   string
	Cover   aiwriter.Cover
	Failure string // the catalog key of why it failed
}

// bulkBatch is the PDFs of one bulk upload. Its items change under App.bulkMu.
type bulkBatch struct {
	made  time.Time
	items []*bulkItem
}

// uploadDSKPs takes many DSKP PDFs, refuses those that are no PDF or too large, and starts reading the covers of the
// others in the background. The Admin goes on to the page where the covers wait for them.
func (a *App) uploadDSKPs(w http.ResponseWriter, r *http.Request) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	fail := func(status int, key string, args ...any) {
		p := &dskpsPage{}
		p.Error = text.T(lang, key, args...)
		a.renderDSKPs(w, r, status, p)
	}
	if !a.writer.ReadsDSKP() {
		fail(http.StatusServiceUnavailable, "dskps.off")
		return
	}
	if status, key := parseDSKPForm(w, r, maxBulkFiles*maxDSKPBytes+1<<20); key != "" {
		fail(status, key)
		return
	}
	if r.MultipartForm == nil {
		fail(http.StatusUnprocessableEntity, "dskps.err.pdf")
		return
	}
	defer r.MultipartForm.RemoveAll()
	headers := r.MultipartForm.File["file"]
	switch {
	case len(headers) == 0:
		fail(http.StatusUnprocessableEntity, "dskps.err.pdf")
		return
	case len(headers) > maxBulkFiles:
		fail(http.StatusUnprocessableEntity, "dskps.bulk.err.many", maxBulkFiles)
		return
	}
	b := &bulkBatch{made: a.now()}
	var todo []*bulkItem
	for i, h := range headers {
		it := &bulkItem{ID: i + 1, Name: h.Filename}
		if utf8.RuneCountInString(it.Name) > maxBulkName {
			it.Name = string([]rune(it.Name)[:maxBulkName])
		}
		b.items = append(b.items, it)
		if h.Size > maxDSKPBytes {
			it.State, it.Failure = bulkFailed, "dskps.err.too-large"
			continue
		}
		f, err := h.Open()
		if err != nil {
			a.serverError(w, r, fmt.Errorf("open bulk DSKP: %w", err))
			return
		}
		it.PDF, err = io.ReadAll(f)
		f.Close()
		if err != nil {
			a.serverError(w, r, fmt.Errorf("read bulk DSKP: %w", err))
			return
		}
		if !bytes.HasPrefix(it.PDF, []byte("%PDF-")) {
			it.PDF, it.State, it.Failure = nil, bulkFailed, "dskps.err.pdf"
			continue
		}
		it.State = bulkReading
		todo = append(todo, it)
	}
	token, err := newToken()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.bulkMu.Lock()
	for k, old := range a.bulks { // forget the uploads nobody came back to
		if a.now().Sub(old.made) > bulkKeep {
			delete(a.bulks, k)
		}
	}
	if a.bulks == nil {
		a.bulks = map[string]*bulkBatch{}
	}
	a.bulks[token] = b
	a.bulkMu.Unlock()
	a.reading.Add(1)
	go a.readCovers(todo)
	http.Redirect(w, r, "/admin/dskps-bulk/"+token, http.StatusSeeOther)
}

// readCovers reads the cover of each item in turn, which readDSKP's background reads share the wait group for.
// ponytail: one at a time, so a batch of 20 takes as long as 20 covers; a few at once if that is too slow.
func (a *App) readCovers(todo []*bulkItem) {
	defer a.reading.Done()
	a.survive("DSKP cover reading", func() {
		for _, it := range todo {
			cover, err := aiwriter.ReadCover(a.readCtx, a.writer, aiwriter.CoverRequest{PDF: it.PDF})
			if err != nil && dskpFailure(err) == "unavailable" {
				a.logError(nil, fmt.Errorf("read DSKP cover %q: %w", it.Name, err))
			}
			a.bulkMu.Lock()
			if err != nil {
				it.PDF, it.State, it.Failure = nil, bulkFailed, coverFailure(err)
			} else {
				it.State, it.Cover = bulkReady, cover
			}
			a.bulkMu.Unlock()
		}
	})
}

// coverFailure is the catalog key of the reason a cover could not be read.
func coverFailure(err error) string {
	if errors.Is(err, aiwriter.ErrBadShape) {
		return "dskps.bulk.failure.cover"
	}
	return "dskps.failure." + dskpFailure(err)
}

// bulkRow is an upload of a bulk upload as its page shows it.
type bulkRow struct {
	ID                      int
	Name, Failure           string
	Reading                 bool
	Subject, Year, Language string
	Skip                    bool
}

type dskpsBulkPage struct {
	pageBase
	Token           string
	Years           []string
	Waiting, Failed []bulkRow // the ones to confirm or still being read, and the ones that failed
	Ready           bool      // at least one is ready to confirm
}

func (a *App) adminDSKPBulk(w http.ResponseWriter, r *http.Request) {
	a.renderBulk(w, r, http.StatusOK, r.PathValue("token"), nil, "")
}

// renderBulk shows the bulk upload token names, with the fields of posted, if any, in place of what the AI read; not
// found when it is gone.
func (a *App) renderBulk(w http.ResponseWriter, r *http.Request, status int, token string, posted url.Values, failure string) {
	p := &dskpsBulkPage{Token: token, Years: teacherYears}
	p.Error = failure
	a.bulkMu.Lock()
	b := a.bulks[token]
	if b != nil {
		for _, it := range b.items {
			row := bulkRow{ID: it.ID, Name: it.Name, Failure: it.Failure, Subject: it.Cover.Subject, Year: it.Cover.Year, Language: it.Cover.Language}
			id := strconv.Itoa(it.ID)
			if posted.Has("year-" + id) {
				row.Subject, row.Year, row.Language, row.Skip = posted.Get("subject-"+id), posted.Get("year-"+id), posted.Get("language-"+id), posted.Get("skip-"+id) != ""
			}
			switch it.State {
			case bulkFailed:
				p.Failed = append(p.Failed, row)
			case bulkReading:
				row.Reading = true
				p.Waiting = append(p.Waiting, row)
			default:
				p.Ready = true
				p.Waiting = append(p.Waiting, row)
			}
		}
	}
	a.bulkMu.Unlock()
	if b == nil {
		a.notFound(w, r)
		return
	}
	a.render(w, r, status, "admin_dskps_bulk", p)
}

// confirmDSKPs takes the subject, year and language the Admin confirmed or corrected for the ready uploads of the form,
// and starts reading each one's standards in the background, as a single upload does. An upload ticked "leave out" is
// forgotten. One that is not right keeps all of them waiting: nothing is started until every one is.
func (a *App) confirmDSKPs(w http.ResponseWriter, r *http.Request) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if err := r.ParseForm(); err != nil {
		a.serverError(w, r, err)
		return
	}
	token := r.PathValue("token")
	var confirmed []*bulkItem
	var uploads []dskpUpload
	var left []*bulkItem
	var failure string
	a.bulkMu.Lock()
	b := a.bulks[token]
	if b != nil {
		for _, it := range b.items {
			id := strconv.Itoa(it.ID)
			if it.State != bulkReady || !r.PostForm.Has("year-"+id) {
				continue // not on the page the Admin was shown
			}
			if r.PostForm.Get("skip-"+id) != "" {
				left = append(left, it)
				continue
			}
			u := dskpUpload{Year: r.PostForm.Get("year-" + id), Language: r.PostForm.Get("language-" + id)}
			var key string
			if u.Subject, key = checkDSKPFields(r.PostForm.Get("subject-"+id), u.Year, u.Language); key != "" {
				failure = it.Name + ": " + text.T(lang, key)
				break
			}
			u.PDF = it.PDF
			confirmed, uploads = append(confirmed, it), append(uploads, u)
		}
		if failure == "" { // claim them: a second confirmation finds nothing to start
			for _, it := range append(left, confirmed...) {
				it.PDF = nil
				b.items = removeBulkItem(b.items, it)
			}
			if len(b.items) == 0 {
				delete(a.bulks, token)
			}
		}
	}
	remaining := b != nil && len(b.items) > 0
	a.bulkMu.Unlock()
	switch {
	case b == nil:
		a.notFound(w, r)
		return
	case failure != "":
		a.renderBulk(w, r, http.StatusUnprocessableEntity, token, r.PostForm, failure)
		return
	}
	for _, u := range uploads {
		id, err := a.insertDSKP(r.Context(), u.Subject, u.Year, u.Language, 0)
		if err != nil {
			a.serverError(w, r, fmt.Errorf("save DSKP: %w", err))
			return
		}
		a.startReadingDSKP(id, u)
	}
	if remaining {
		http.Redirect(w, r, "/admin/dskps-bulk/"+token, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/admin/dskps", http.StatusSeeOther)
}

func removeBulkItem(items []*bulkItem, it *bulkItem) []*bulkItem {
	for i, other := range items {
		if other == it {
			return append(items[:i:i], items[i+1:]...)
		}
	}
	return items
}
