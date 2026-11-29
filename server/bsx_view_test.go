package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The text viewer's file: two parts (code and text at 0, header and vectors at
// $7FB0), the size a whole 32 KiB bank (Error 21 in the BIOS when it was the
// sum of the parts), the BS-X header the BIOS checks, the text as lines.
func TestViewerFile(t *testing.T) {
	now := time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC)
	body := "First paragraph that is long enough to need a second line here.\n\nAfter an empty line: åäö " + strings.Repeat("x", 40)
	parts, size := viewerFile(viewDoc{Title: "MiSTer news & more", Head: "PCN 2026-11-21", Body: body}, now, nil)
	// from the code to the end of the text (the document at $2A00), the header
	if size != 0x8000 || len(parts) != 2 || parts[0].Off != 0 || string(parts[0].Data[viewDocOff:viewDocOff+4]) != "NPD3" || parts[0].Data[viewDocOff+4] != 1 ||
		string(parts[0].Data[viewText:viewText+4]) != "NPTV" || parts[1].Off != 0x7FB0 || len(parts[1].Data) != 0x50 {
		t.Fatalf("parts %d size %#x", len(parts), size)
	}
	img := make([]byte, 0x8000)
	copy(img, bsxViewer)
	for _, p := range parts {
		copy(img[p.Off:], p.Data)
	}
	h := img[0x7FB0:]
	if h[0x2A] != 0x33 || h[0x28] != 0x20 || string(h[0x10:0x20]) != "MiSTer news & mo" || h[0x26] != 11<<4 || h[0x27] != 21<<3 {
		t.Errorf("header % x", h[:0x30])
	}
	var sum uint16
	for i, b := range img {
		if i < 0x7FB0 || i >= 0x7FE0 {
			sum += uint16(b)
		}
	}
	if c, s := uint16(h[0x2C])|uint16(h[0x2D])<<8, uint16(h[0x2E])|uint16(h[0x2F])<<8; s != sum || c != ^sum {
		t.Errorf("checksum %04x/%04x, want %04x", s, c, sum)
	}
	if reset := int(h[0x4C]) | int(h[0x4D])<<8; reset != 0x8000 {
		t.Errorf("reset vector %04x", reset)
	}
	text := img[viewText:]
	if string(text[:4]) != "NPTV" {
		t.Fatalf("magic %q", text[:4])
	}
	n := int(text[4]) | int(text[5])<<8
	var lines []string
	for i := 0; i < n; i++ {
		l := text[6+i*29 : 6+(i+1)*29]
		lines = append(lines, string(l[0])+strings.TrimRight(string(l[1:]), " "))
		for _, c := range l[1:] {
			if c < 0x20 || (c > 0x7E && c < 0xA1) {
				t.Errorf("line %d not a viewer character: %q", i, l)
			}
		}
	}
	want := []string{"\x01PCN 2026-11-21", "\x00", "\x04MiSTer news & more", "\x05", "\x02PCN 2026-11-21", "\x03",
		"\x00First paragraph that is long", "\x00enough to need a second line", "\x00here.", "\x00",
		"\x00After an empty line: \xe5\xe4\xf6", "\x00" + strings.Repeat("x", 28), "\x00" + strings.Repeat("x", 12)}
	if strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Errorf("lines\n%q\nwant\n%q", lines, want)
	}
	// a text over the viewer's limit is cut with "..."
	_, long := viewLines(viewDoc{Title: "T", Body: strings.Repeat("line\n", 2000)})
	if len(long) != viewMaxLines || long[len(long)-1] != "..." {
		t.Errorf("long: %d lines, last %q", len(long), long[len(long)-1])
	}
}

// The fragments of a file: each a packet with its number, the count and its
// place in the file.
func TestBsxFragments(t *testing.T) {
	f := bsxFragments(0x0141, []bsxPart{{0, []byte{1, 2, 3}}, {0x7FB0, []byte{4}}})
	if len(f) != 2 || f[1].N != 1 || f[1].LCI != 0x0141 {
		t.Fatalf("%+v", f)
	}
	if !bytes.Equal(f[0].Data, []byte{0, 0, 0, 0, 8, 1, 2, 0, 0, 0, 1, 2, 3}) ||
		!bytes.Equal(f[1].Data, []byte{0, 1, 0, 0, 6, 1, 2, 0x00, 0x7F, 0xB0, 4}) {
		t.Errorf("% x / % x", f[0].Data, f[1].Data)
	}
}

