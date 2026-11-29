package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The pages' look (SPEC.md 16.5, the pages' look): the server's own heading font and no logo
// at first; the owner's logo and font from the admin page's Look (or by hand
// in data/look), served at /look/logo and /look/heading and used by both
// pages; a picture given as the font (or the other way) refused; removed,
// the server's own again.
func TestLook(t *testing.T) {
	if len(lookDefaultFont) < 1000 || !bytes.HasPrefix(lookDefaultFont, []byte{0, 1, 0, 0}) {
		t.Fatalf("the server's own font: %d bytes", len(lookDefaultFont))
	}
	f := newAdminFixture(t)
	f.a.data = filepath.Join(f.dir, "data")
	f.login()
	old := siteLook
	siteLook = f.a.adminLook()
	defer func() { siteLook = old }()

	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		siteLook.serve(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	upload := func(field, name string, data []byte) (string, string) {
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		mw.WriteField("csrf", f.csrf)
		fw, _ := mw.CreateFormFile(field, name)
		fw.Write(data)
		mw.Close()
		return redirectMsg(f.do("POST", "/admin/look", "127.0.0.1:5000", &b, mw.FormDataContentType(), ""))
	}

	// at first: the server's own font, no logo
	if w := get("/look/heading"); w.Code != 200 || w.Header().Get("Content-Type") != "font/ttf" || !bytes.Equal(w.Body.Bytes(), lookDefaultFont) {
		t.Errorf("the own font: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	if w := get("/look/logo"); w.Code != 404 {
		t.Errorf("no logo: %d", w.Code)
	}
	if w := get("/look/other"); w.Code != 404 {
		t.Errorf("/look/other: %d", w.Code)
	}
	page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, `@font-face{font-family:"Netplay Display";src:url("/look/heading?v=np`) || strings.Contains(page, `src="/look/logo`) {
		t.Error("the admin page at first")
	}
	// dark by default, light with the header's button (kept in the browser)
	lobby0 := httptest.NewRecorder()
	writePage(lobby0, &library{dir: filepath.Join(f.dir, "roms"), cache: map[string]romInfo{}}, "", newRelay("k", nil))
	for name, pg := range map[string]string{"admin": page, "status": lobby0.Body.String()} {
		for _, want := range []string{":root{color-scheme:dark;", ":root[data-theme=light]{color-scheme:light;", `localStorage.getItem("np-theme")==="light"`, `class="plain small themebtn" hidden`, `localStorage.setItem("np-theme"`} {
			if !strings.Contains(pg, want) {
				t.Errorf("the %s page has no %s", name, want)
			}
		}
	}

	// a logo and a font
	var pic bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 8, 4))
	img.Set(1, 1, color.RGBA{200, 20, 28, 255})
	png.Encode(&pic, img)
	font := append([]byte{0, 1, 0, 0}, bytes.Repeat([]byte{7}, 60)...)
	if ok, msg := upload("logo", "x.ttf", font); ok != "" || !strings.Contains(msg, "a font, not a picture") {
		t.Errorf("a font as the logo: %q %q", ok, msg)
	}
	if ok, msg := upload("heading", "x.png", pic.Bytes()); ok != "" || !strings.Contains(msg, "a picture, not a font") {
		t.Errorf("a picture as the font: %q %q", ok, msg)
	}
	if ok, msg := upload("logo", "x.txt", []byte("just some words, not a picture")); ok != "" || msg == "" {
		t.Errorf("text as the logo: %q %q", ok, msg)
	}
	if ok, msg := upload("logo", "logo.png", pic.Bytes()); ok == "" {
		t.Fatalf("the logo: %q", msg)
	}
	if ok, msg := upload("heading", "mine.ttf", font); ok == "" {
		t.Fatalf("the font: %q", msg)
	}
	if _, err := os.Stat(filepath.Join(f.a.data, "look", "logo.png")); err != nil {
		t.Error("logo.png not in data/look")
	}
	if w := get("/look/logo"); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || !bytes.Equal(w.Body.Bytes(), pic.Bytes()) {
		t.Errorf("the logo served: %d", w.Code)
	}
	if w := get("/look/heading"); !bytes.Equal(w.Body.Bytes(), font) {
		t.Error("the owner's font is not served")
	}
	st := siteLook.state()
	if !st.OwnFont || !strings.HasPrefix(st.Logo, "/look/logo?v=") || !strings.HasPrefix(st.Font, "/look/heading?v=") || strings.Contains(st.Font, "v=np") {
		t.Errorf("the state: %+v", st)
	}
	page = f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, `<img src="`+st.Logo+`" alt="">`) || !strings.Contains(page, "Your font.") {
		t.Error("the admin page does not use them")
	}
	lobby := httptest.NewRecorder()
	writePage(lobby, &library{dir: filepath.Join(f.dir, "roms"), cache: map[string]romInfo{}}, "", newRelay("k", nil))
	if !strings.Contains(lobby.Body.String(), `<img src="`+st.Logo+`"`) || !strings.Contains(lobby.Body.String(), `src:url("`+st.Font+`")`) {
		t.Error("the status page does not use them")
	}

	// a WOFF2 in place of the TTF: one font file at a time
	if ok, _ := upload("heading", "mine.woff2", append([]byte("wOF2"), bytes.Repeat([]byte{1}, 40)...)); ok == "" {
		t.Error("a WOFF2")
	}
	files, _ := filepath.Glob(filepath.Join(f.a.data, "look", "heading.*"))
	if len(files) != 1 || filepath.Ext(files[0]) != ".woff2" || get("/look/heading").Header().Get("Content-Type") != "font/woff2" {
		t.Errorf("after a WOFF2: %v", files)
	}

	// removed: the server's own font again, no logo
	for _, what := range []string{"logo", "heading"} {
		if ok, msg := redirectMsg(f.form("/admin/look/remove", url.Values{"csrf": {f.csrf}, "what": {what}}, "")); ok == "" {
			t.Errorf("remove %s: %q", what, msg)
		}
	}
	if st := siteLook.state(); st.Logo != "" || st.OwnFont || !strings.Contains(st.Font, "v=np") {
		t.Errorf("after removing: %+v", st)
	}
	lobby = httptest.NewRecorder()
	writePage(lobby, &library{dir: filepath.Join(f.dir, "roms"), cache: map[string]romInfo{}}, "", newRelay("k", nil))
	if !strings.Contains(lobby.Body.String(), `class="mcat"`) || !strings.Contains(lobby.Body.String(), `href="/icon.png"`) {
		t.Error("the status page without a logo: the MiSTer cat in its colours, and as the tab's icon")
	}
	for _, name := range []string{"cat-line.png", "cat-fill.png", "cat-acc.png", "cat-icon.png"} { // (served to all)
		w := httptest.NewRecorder()
		serveMisterArt(name)(w, httptest.NewRequest("GET", "/"+name, nil))
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || w.Body.Len() < 150 {
			t.Errorf("%s: %d, %d bytes", name, w.Code, w.Body.Len())
		}
	}
}
