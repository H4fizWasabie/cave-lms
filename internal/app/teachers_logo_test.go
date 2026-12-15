package app_test

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

const logoAddress = "/teachers/profile/logo"

// uploadLogo posts data as the logged-in account's School logo, whatever the file is called.
func (s *site) uploadLogo(filename string, data []byte) (*http.Response, string) {
	s.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("logo", filename)
	if err != nil {
		s.t.Fatal(err)
	}
	fw.Write(data)
	mw.Close()
	req, err := http.NewRequest(http.MethodPost, s.server.URL+logoAddress, &buf)
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return s.do(req)
}

// keptLogos lists the files the app holds for School logos, wherever it keeps files.
func (s *site) keptLogos() []string {
	s.t.Helper()
	files, err := filepath.Glob(filepath.Join(s.storageDir, "logo-*"))
	if err != nil {
		s.t.Fatal(err)
	}
	return files
}

// crest is a w x h JPEG, a School logo of another file type than photo's PNG.
func crest(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		for y := range h {
			img.Set(x, y, color.RGBA{200, uint8(x), uint8(y), 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// logoTeacher is the Admin's site with the redesigned portal open to every Teacher, and Ada, a Teacher in Selangor, on a site of her own.
func logoTeacher(t *testing.T) (admin, ada *site) {
	t.Helper()
	admin = rphAdmin(t)
	admin.application.OpenPreview()
	ada = newDSKPTeacher(admin)
	res, body := ada.post("/teachers/profile", url.Values{"subjects": {"Sains"}, "years": {"Y4"}, "state": {"selangor"}})
	expectRedirect(t, res, body, "/teachers")
	return admin, ada
}

func TestATeacherUploadsReplacesAndRemovesTheirSchoolLogoAndOnlyOneIsKept(t *testing.T) {
	t.Parallel()
	_, ada := logoTeacher(t)
	_, body := ada.get("/teachers/profile")
	expectAll(t, body, `action="`+logoAddress+`"`, `enctype="multipart/form-data"`, `name="logo"`, "School logo")
	expectNone(t, body, `src="`+logoAddress+`"`, logoAddress+"/delete")

	first := photo(t, 120, 80)
	res, body := ada.uploadLogo("logo.png", first)
	expectRedirect(t, res, body, "/teachers/profile")
	kept := ada.keptLogos()
	if len(kept) != 1 {
		t.Fatalf("%d School logos are kept after an upload, want 1", len(kept))
	}
	if got, _ := os.ReadFile(kept[0]); !bytes.Equal(got, first) { // as uploaded, not cropped or re-encoded
		t.Fatalf("the kept file is not the uploaded logo")
	}
	res, body = ada.get(logoAddress)
	expectStatus(t, res, body, http.StatusOK, "")
	if got := res.Header.Get("Content-Type"); got != "image/png" {
		t.Errorf("the logo is served as %q, want image/png", got)
	}
	// Caddy sets X-Content-Type-Options on every response (deploy/cave-lms.caddy); the app adding it too sent it twice.
	if got := res.Header.Values("X-Content-Type-Options"); len(got) != 0 {
		t.Errorf("the logo is served with X-Content-Type-Options %q of its own, which Caddy already sets", got)
	}
	if body != string(first) {
		t.Errorf("the logo is served as other bytes than were uploaded")
	}
	_, body = ada.get("/teachers/profile")
	expectAll(t, body, `src="`+logoAddress+`"`, logoAddress+"/delete")

	// A new one replaces it, and the old file goes.
	second := crest(t, 90, 90)
	res, body = ada.uploadLogo("crest.jpg", second)
	expectRedirect(t, res, body, "/teachers/profile")
	kept = ada.keptLogos()
	if len(kept) != 1 {
		t.Fatalf("%d School logos are kept after a replacement, want 1", len(kept))
	}
	if got, _ := os.ReadFile(kept[0]); !bytes.Equal(got, second) {
		t.Fatalf("the kept file is not the replacement")
	}
	res, body = ada.get(logoAddress)
	expectStatus(t, res, body, http.StatusOK, "")
	if got := res.Header.Get("Content-Type"); got != "image/jpeg" {
		t.Errorf("the replacement is served as %q, want image/jpeg", got)
	}

	// Removing it leaves none.
	res, body = ada.post(logoAddress+"/delete", nil)
	expectRedirect(t, res, body, "/teachers/profile")
	if got := len(ada.keptLogos()); got != 0 {
		t.Fatalf("%d School logos are kept after removing it, want none", got)
	}
	expectNotFound(t, ada, logoAddress)
	_, body = ada.get("/teachers/profile")
	expectNone(t, body, `src="`+logoAddress+`"`, logoAddress+"/delete")
	res, body = ada.post(logoAddress+"/delete", nil) // nothing to remove is not an error
	expectRedirect(t, res, body, "/teachers/profile")
}

func TestASchoolLogoIsValidatedByItsContentAndKeptSmallAndAnythingElseKeepsNothing(t *testing.T) {
	t.Parallel()
	_, ada := logoTeacher(t)
	big := append(photo(t, 40, 40), make([]byte, 3<<20)...) // a real PNG, padded past the cap
	for _, c := range []struct {
		name     string
		filename string
		data     []byte
		status   int
		want     string
	}{
		{"a PDF named like a picture", "logo.png", markedPDF("not a logo"), http.StatusUnprocessableEntity, "Upload a JPEG, PNG or WebP picture."},
		{"a text file", "logo.jpg", []byte("just words"), http.StatusUnprocessableEntity, "Upload a JPEG, PNG or WebP picture."},
		{"a picture's first bytes and nothing more", "logo.jpg", jpegFile, http.StatusUnprocessableEntity, "could not be read"},
		{"too large", "logo.png", big, http.StatusRequestEntityTooLarge, "limited to 2 MB"},
	} {
		res, body := ada.uploadLogo(c.filename, c.data)
		expectStatus(t, res, body, c.status, c.want)
		if got := len(ada.keptLogos()); got != 0 {
			t.Errorf("%s: %d School logos are kept, want none", c.name, got)
		}
	}
	// A refused upload leaves the logo there was.
	good := photo(t, 60, 60)
	res, body := ada.uploadLogo("logo.png", good)
	expectRedirect(t, res, body, "/teachers/profile")
	res, body = ada.uploadLogo("logo.png", markedPDF("not a logo"))
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Upload a JPEG, PNG or WebP picture.")
	kept := ada.keptLogos()
	if len(kept) != 1 {
		t.Fatalf("%d School logos are kept after a refused replacement, want the 1 there was", len(kept))
	}
	if got, _ := os.ReadFile(kept[0]); !bytes.Equal(got, good) {
		t.Errorf("a refused replacement changed the kept logo")
	}
	res, body = ada.post(logoAddress, nil) // no file at all
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Upload a JPEG, PNG or WebP picture.")
}

func TestOnlyTheOwnerGetsTheirSchoolLogoNotAnotherTeacherNotTheAdminNotAVisitor(t *testing.T) {
	t.Parallel()
	admin, ada := logoTeacher(t)
	res, body := ada.uploadLogo("logo.png", photo(t, 50, 50))
	expectRedirect(t, res, body, "/teachers/profile")

	bob := admin.second()
	bob.loginAsNewLearner("Bob", "bob@example.com", teachersPassword)
	expectNotFound(t, bob, logoAddress)
	expectNotFound(t, admin, logoAddress)
	res, body = admin.second().get(logoAddress) // a Visitor
	expectRedirect(t, res, body, "/login?next=%2Fteachers%2Fprofile%2Flogo")
	expectNone(t, body, "PNG")

	// Another Teacher's removal takes nothing of hers.
	res, _ = bob.post(logoAddress+"/delete", nil)
	if got := len(ada.keptLogos()); got != 1 {
		t.Fatalf("%d School logos are kept after another account removed theirs, want Ada's", got)
	}
}

func TestTheSchoolLogoIsAnAdminOnlyPreviewUntilTheRelease(t *testing.T) {
	t.Parallel()
	admin := rphAdmin(t)
	ada := newDSKPTeacher(admin) // the portal is not open to Teachers
	_, body := ada.get("/teachers/profile")
	expectNone(t, body, `name="logo"`, logoAddress)
	res, body := ada.uploadLogo("logo.png", photo(t, 50, 50))
	expectStatus(t, res, body, http.StatusNotFound, "")
	if got := len(ada.keptLogos()); got != 0 {
		t.Fatalf("%d School logos are kept from a Teacher before the release, want none", got)
	}
	_, body = admin.get("/teachers/profile") // the Admin has the section
	expectAll(t, body, `name="logo"`)
}

func TestTheSchoolLogoShowsInTheFolderAndDoesNotCountTowardsTheStorageAllowance(t *testing.T) {
	t.Parallel()
	admin, ada, planID, _ := labSetup(t)
	admin.application.OpenPreview()
	admin.assignPlan("ada@example.com", planID)
	res, body := ada.post("/teachers/profile", url.Values{"subjects": {"Sains"}, "years": {"Y4"}, "state": {"selangor"}})
	expectRedirect(t, res, body, "/teachers")
	_, body = ada.get(adaFolder)
	expectNone(t, body, `id="school-logo"`)

	res, body = ada.uploadLogo("logo.png", append(photo(t, 80, 80), make([]byte, 1<<20)...)) // a megabyte of PNG's trailing bytes
	expectRedirect(t, res, body, "/teachers/profile")
	_, body = ada.get(adaFolder)
	expectInOrder(t, body, `id="school-logo"`, "School logo", "not counted", `src="`+logoAddress+`"`)
	_, body = ada.getFolderAsking("ms")
	expectAll(t, body, "Logo sekolah", "Had storan")
	res, body = ada.get("/lab")
	expectStatus(t, res, body, http.StatusOK, "0 KB of 1 GB")

	// The Admin reading her Folder is not shown a picture: the address serves the Admin's own logo, never hers.
	_, body = admin.get(adaFolder)
	expectNone(t, body, `src="`+logoAddress+`"`)
}

func TestATeacherWhoseTrialAndProHaveEndedStillOwnsTheirSchoolLogo(t *testing.T) {
	t.Parallel()
	admin, ada := logoTeacher(t)
	res, body := ada.uploadLogo("logo.png", photo(t, 50, 50))
	expectRedirect(t, res, body, "/teachers/profile")
	admin.ageTrial(20)
	res, body = ada.get(logoAddress)
	expectStatus(t, res, body, http.StatusOK, "")
	_, body = ada.get(adaFolder)
	expectAll(t, body, `id="school-logo"`)
}

func TestTheSchoolLogoSectionIsInMalayAndEnglish(t *testing.T) {
	t.Parallel()
	_, ada := logoTeacher(t)
	_, body := ada.getAsking("/teachers/profile", "en")
	expectAll(t, body, "School logo", "Upload a logo", "prints at the top of every RPH")
	_, body = ada.getAsking("/teachers/profile", "ms")
	expectAll(t, body, "Logo sekolah", "Muat naik logo", "dicetak di bahagian atas setiap RPH")
	res, body := ada.uploadLogo("logo.png", markedPDF("x"))
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Upload a JPEG, PNG or WebP picture.")
	req := ada.newRequest(http.MethodPost, logoAddress, nil)
	req.Header.Set("Accept-Language", "ms")
	res, body = ada.do(req)
	expectStatus(t, res, body, http.StatusUnprocessableEntity, "Muat naik gambar JPEG, PNG atau WebP.")
}
