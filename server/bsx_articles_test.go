package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testPicture(t *testing.T) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 320, 180))
	for y := 0; y < 180; y++ {
		for x := 0; x < 320; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 128, 255})
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

// Articles: added, changed, pictures added, captioned, moved and removed;
// the list per category, newest first; the viewer gets the first picture
// above the text and all as slides; a slideshow gets only slides; the older
// single picture is taken over; ids that are paths are refused.
func TestArticles(t *testing.T) {
	dir := t.TempDir()
	a := newArticles(dir)
	clock := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	a.now = func() time.Time { clock = clock.Add(time.Minute); return clock }
	pic := testPicture(t)
	if _, err := a.put(articleInput{Text: "text"}); err == nil {
		t.Error("no title accepted")
	}
	if _, err := a.put(articleInput{Title: "T", Category: "a:b"}); err == nil {
		t.Error("a colon in the category accepted")
	}
	if _, err := a.put(articleInput{Title: "T", New: [][]byte{[]byte("not a picture")}}); err == nil {
		t.Error("a broken picture accepted")
	}
	if _, err := a.put(articleInput{Title: "T", Seconds: 99}); err == nil {
		t.Error("99 seconds accepted")
	}
	one, err := a.put(articleInput{Title: "First  article", Text: "Hello\r\nworld.", Category: "News",
		New: [][]byte{pic, pic}, NewCaptions: []string{"Cap one", "Cap two"}})
	if err != nil {
		t.Fatal(err)
	}
	two, _ := a.put(articleInput{Title: "Second", Text: "Two.", Category: "Other", Show: "slides", Seconds: 4, Transition: transCut, New: [][]byte{pic}})
	if one.Title != "First article" || one.Text != "Hello\nworld." || len(one.Pictures) != 2 || one.Pictures[1].Caption != "Cap two" {
		t.Errorf("%+v", one)
	}
	if !picValid(a.picture(one.Pictures[0].ID, "a")) || !picValid(a.picture(one.Pictures[0].ID, "s")) || a.picture("../x", "a") != nil || a.picture(one.Pictures[0].ID, "x") != nil {
		t.Error("picture files")
	}
	l := a.listing("")
	if len(l) != 2 || l[0].Name != "Second" || l[1].Name != "First article" {
		t.Fatalf("listing %+v", l)
	}
	v1, v2 := l[1].View, l[0].View
	if v1.Lead == nil || len(v1.Slides) != 2 || v1.Slideshow || string(v1.Slides[1][16:23]) != "Cap two" || v1.Slides[1][9] != 1 || v1.Slides[1][10] != 2 {
		t.Errorf("article view: lead %v slides %d", v1.Lead != nil, len(v1.Slides))
	}
	if v2.Lead != nil || len(v2.Slides) != 1 || !v2.Slideshow || v2.Seconds != 4 || v2.Transition != transCut {
		t.Errorf("slideshow view %+v", v2)
	}
	if !strings.HasPrefix(v1.Head, "News 2026-11-22") || l[1].Text != "Hello world." {
		t.Errorf("head %q text %q", v1.Head, l[1].Text)
	}
	if l := a.listing("news"); len(l) != 1 || l[0].Name != "First article" {
		t.Errorf("category %+v", l)
	}
	if c := a.categories(); len(c) != 2 || c[0] != "News" {
		t.Errorf("categories %v", c)
	}
	// changed: the second picture first with a new caption, the first removed,
	// one more added; the key changes
	p0, p1 := one.Pictures[0].ID, one.Pictures[1].ID
	key := v1.Key
	if _, err := a.put(articleInput{ID: one.ID, Title: "First", Text: "Changed.", Category: "News",
		Captions: map[string]string{p1: "New cap"}, Drop: map[string]bool{p0: true}, New: [][]byte{pic}}); err != nil {
		t.Fatal(err)
	}
	b := newArticles(dir)
	x := b.all()
	var got article
	for _, y := range x {
		if y.ID == one.ID {
			got = y
		}
	}
	if len(got.Pictures) != 2 || got.Pictures[0].ID != p1 || got.Pictures[0].Caption != "New cap" || got.Text != "Changed." {
		t.Errorf("after the change %+v", got)
	}
	if _, err := os.Stat(b.picPath(p0, "s")); err == nil {
		t.Error("the removed picture is still there")
	}
	if b.view(got).Key == key {
		t.Error("the key did not change")
	}
	// moved: the new picture to place 1
	if _, err := b.put(articleInput{ID: one.ID, Title: "First", Order: map[string]int{got.Pictures[1].ID: 1}}); err != nil {
		t.Fatal(err)
	}
	if y := b.all(); y[1].Pictures[0].ID != got.Pictures[1].ID {
		t.Errorf("order %+v", y[1].Pictures)
	}
	if !b.remove(two.ID) || b.remove(two.ID) || len(b.all()) != 1 {
		t.Error("remove")
	}
	if _, err := b.put(articleInput{ID: "gone", Title: "T"}); err == nil {
		t.Error("an unknown id accepted")
	}
	// the older single picture (one palette, <id>.bin) is taken over
	old, _ := snesThumb(pic)
	os.WriteFile(filepath.Join(dir, "articles", "00000000000000aa.bin"), old, 0o644)
	os.WriteFile(filepath.Join(dir, "articles", "articles.json"), []byte(`[{"id":"00000000000000aa","title":"Old","text":"x","when":"2026-11-22T13:00:00Z","picture":true}]`), 0o644)
	c := newArticles(dir)
	if y := c.all(); len(y) != 1 || len(y[0].Pictures) != 1 || y[0].Picture || !picValid(c.picture("00000000000000aa", "a")) {
		t.Errorf("older picture %+v", y)
	}
	// in the town: the list kinds
	if !validList("articles") || !validList("articles:News") || validList("articles:") || validList("articles:a:b") {
		t.Error("validList")
	}
	d := townDoc{Source: "town", Buildings: []townBuilding{{Building: 1, Name: "Paper", List: "articles"}}}
	cfg := bsxConfig{Articles: c, Fast: newFastStore()}
	town := d.expand(cfg.fill())
	if f := town.Folders[0].Files; len(f) != 1 || f[0].Name != "Old" || f[0].Dest != 1 || f[0].Size != 0x8000 {
		t.Errorf("town %+v", f)
	}
	if len(cfg.Fast.files()) != 2 {
		t.Errorf("fast channels %d", len(cfg.Fast.files()))
	}
	// a category as a magazine, and the daily paper
	c.put(articleInput{Title: "Second", Text: "Two.", Category: "Old"})
	if m := c.magazine("old", time.Now()); len(m) != 1 || m[0].Name != "Old" || m[0].View == nil || len(m[0].View.Pages) != 0 && len(m[0].View.Pages) != 2 {
		t.Errorf("magazine %+v", m)
	}
	cfg.Scores = nil
	if dp := cfg.dailyPaper(cfg.fill(), time.Date(2026, 11, 22, 18, 0, 0, 0, time.UTC)); len(dp) != 1 || !strings.HasPrefix(dp[0].Name, "Daily paper 2026-11-22") ||
		dp[0].View == nil || len(dp[0].View.Pages) < 2 || dp[0].View.Pages[0].Title != "On the server today" {
		t.Errorf("daily %+v", dp)
	}
	if !validList("daily") || !validList("magazine:Old") || validList("magazine:") {
		t.Error("validList magazine")
	}
}

