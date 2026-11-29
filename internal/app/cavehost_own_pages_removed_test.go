package app_test

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/config"
)

func TestTheCaveHostPageOffersNoPromptPasteUploadOrEarlierPagesAndTheirRoutesAreGone(t *testing.T) {
	t.Parallel()
	ada, _ := caveHostLearner(t, salesSheet(t))
	ada.linkSheet(sheetLink, "jualan-ada")
	ada.confirmSheet("jualan-ada", nil)

	for _, lang := range []string{"en", "ms"} {
		res, body := ada.getAsking("/cavehost/jualan-ada", lang)
		expectStatus(t, res, body, http.StatusOK, `data-copy="dep-url"`)
		for _, gone := range []string{`id="chatbot"`, `name="html"`, `type="file"`, `/page"`, "/restore", "enctype="} {
			if strings.Contains(body, gone) {
				t.Errorf("the CaveHost page (%s) still has %q: %s", lang, gone, body)
			}
		}
	}
	for _, path := range []string{"/cavehost/jualan-ada/page", "/cavehost/jualan-ada/pages/1/restore"} {
		if res, body := ada.post(path, url.Values{"html": {myPage}}); res.StatusCode != http.StatusNotFound && res.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("POST %s = %d, want 404 or 405: %s", path, res.StatusCode, body)
		}
	}
}

func TestStartUpDeletesEveryUploadedCaveHostPageFileAndKeepsTheOtherFilesAndTheTableGoes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	kept := []string{"cavehost-rows-keep", "cavehost-xlsx-keep", "lab-page-keep"}
	for _, name := range append([]string{"cavehost-page-one", "cavehost-page-two"}, kept...) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("<!doctype html>"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := newSite(t, func(c *config.Config) { c.StorageDir = dir })

	if files, _ := filepath.Glob(filepath.Join(dir, "cavehost-page-*")); len(files) != 0 {
		t.Errorf("start-up left uploaded CaveHost pages %v", files)
	}
	for _, name := range kept {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("start-up deleted %s: %v", name, err)
		}
	}
	var gone bool
	if err := s.db.QueryRow(`SELECT to_regclass('cavehost_pages') IS NULL`).Scan(&gone); err != nil || !gone {
		t.Errorf("the uploaded-pages table still exists (%v, %v)", gone, err)
	}
}
