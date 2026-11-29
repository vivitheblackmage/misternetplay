package main

import (
	"bytes"
	"encoding/json"
	"image"
	_ "image/jpeg"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// magMsg: a form's answer: "ok" or "err", and its text
func magMsg(w *httptest.ResponseRecorder) (string, string) {
	ok, bad := redirectMsg(w)
	if bad != "" {
		return "err", bad
	}
	if ok != "" {
		return "ok", ok
	}
	return "", ""
}

// zeros: an endless reader of zeros (a large upload without the memory)
type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// The admin page's Magazines (SPEC.md 16.9): the upload read as it comes
// (past the forms' 64 MB), the page's token first or nothing; the section,
// title and issue, a mark drawn, changed and removed, the pages' pictures,
// how far each one is, try again only after an error, removed; a mark's text
// read by a stand-in Tesseract; Satellaview off.
func TestAdminMags(t *testing.T) {
	f := newAdminFixture(t)
	f.a.bsx.Mags = newMags(f.a.bsx.Dir)
	s := f.a.bsx.Mags
	f.login()
	upload := func(fields [][2]string, name string, data io.Reader) *httptest.ResponseRecorder {
		pr, pw := io.Pipe()
		mw := multipart.NewWriter(pw)
		go func() {
			for _, kv := range fields {
				mw.WriteField(kv[0], kv[1])
			}
			if name != "" {
				fw, err := mw.CreateFormFile("file", name)
				if err != nil { // (refused: the pipe is closed)
					pw.CloseWithError(err)
					return
				}
				io.Copy(fw, data)
			}
			for _, kv := range fields { // (a token after the file: not taken)
				if kv[0] == "after" {
					mw.WriteField("csrf", kv[1])
				}
			}
			mw.Close()
			pw.Close()
		}()
		q := httptest.NewRequest("POST", "/admin/magazines/upload", pr)
		q.Header.Set("Content-Type", mw.FormDataContentType())
		q.RemoteAddr = "127.0.0.1:5000"
		q.AddCookie(f.cookie)
		w := httptest.NewRecorder()
		f.h.ServeHTTP(w, q)
		pr.Close() // (a refused one: the writer stops)
		return w
	}
	cbz := testZip(t, map[string][]byte{"p1.png": testSmallPage(1), "p2.png": testSmallPage(2)})
	for _, c := range []struct {
		why    string
		fields [][2]string
	}{{"no token", nil}, {"the token after the file", [][2]string{{"after", f.csrf}}}, {"a wrong token", [][2]string{{"csrf", "nope"}}}} {
		if w := upload(c.fields, "A.cbz", bytes.NewReader(cbz)); w.Code != http.StatusForbidden || len(s.all()) != 0 {
			t.Errorf("%s: %d, %d magazines", c.why, w.Code, len(s.all()))
		}
	}
	if ok, msg := magMsg(upload([][2]string{{"csrf", f.csrf}}, "", nil)); ok != "err" || !strings.Contains(msg, "Pick") {
		t.Errorf("no file: %s %s", ok, msg)
	}
	w := upload([][2]string{{"csrf", f.csrf}}, "Test Mag 9 (Feb 1995).cbz", bytes.NewReader(cbz))
	if ok, msg := magMsg(w); ok != "ok" || !strings.Contains(msg, "Test Mag 9") || !strings.HasSuffix(w.Header().Get("Location"), "#magazines") {
		t.Fatalf("upload: %s %s", ok, msg)
	}
	id := s.all()[0].ID
	<-s.work
	s.make(id)
	// 70 MB: past the forms' 64 MB, to the disk as it comes
	w = upload([][2]string{{"csrf", f.csrf}}, "Big.cbz", io.LimitReader(zeros{}, 70<<20))
	big := s.all()[0]
	if ok, _ := magMsg(w); ok != "ok" || big.Title != "Big" {
		t.Fatalf("70 MB: %s", w.Header().Get("Location"))
	}
	if st, err := os.Stat(filepath.Join(s.dir, big.ID, "source")); err != nil || st.Size() != 70<<20 {
		t.Errorf("70 MB on the disk: %v", err)
	}
	<-s.work
	s.make(big.ID) // (not a magazine: its error)
	// the section
	page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	for _, want := range []string{`<section id="magazines">`, "Test Mag 9", "Feb 1995", "On the shelf", "Not a magazine", `id="magdata"`, `"id":"` + id + `"`, `"pages":2`, "Try again"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %q", want)
		}
	}
	form := func(path string, v url.Values) (string, string) {
		v.Set("csrf", f.csrf)
		return magMsg(f.form(path, v, ""))
	}
	if ok, _ := form("/admin/magazines/save", url.Values{"id": {id}, "title": {"Renamed"}, "issue": {"Mar 1995"}}); ok != "ok" {
		t.Error("save")
	}
	if m, _ := s.get(id); m.Title != "Renamed" || m.Issue != "Mar 1995" {
		t.Errorf("saved: %q %q", m.Title, m.Issue)
	}
	if ok, _ := form("/admin/magazines/save", url.Values{"id": {id}, "title": {strings.Repeat("x", 29)}}); ok != "err" {
		t.Error("a title of 29 characters")
	}
	// marks
	mark := url.Values{"id": {id}, "page": {"2"}, "x": {"0.1"}, "y": {"0.2"}, "w": {"0.5"}, "h": {"0.3"}, "title": {"Review"}, "text": {"Line one\r\nLine two"}}
	if ok, msg := form("/admin/magazines/mark", mark); ok != "ok" || !strings.Contains(msg, "page 2") {
		t.Errorf("a mark: %s %s", ok, msg)
	}
	m, _ := s.get(id)
	if len(m.Marks) != 1 || m.Marks[0].Text != "Line one\nLine two" || m.Marks[0].W != 0.5 {
		t.Fatalf("the mark: %+v", m.Marks)
	}
	mk := m.Marks[0].ID
	if ok, _ := form("/admin/magazines/mark", url.Values{"id": {id}, "page": {"2"}, "title": {"No region"}}); ok != "err" {
		t.Error("a mark without its region")
	}
	if ok, _ := form("/admin/magazines/mark", url.Values{"id": {id}, "mark": {mk}, "page": {"2"}, "x": {"0"}, "y": {"0"}, "w": {"1"}, "h": {"1"}, "title": {"Review 2"}}); ok != "ok" {
		t.Error("a mark changed")
	}
	if m, _ := s.get(id); len(m.Marks) != 1 || m.Marks[0].Title != "Review 2" || m.Marks[0].ID != mk {
		t.Errorf("changed: %+v", m.Marks)
	}
	// the pages' pictures (kept once made)
	pic := func(q string) (int, image.Image) {
		w := f.do("GET", "/admin/magazines/page?"+q, "127.0.0.1:5000", nil, "", "")
		img, _, err := image.Decode(w.Body)
		if w.Code == 200 && err != nil {
			t.Errorf("%s: %v", q, err)
		}
		return w.Code, img
	}
	if c, img := pic("id=" + id + "&p=1&v=scan"); c != 200 || img.Bounds().Dx() == 0 {
		t.Errorf("the scan: %d", c)
	}
	if c, img := pic("id=" + id + "&p=2&v=snes"); c != 200 || img.Bounds().Dx() != scanReadW {
		t.Errorf("the reading level: %d", c)
	}
	if c, _ := pic("id=" + id + "&p=1&v=over"); c != 200 {
		t.Errorf("the overview: %d", c)
	}
	for _, q := range []string{"id=" + id + "&p=3&v=scan", "id=" + id + "&p=1&v=x", "id=nope&p=1&v=scan", "id=" + big.ID + "&p=1&v=snes"} {
		if c, _ := pic(q); c != 404 {
			t.Errorf("%s: %d", q, c)
		}
	}
	if ents, _ := os.ReadDir(filepath.Join(s.dir, id, "web")); len(ents) != 3 {
		t.Errorf("%d pictures kept", len(ents))
	}
	// how far
	var st struct {
		Busy bool
		Mags []struct {
			ID, State   string
			Done, Error bool
		}
	}
	json.NewDecoder(f.do("GET", "/admin/magazines/status", "127.0.0.1:5000", nil, "", "").Body).Decode(&st)
	if st.Busy || len(st.Mags) != 2 || !st.Mags[0].Error || st.Mags[1].State != "On the shelf" || !st.Mags[1].Done {
		t.Errorf("status: %+v", st)
	}
	// try again: only after an error
	if ok, _ := form("/admin/magazines/retry", url.Values{"id": {id}}); ok != "err" {
		t.Error("a retry without an error")
	}
	if ok, _ := form("/admin/magazines/retry", url.Values{"id": {big.ID}}); ok != "ok" || <-s.work != big.ID {
		t.Error("a retry after an error")
	}
	// the text read by a stand-in Tesseract
	if _, err := exec.LookPath("sh"); err == nil {
		bin := t.TempDir()
		os.WriteFile(filepath.Join(bin, "tesseract"), []byte(`#!/bin/sh
if [ "$1" = "--list-langs" ]; then printf 'List of available languages in "/x/" (3):\neng\nosd\nswe\n'; exit 0; fi
[ -s "$1" ] && [ "$2" = stdout ] && [ "$3" = -l ] || exit 2
printf 'Super Metroid is a great exam-\nple of the  genre.\n\nTen out\nof ten.\n\f'
`), 0o755)
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		ocrLangCache.at = time.Time{}
		defer func() { ocrLangCache.at = time.Time{} }()
		page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
		if !strings.Contains(page, `id="magocr"`) || !strings.Contains(page, "<option>swe</option>") || strings.Contains(page, "<option>osd</option>") {
			t.Error("the page's Read the text, with eng and swe")
		}
		if ok, msg := form("/admin/magazines/ocr", url.Values{"id": {id}, "mark": {mk}, "lang": {"swe"}}); ok != "ok" || !strings.Contains(msg, "Read 63 characters") {
			t.Errorf("ocr: %s %s", ok, msg)
		}
		if m, _ := s.get(id); m.Marks[0].Text != "Super Metroid is a great example of the genre.\n\nTen out of ten." {
			t.Errorf("the text read: %q", m.Marks[0].Text)
		}
		if ok, _ := form("/admin/magazines/ocr", url.Values{"id": {id}, "mark": {mk}, "lang": {"deu"}}); ok != "err" {
			t.Error("a language Tesseract does not have")
		}
	}
	if ok, _ := form("/admin/magazines/unmark", url.Values{"id": {id}, "mark": {mk}}); ok != "ok" {
		t.Error("unmark")
	}
	if m, _ := s.get(id); len(m.Marks) != 0 {
		t.Error("the mark is still there")
	}
	if ok, _ := form("/admin/magazines/remove", url.Values{"id": {id}}); ok != "ok" || fileExists(filepath.Join(s.dir, id)) || len(s.all()) != 1 {
		t.Error("removed")
	}
	f.a.feat.BSX = false
	if ok, msg := form("/admin/magazines/remove", url.Values{"id": {big.ID}}); ok != "err" || !strings.Contains(msg, "Satellaview is off") || len(s.all()) != 1 {
		t.Errorf("Satellaview off: %s %s", ok, msg)
	}
}

// A mark's text from Tesseract's: lines joined into paragraphs, a word broken
// with "-" whole again (not one before a capital), spaces single; the region
// scaled to about 300 DPI.
func TestOCRText(t *testing.T) {
	for in, want := range map[string]string{
		"A great exam-\nple.\n\n\nSecond  para-\ngraph here.\f": "A great example.\n\nSecond paragraph here.",
		"Super-\nNintendo\nline":                                "Super- Nintendo line",
		"  \n\f\n":                                              "",
		"one\r\ntwo\rthree":                                     "one two three",
	} {
		if got := ocrClean(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	src := image.NewRGBA(image.Rect(0, 0, 1000, 1400))
	r, err := ocrRegion(src, &magMark{X: 0.1, Y: 0.5, W: 0.5, H: 0.25})
	if err != nil || r.Bounds().Dx() != 1500 || r.Bounds().Dy() != 1050 {
		t.Errorf("the region: %v %v", r.Bounds(), err)
	}
	if _, err := ocrRegion(src, &magMark{X: 0.5, Y: 0.5, W: 0.001, H: 0.5}); err == nil {
		t.Error("a region too small")
	}
}
