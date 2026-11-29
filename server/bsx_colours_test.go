package main

import (
	"encoding/binary"
	"strings"
	"testing"
)

// An article's own colours (ROADMAP 5c, SPEC.md 16.5, the articles): the
// background, the text, the header (the band at the top and the headings)
// and the footer, #rrggbb rounded to the SNES's 15 bits, in the viewer's
// document (bytes 8-15, bit 15 set); none: the viewer's own.
func TestArticleColours(t *testing.T) {
	for _, c := range []struct {
		in   string
		want uint16
		ok   bool
	}{
		{"#efe7ce", 0x8000 | 25<<10 | 28<<5 | 29, true},
		{"#000000", 0x8000, true},
		{"#ffffff", 0xFFFF, true},
		{"#FF0000", 0x8000 | 31, true},
		{"#0000ff", 0x8000 | 31<<10, true},
		{"#08ff08", 0x8000 | 1<<10 | 31<<5 | 1, true}, // (8*31/255 = 0.97: 1)
		{"red", 0, false}, {"#12345", 0, false}, {"#gg0000", 0, false}, {"", 0, false},
	} {
		got, ok := snesColour(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("%q: %04x %v, want %04x %v", c.in, got, ok, c.want, c.ok)
		}
	}
	if snesHex(0x8000|25<<10|28<<5|29) != "#efe7ce" || snesHex(0xFFFF) != "#ffffff" {
		t.Errorf("back to #rrggbb: %s %s", snesHex(0x8000|25<<10|28<<5|29), snesHex(0xFFFF))
	}
	// saved with the article, into its viewer document
	a := newArticles(t.TempDir())
	x, err := a.put(articleInput{Title: "Coloured", Text: "Text.", Colours: &articleColours{BG: "#000000", Text: "#ffffff", Head: "#ff0000", Foot: "#0000ff"}})
	if err != nil || x.Colours == nil || x.Colours.Head != "#ff0000" {
		t.Fatalf("saved: %v %+v", err, x.Colours)
	}
	if _, err := a.put(articleInput{ID: x.ID, Title: "Coloured", Text: "Text.", Colours: &articleColours{BG: "black"}}); err == nil || !strings.Contains(err.Error(), "colour") {
		t.Errorf("a wrong colour: %v", err)
	}
	v := a.view(*x)
	if v.Colours != [4]uint16{0x8000, 0xFFFF, 0x8000 | 31, 0x8000 | 31<<10} {
		t.Errorf("the view's colours: %04x", v.Colours)
	}
	// the text's 16: white letters on the blue footer, black (the
	// background) on the red band, the grey a third of the way to black
	pal := textPalette(v.Colours)
	if want := [16]uint16{0, 0x7FFF, 31 << 10, 0x7FFF, 0, 31, 0, 0, 0, 0, 31, 0, 0, 21 | 21<<5 | 21<<10, 0, 0}; pal != want {
		t.Errorf("the palette: %04x, want %04x", pal, want)
	}
	parts, _ := viewerFile(*v, x.When, nil)
	doc := parts[0].Data[viewDocOff:]
	if doc[8] != 1 {
		t.Errorf("document byte 8: %d", doc[8])
	}
	for i, want := range pal {
		if got := binary.LittleEndian.Uint16(doc[viewColOff+2*i:]); got != want {
			t.Errorf("document colour %d: %04x, want %04x", i, got, want)
		}
	}
	// the form's first colours: the viewer's own
	for i, want := range []uint16{0x679D, 0x1463, 0x1074, 0x2083} {
		c := []string{defaultColours.BG, defaultColours.Text, defaultColours.Head, defaultColours.Foot}[i]
		if got, _ := snesColour(c); got != 0x8000|want {
			t.Errorf("default %s: %04x, want %04x", c, got&0x7FFF, want)
		}
	}
	// a low contrast text: the grey is the text; letters white or black
	if g := textGrey(0x4210, 0x5294); g != 0x4210 {
		t.Errorf("the grey of a low contrast: %04x", g)
	}
	if l := bandLetters(0x0010, 0x0012, 0x0011); l != 0x7FFF {
		t.Errorf("letters on a dark red among reds: %04x", l)
	}
	// the viewer's own colours again: nothing in the document
	y, _ := a.put(articleInput{ID: x.ID, Title: "Coloured", Text: "Text."})
	if y.Colours != nil {
		t.Error("the colours stayed")
	}
	parts, _ = viewerFile(*a.view(*y), y.When, nil)
	if doc := parts[0].Data[viewDocOff:]; doc[8] != 0 || binary.LittleEndian.Uint16(doc[viewColOff:]) != 0 {
		t.Error("an article without colours has them in its document")
	}
}

// The admin page's form: "Own colours" with the four fields saves them
// (rounded to what the SNES shows); its edit form has them ticked and
// filled; a new article's form starts with the viewer's own, hidden.
func TestAdminArticleColours(t *testing.T) {
	fx := newAdminFixture(t)
	fx.a.bsx.Articles = newArticles(fx.a.bsx.Dir)
	fx.login()
	w := fx.multipart("/admin/articles/save", map[string]string{"csrf": fx.csrf, "title": "Night edition", "text": "Dark.",
		"colours": "1", "col_bg": "#101010", "col_text": "#F0F0F0", "col_head": "#e0b000", "col_foot": "#203080"}, nil)
	if ok, msg := redirectMsg(w); ok == "" {
		t.Fatalf("save: %q", msg)
	}
	it := fx.a.bsx.Articles.all()
	if len(it) != 1 || it[0].Colours == nil || *it[0].Colours != (articleColours{"#101010", "#efefef", "#dead00", "#213184"}) {
		t.Fatalf("saved: %+v", it[0].Colours)
	}
	page := fx.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	for _, want := range []string{`name="colours" value="1" checked>`, `name="col_bg" value="#101010"`, `name="col_foot" value="#213184"`,
		`name="colours" value="1"> Own colours`, `<div class="cols" hidden>`, `name="col_bg" value="#efe7ce"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %s", want)
		}
	}
	// saved without the tick: the viewer's own again
	w = fx.multipart("/admin/articles/save", map[string]string{"csrf": fx.csrf, "id": it[0].ID, "title": "Night edition", "text": "Dark.", "col_bg": "#101010"}, nil)
	if ok, msg := redirectMsg(w); ok == "" || fx.a.bsx.Articles.all()[0].Colours != nil {
		t.Errorf("untick: %q %+v", msg, fx.a.bsx.Articles.all()[0].Colours)
	}
}