// The admin page: an article is saved with its picture (a multipart form),
// listed with the text as the MiSTer wraps it, its picture served as the SNES
// shows it (only when logged in), and removed.
func TestAdminArticles(t *testing.T) {
	fx := newAdminFixture(t)
	fx.a.bsx.Articles = newArticles(fx.a.bsx.Dir)
	if w := fx.do("GET", "/admin/articles/picture?id=0000000000000000", "127.0.0.1:5000", nil, "", ""); w.Code == http.StatusOK && w.Header().Get("Content-Type") == "image/png" {
		t.Error("a picture without logging in")
	}
	fx.login()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("csrf", fx.csrf)
	mw.WriteField("title", "Lindholm Rampage dev log")
	mw.WriteField("category", "Dev")
	mw.WriteField("text", "Today the meatballs got physics.")
	mw.WriteField("captions", "Shot one\nShot two")
	mw.WriteField("show", "slides")
	mw.WriteField("seconds", "8")
	mw.WriteField("transition", "1")
	for i := 0; i < 2; i++ {
		fw, _ := mw.CreateFormFile("pictures", "shot.png")
		fw.Write(testPicture(t))
	}
	mw.Close()
	w := fx.do("POST", "/admin/articles/save", "127.0.0.1:5000", &body, mw.FormDataContentType(), "http://example.com")
	if ok, msg := redirectMsg(w); ok == "" {
		t.Fatalf("save: %q", msg)
	}
	it := fx.a.bsx.Articles.all()
	if len(it) != 1 || len(it[0].Pictures) != 2 || it[0].Pictures[1].Caption != "Shot two" || it[0].Category != "Dev" ||
		it[0].Show != "slides" || it[0].Seconds != 8 || it[0].Transition != transMosaic {
		t.Fatalf("%+v", it)
	}
	page := fx.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, `id="articles"`) || !strings.Contains(page, "Today the meatballs got") || !strings.Contains(page, "Articles: Dev") ||
		!strings.Contains(page, "/admin/articles/picture?id="+it[0].Pictures[0].ID+"&amp;size=s") {
		t.Error("the page does not show the article")
	}
	w = fx.do("GET", "/admin/articles/picture?id="+it[0].Pictures[0].ID+"&size=s", "127.0.0.1:5000", nil, "", "")
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/png" {
		t.Errorf("picture: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	if ok, _ := redirectMsg(fx.form("/admin/articles/remove", url.Values{"csrf": {fx.csrf}, "id": {it[0].ID}}, "")); ok == "" || len(fx.a.bsx.Articles.all()) != 0 {
		t.Error("remove")
	}
}