// A feed item's whole text for the viewer: no HTML or links, a line that was
// only a link goes, one empty line at most.
func TestFeedText(t *testing.T) {
	s := feedText("USE CODE x\nhttps://shop.example/\n\n\n\nBuy a stick https://a.b/c now\n<b>bold</b> &amp; more")
	if want := "USE CODE x\n\nBuy a stick now\nbold & more"; s != want {
		t.Errorf("%q, want %q", s, want)
	}
}

// A news list line with a text gets the viewer: into PSRAM, started when it
// has arrived, the size in the directory 32 KiB.
func TestListViewer(t *testing.T) {
	d := townDoc{Source: "town", Buildings: []townBuilding{{Building: 2, Name: "PCN", List: "news:PCN"}}}
	lists := map[string][]listEntry{"news:PCN": {{Name: "Video", Text: "PCN: Video.", View: &viewDoc{Title: "Video", Body: "Text."}}}}
	town := d.expand(townFill{Now: time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC), List: func(k string) []listEntry { return lists[k] }})
	f := town.Folders[0].Files[0]
	if f.Dest != 1 || f.Autostart != 2 || f.Size != 0x8000 || len(f.Parts) != 2 {
		t.Fatalf("%+v", f)
	}
	files, err := bsxBuild(town)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	for _, x := range files {
		if x.LCI == f.LCI {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d packets on the file's channel", n)
	}
}

// The pictures of a document go on fast channels, the document says where:
// the one above the text (its rows empty in the text), then the slides; the
// same pictures keep their channels; without the store there are none.
func TestViewerPictures(t *testing.T) {
	lead, _ := snesPicture(testPicture(t), picArticleW, picArticleH)
	slide, _ := snesPicture(testPicture(t), picSlideW, picSlideH)
	slides := [][]byte{picWithCaption(slide, 0, 2, "One"), picWithCaption(slide, 1, 2, "Två")}
	fs := newFastStore()
	d := viewDoc{Title: "T", Body: "Text.", Lead: lead, Slides: slides, Seconds: 5, Transition: transMosaic, Key: "k1"}
	parts, _ := viewerFile(d, time.Now(), fs)
	doc := parts[0].Data[viewDocOff:]
	e := doc[16:]
	leadch, slch := int(e[4])|int(e[5])<<8, int(e[6])|int(e[7])<<8
	if doc[4] != 1 || doc[5] != 0 || doc[6] != 5 || doc[7] != transMosaic || e[0] != 2 || e[1] != 0 || int(e[10]) != 2+int(lead[5])+1+3 ||
		leadch < fastFirst || leadch > fastLast || slch != leadch+1 || e[8] != 2 || e[9] != lead[5] {
		t.Fatalf("doc % x", doc[:28])
	}
	if !bytes.Equal(fs.get(uint16(leadch)), lead) || !bytes.Equal(fs.get(uint16(slch+1)), slides[1]) || fs.get(uint16(slch+2)) != nil {
		t.Error("store")
	}
	if string(slides[1][16:20]) != "Tv\xe5 " {
		t.Errorf("caption %q", slides[1][16:20])
	}
	attrs, lines := viewLines(d)
	if len(lines) != int(lead[5])+1+4 || lines[int(lead[5])+1] != "T" || attrs[int(lead[5])+1] != viewAttrBig || int(e[2]) != len(lines) {
		t.Errorf("lines %q", lines)
	}
	if p2, _ := viewerFile(d, time.Now(), fs); !bytes.Equal(p2[0].Data[viewDocOff:viewDocOff+32], doc[:32]) {
		t.Error("the same pictures moved")
	}
	d.Slideshow = true
	if p, _ := viewerFile(d, time.Now(), fs); p[0].Data[viewDocOff+5] != 1 {
		t.Error("slideshow")
	}
	p, _ := viewerFile(d, time.Now(), nil)
	if pe := p[0].Data[viewDocOff+16:]; !bytes.Equal(pe[4:10], make([]byte, 6)) || int(pe[2]) != 4 {
		t.Errorf("without the store % x", pe[:12])
	}
	// the channel's file over HTTP
	h := bsxChannelHandler(bsxConfig{On: true, Fast: fs}, func(http.ResponseWriter, *http.Request) bool { return true })
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("GET", fmt.Sprintf("/bsx/ch?lci=%d", leadch), nil))
	if w.Code != 200 || !bytes.HasPrefix(w.Body.Bytes(), []byte("BSX1")) || !bytes.HasSuffix(w.Body.Bytes(), lead) {
		t.Errorf("GET %d %d bytes", w.Code, w.Body.Len())
	}
	w = httptest.NewRecorder()
	h(w, httptest.NewRequest("GET", "/bsx/ch?lci=4", nil))
	if w.Code != 404 {
		t.Errorf("channel 4: %d", w.Code)
	}
}

