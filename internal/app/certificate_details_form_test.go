package app_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestADesignStoredWithOnlyANamePlacementStillLoadsAndPrintsTheNameInTimesBoldBlack(t *testing.T) {
	t.Parallel()
	d := designCertificate(t, 1)
	// The first Designs stored only {x, y, size, width} for the name, with no switch or style.
	if _, err := d.admin.db.Exec(`UPDATE certificate_designs SET placements = '{"name": {"x": 80, "y": 130, "size": 20, "width": 120}}' WHERE id = $1`, d.design); err != nil {
		t.Fatal(err)
	}
	expectText(t, d.pdf(), "ADA", "Times-Bold", 20, 80, 130, "0.000 0.000 0.000")
	expectNone(t, d.pdf(), "951206-08-5555")

	// A Design with a Certificate shows only the locked page, so the form is read on one without.
	unused := d.admin.addDesign(d.org, "Old", a4Artwork(t, 1), 105, 120, 24, 150)
	if _, err := d.admin.db.Exec(`UPDATE certificate_designs SET placements = '{"name": {"x": 80, "y": 130, "size": 20, "width": 120}}' WHERE id = $1`, unused); err != nil {
		t.Fatal(err)
	}
	_, body := d.admin.get("/admin/organisations/" + d.org + "/designs/" + unused + "/edit")
	expectAll(t, body, `name="name_on" value="1" checked`, `name="name_bold" value="1" checked`, `name="name_x" value="80"`, `name="name_width" value="120"`)
	expectNone(t, body, `name="ic_on" value="1" checked`)
}

func TestTheDesignFormHasEachDetailsSwitchAndStyleAndANewDesignHasOnlyTheNameOn(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAdmin()
	org := s.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	_, body := s.get("/admin/organisations/" + org + "/edit")
	for _, d := range []string{"name", "ic", "title", "dates", "logo", "badge", "number", "qr", "issued"} {
		expectAll(t, body, `name="`+d+`_on"`, `name="`+d+`_x"`, `name="`+d+`_y"`, `name="`+d+`_size"`)
		text := d != "logo" && d != "badge" && d != "qr"
		for _, field := range []string{"_width", "_font", "_bold", "_color"} {
			if has := strings.Contains(body, `name="`+d+field+`"`); has != text {
				t.Fatalf("the Add form has the %s%s field: %v, want %v", d, field, has, text)
			}
		}
	}
	expectAll(t, body, `name="date_language"`, `name="name_on" value="1" checked`, `name="name_bold" value="1" checked`)
	expectNone(t, body, `name="venue_on"`)
	for _, d := range []string{"ic", "title", "dates", "logo", "badge", "number", "qr", "issued"} {
		expectNone(t, body, `name="`+d+`_on" value="1" checked`)
	}
}

func TestADesignRefusesAnUnknownDetailAPlacementOffThePageAndABadColourWithTheReasonInMalayAndEnglish(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.loginAdmin()
	org := s.addOrganisation("GIATMARA", pngOfSize(t, 11, 13))
	for _, c := range []struct {
		name   string
		fields map[string]string
		want   map[string]string
	}{
		{"unknown detail", map[string]string{"venue_on": "1", "venue_x": "50"}, map[string]string{"en": "cannot place a detail called", "ms": "tidak boleh meletakkan butiran bernama"}},
		{"too far across", map[string]string{"qr_on": "1", "qr_x": "211"}, map[string]string{"en": "within the A4 page", "ms": "dalam halaman A4"}},
		{"above the page", map[string]string{"ic_on": "1", "ic_y": "-1"}, map[string]string{"en": "within the A4 page", "ms": "dalam halaman A4"}},
		{"too far down while off", map[string]string{"title_y": "298"}, map[string]string{"en": "within the A4 page", "ms": "dalam halaman A4"}},
		{"colour name", map[string]string{"ic_on": "1", "ic_color": "red"}, map[string]string{"en": "Give the colour of IC as #rrggbb", "ms": "Berikan warna No. KP sebagai #rrggbb"}},
		{"short colour", map[string]string{"title_color": "#fff"}, map[string]string{"en": "#rrggbb", "ms": "#rrggbb"}},
		{"unknown font", map[string]string{"dates_font": "comic"}, map[string]string{"en": "Choose serif or sans-serif", "ms": "Pilih serif atau sans-serif"}},
		{"unknown date language", map[string]string{"date_language": "fr"}, map[string]string{"en": "Choose Malay or English", "ms": "Pilih Bahasa Melayu atau Bahasa Inggeris"}},
	} {
		for lang, want := range c.want {
			s.switchLanguage(lang, "/")
			fields := map[string]string{"name": c.name, "name_on": "1"}
			for k, v := range c.fields {
				fields[k] = v
			}
			res, body := s.saveDesign("/admin/organisations/"+org+"/designs", fields, a4Artwork(t, 1))
			expectStatus(t, res, body, http.StatusUnprocessableEntity, want)
		}
	}
	s.switchLanguage("en", "/")
	_, body := s.get("/admin/organisations/" + org + "/edit")
	expectAll(t, body, "No Designs yet.")
}