// The fast store: a group's channels in a row, found again by its key, given
// away when unused for long, the oldest dropped when it is full.
func TestFastStore(t *testing.T) {
	fs := newFastStore()
	clock := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
	fs.now = func() time.Time { return clock }
	a := fs.put("a", [][]byte{{1}, {2}, {3}})
	b := fs.put("", [][]byte{{4}})
	if a == 0 || b == 0 || fs.put("a", [][]byte{{9}}) != a || fs.put("", [][]byte{{4}}) != b {
		t.Fatalf("a %x b %x", a, b)
	}
	if g := fs.get(a + 2); len(g) != 1 || g[0] != 3 {
		t.Errorf("get %v", g)
	}
	if len(fs.files()) != 4 {
		t.Errorf("files %d", len(fs.files()))
	}
	clock = clock.Add(3 * time.Hour)
	fs.put("c", [][]byte{{5}})
	if fs.byKey["a"] == nil {
		t.Error("an old group went before its channels were wanted")
	}
}

// A feed's thumbnails are fetched (YouTube's media:thumbnail, an RSS
// enclosure image), converted, kept per item, and removed with the item.
func TestFeedThumbs(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 320, 180))
	for i := range img.Pix {
		img.Pix[i] = byte(i * 7)
	}
	var pic bytes.Buffer
	png.Encode(&pic, img)
	var feed string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/thumb.png" {
			w.Write(pic.Bytes())
			return
		}
		w.Write([]byte(feed))
	}))
	defer srv.Close()
	feed = `<?xml version="1.0"?><feed xmlns="http://www.w3.org/2005/Atom" xmlns:media="http://search.yahoo.com/mrss/">
<entry><id>yt:video:a</id><title>Video A</title><published>2026-11-21T10:00:00Z</published>
<media:group><media:thumbnail url="` + srv.URL + `/thumb.png" width="320" height="180"/><media:description>About A.</media:description></media:group></entry></feed>`
	dir := t.TempDir()
	f := newFeeds(dir, feedClient(true))
	src, err := f.add(context.Background(), "Site", srv.URL+"/feed", false)
	if err != nil {
		t.Fatal(err)
	}
	id := src.Items[0].ID
	if src.Items[0].Thumb != srv.URL+"/thumb.png" {
		t.Fatalf("thumb %q", src.Items[0].Thumb)
	}
	if b := f.thumb(id); !picValid(b) {
		t.Fatalf("no thumbnail for %s", id)
	}
	if l := f.listing("Site"); len(l) != 1 || l[0].View == nil || len(l[0].View.Lead) == 0 {
		t.Errorf("listing without the picture: %+v", l)
	}
	// the item goes: its thumbnail too
	feed = `<?xml version="1.0"?><feed xmlns="http://www.w3.org/2005/Atom"><entry><id>b</id><title>B</title></entry></feed>`
	f.refresh(context.Background(), src, true)
	if f.thumb(id) != nil {
		t.Error("the old thumbnail is still there")
	}
	if f.thumb("../../etc/passwd") != nil {
		t.Error("a path as id")
	}
	// RSS: an image enclosure
	items, _ := parseFeed([]byte(`<rss><channel><item><title>P</title><guid>p</guid><enclosure url="https://x.example/p.jpg" type="image/jpeg"/></item></channel></rss>`))
	if len(items) != 1 || items[0].Thumb != "https://x.example/p.jpg" {
		t.Errorf("rss enclosure %+v", items)
	}
	if feedThumbURL("file:///etc/passwd") != "" || feedThumbURL("javascript:x") != "" {
		t.Error("a non-http thumbnail address")
	}
}

// A magazine: the cover (title, line under it) in lines 0 and 1, a page per
// document with its lines and pictures; the text runs out: the last page is
// cut with "...", pages past it go; one page alone is the document itself.
func TestMagazine(t *testing.T) {
	lead, _ := snesPicture(testPicture(t), picArticleW, picArticleH)
	fs := newFastStore()
	pages := []viewDoc{
		{Title: "First page", Body: "One.", Lead: lead, Key: "a"},
		{Title: "Second page", Body: "Two.\nTwo again."},
		{Title: "Third", Body: strings.Repeat("long line of text\n", 800)},
		{Title: "Fourth", Body: "Gone."},
	}
	e := magazineEntry("Paper", "2026-11-22", pages)
	if e == nil || e.View == nil || len(e.View.Pages) != 4 || !strings.HasPrefix(e.Text, "4 pages: First page, Second page") || e.View.Key != "magazine|a" {
		t.Fatalf("%+v", e)
	}
	parts, _ := viewerFile(*e.View, time.Now(), fs)
	img := parts[0].Data
	doc := img[viewDocOff:]
	if doc[4] != 3 {
		t.Fatalf("pages %d", doc[4])
	}
	text := img[viewText:]
	line := func(i int) string { return strings.TrimRight(string(text[6+i*29+1:6+(i+1)*29]), " ") }
	ent := func(i int) (int, int, int) {
		x := doc[16+i*12:]
		return int(x[0]) | int(x[1])<<8, int(x[2]) | int(x[3])<<8, int(x[4]) | int(x[5])<<8
	}
	f0, n0, l0 := ent(0)
	f1, n1, l1 := ent(1)
	f2, n2, _ := ent(2)
	if line(0) != "Paper" || line(1) != "2026-11-22" || f0 != 2 || l0 < fastFirst || line(f0+int(lead[5])+1) != "First page" {
		t.Errorf("page 0: first %d lines %d lead %x: %q", f0, n0, l0, line(f0))
	}
	if t1 := int(doc[16+12+10]) | int(doc[16+12+11])<<8; t1 != f1+3 || line(t1) != "Two." {
		t.Errorf("page 1's first line of text: %d %q", t1, line(t1))
	}
	if f1 != f0+n0 || line(f1) != "Second page" || l1 != 0 || n1 != 8 || line(f1+n1-1) != "X: next - Third" {
		t.Errorf("page 1: first %d lines %d %q", f1, n1, line(f1))
	}
	total := int(text[4]) | int(text[5])<<8
	if f2 != f1+n1 || total != viewMaxLines || f2+n2 != total || line(total-1) != "..." {
		t.Errorf("page 2: first %d lines %d, total %d, last %q", f2, n2, total, line(total-1))
	}
	if one := magazineEntry("P", "", pages[1:2]); one == nil || one.View.Pages != nil || one.View.Title != "Second page" {
		t.Errorf("one page %+v", one)
	}
	if magazineEntry("P", "", nil) != nil {
		t.Error("no pages")
	}
}

// The viewer's characters: Latin-1 as single bytes, others folded, and back.
func TestViewChars(t *testing.T) {
	if s := viewChars("Räksmörgås – “ok” é ü\nŁ€"); s != "R\xe4ksm\xf6rg\xe5s - \"ok\" \xe9 \xfc L" {
		t.Errorf("%q", s)
	}
	if viewUTF8("R\xe4k") != "Räk" {
		t.Error("back")
	}
	if l := viewWrap(viewChars("åäö åäö åäö åäö åäö åäö åäö åäö"), 28); len(l) != 2 || len(l[0]) != 27 {
		t.Errorf("wrap %q", l)
	}
}
