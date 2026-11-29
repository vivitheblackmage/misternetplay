package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// a small page (fast to make): paper, lines of type, its number in the red
func testSmallPage(n int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 640, 860))
	for y := 0; y < 860; y++ {
		for x := 0; x < 640; x++ {
			c := color.RGBA{240, 236, 226, 255}
			if y > 60 && y%20 < 9 && (x/7+y/20)%5 != 0 && x > 40 && x < 600 {
				c = color.RGBA{20, 20, 30, 255}
			}
			if y < 40 {
				c = color.RGBA{uint8(n * 30), 40, 40, 255}
			}
			img.Set(x, y, c)
		}
	}
	return pngOf(img)
}

// The magazine shelf (SPEC.md 16.9): a magazine taken in (an upload, the
// inbox), unpacked and made into packets, its marks and their text, the
// shelf's line, the reader's document with its channels read from the disk,
// a file that is not a magazine, removed.
func TestMags(t *testing.T) {
	if ti, is := magTitleOf("Nintendo Power 028 (Sep 1991) Super Mario World.cbr"); ti != "Nintendo Power 028" || is != "Sep 1991" {
		t.Errorf("title: %q %q", ti, is)
	}
	if ti, is := magTitleOf("Super_Play_12.cbz"); ti != "Super Play 12" || is != "" {
		t.Errorf("title: %q %q", ti, is)
	}
	dir := t.TempDir()
	s := newMags(dir)
	cbz := testZip(t, map[string][]byte{"p1.png": testSmallPage(1), "p2.png": testSmallPage(2), "p3.png": testSmallPage(3)})
	id, err := s.add("Test Mag 7 (Jan 1994).cbz", bytes.NewReader(cbz))
	if err != nil {
		t.Fatal(err)
	}
	<-s.work
	s.make(id)
	m, _ := s.get(id)
	if !m.done() || m.Pages != 3 || m.Title != "Test Mag 7" || m.Issue != "Jan 1994" {
		t.Fatalf("made: %+v", m)
	}
	mdir := filepath.Join(s.dir, id)
	if fileExists(filepath.Join(mdir, "source")) {
		t.Error("the source kept after unpacking")
	}
	var p1 []byte
	for p := 1; p <= 3; p++ {
		b, err := os.ReadFile(magPacketPath(mdir, p))
		if err != nil || !magValidPacket(b) {
			t.Errorf("page %d's packet: %v", p, err)
		}
		if p == 1 {
			p1 = b
		}
	}
	// marks
	if _, err := s.setMark(id, magMark{Page: 2, X: 0.1, Y: 0.2, W: 0.5, H: 0.3, Title: ""}); err == nil {
		t.Error("a mark without a title")
	}
	if _, err := s.setMark(id, magMark{Page: 9, X: 0.1, Y: 0.2, W: 0.5, H: 0.3, Title: "x"}); err == nil {
		t.Error("a mark on no page")
	}
	mk, err := s.setMark(id, magMark{Page: 2, X: 0.1, Y: 0.2, W: 0.5, H: 0.3, Title: "The review", Text: "Super Metroid is great.\n\nTen out of ten."})
	if err != nil {
		t.Fatal(err)
	}
	s.setMark(id, magMark{Page: 1, X: 0, Y: 0, W: 1, H: 0.1, Title: "Cover"})
	m, _ = s.get(id)
	if len(m.Marks) != 2 || m.Marks[0].Title != "Cover" || m.Marks[1].ID != mk {
		t.Errorf("marks in page order: %+v", m.Marks)
	}
	// the review's text: its own packet, a blank line between paragraphs;
	// the cover has none
	npt, _ := os.ReadFile(filepath.Join(mdir, "snes", "t-"+mk+".npt"))
	if !bytes.HasPrefix(npt, []byte("NPMT")) || binary.LittleEndian.Uint16(npt[4:]) != 3 || len(npt) != 6+3*28 ||
		!bytes.HasPrefix(npt[6:], []byte("Super Metroid is great.")) || strings.Trim(string(npt[6+28:6+56]), "\x00 ") != "" || !bytes.HasPrefix(npt[6+56:], []byte("Ten out of ten.")) {
		t.Errorf("the review's text: %q", npt)
	}
	if ents, _ := filepath.Glob(filepath.Join(mdir, "snes", "t-*.npt")); len(ents) != 1 {
		t.Errorf("%d texts", len(ents))
	}
	if p := magTextPacket(strings.Repeat("word ", 7000)); binary.LittleEndian.Uint16(p[4:]) != magTextLines || len(p) != 6+magTextLines*28 {
		t.Error("a text past 1000 lines")
	}
	// the shelf and the reader
	e := s.entries()
	if len(e) != 1 || e[0].Name != "Test Mag 7" || e[0].View == nil || e[0].View.Mag == nil || !strings.Contains(e[0].Text, "3 scanned pages") {
		t.Fatalf("the shelf: %+v", e)
	}
	if s.text() != "Test Mag 7, Jan 1994" {
		t.Errorf("{magazines}: %q", s.text())
	}
	fast := newFastStore()
	parts, size := viewerFile(*e[0].View, time.Now(), fast)
	if size != 0x8000 || len(parts) != 2 {
		t.Fatalf("the reader's file: %d parts, %d", len(parts), size)
	}
	doc := parts[0].Data[readerDocOff:]
	base := binary.LittleEndian.Uint16(doc[6:])
	if string(doc[:4]) != "NPM1" || binary.LittleEndian.Uint16(doc[4:]) != 3 || base == 0 || binary.LittleEndian.Uint16(doc[8:]) != 2 ||
		!bytes.HasPrefix(doc[16:], []byte("Test Mag 7")) || !bytes.HasPrefix(doc[44:], []byte("Jan 1994, 3 pages")) {
		t.Errorf("the document: %q", doc[:80])
	}
	m2 := doc[readerMarkOff+readerMarkLen:]
	textch := binary.LittleEndian.Uint16(m2[4:])
	if binary.LittleEndian.Uint16(m2) != 2 || m2[2] != 89 || m2[3] != 89 || textch == 0 || !bytes.HasPrefix(m2[6:], []byte("The review")) ||
		binary.LittleEndian.Uint16(doc[readerMarkOff+4:]) != 0 {
		t.Errorf("the marks: % x", doc[readerMarkOff:readerMarkOff+48])
	}
	if !bytes.Equal(fast.get(base), p1) || !bytes.HasPrefix(fast.get(textch), []byte("NPMT")) {
		t.Error("the channels: page 1's packet, the marks' text")
	}
	// a mark added: the pages and the review's text on the same channels;
	// the review's text changed: a new channel for it
	s.setMark(id, magMark{Page: 3, X: 0.5, Y: 0.5, W: 0.2, H: 0.2, Title: "Maps"})
	parts2, _ := viewerFile(*s.entries()[0].View, time.Now(), fast)
	doc2 := parts2[0].Data[readerDocOff:]
	if binary.LittleEndian.Uint16(doc2[6:]) != base || binary.LittleEndian.Uint16(doc2[readerMarkOff+readerMarkLen+4:]) != textch || binary.LittleEndian.Uint16(doc2[8:]) != 3 {
		t.Error("a mark added: the pages' or the text's channel moved")
	}
	m, _ = s.get(id)
	rv := m.Marks[1]
	rv.Text = "Nine out of ten."
	s.setMark(id, rv)
	parts3, _ := viewerFile(*s.entries()[0].View, time.Now(), fast)
	if ch := binary.LittleEndian.Uint16(parts3[0].Data[readerDocOff+readerMarkOff+readerMarkLen+4:]); ch == textch || ch == 0 || !bytes.Contains(fast.get(ch), []byte("Nine out of ten.")) {
		t.Error("the text changed: its channel")
	}
	if s.retry(id) == nil {
		t.Error("a retry of a magazine without an error")
	}
	if len(parts[0].Data) != 0x4000 || !bytes.Equal(parts[0].Data[:readerDocOff], bsxReader[:readerDocOff]) {
		t.Error("the reader's code")
	}
	// the inbox: a file put there by hand (old enough: not still being copied)
	in := filepath.Join(s.dir, "inbox")
	os.MkdirAll(in, 0o755)
	os.WriteFile(filepath.Join(in, "Other Mag.cbz"), cbz, 0o644)
	os.WriteFile(filepath.Join(in, "Fresh.cbz"), cbz, 0o644)
	old := time.Now().Add(-time.Minute)
	os.Chtimes(filepath.Join(in, "Other Mag.cbz"), old, old)
	s.inbox()
	if all := s.all(); len(all) != 2 || all[0].Title != "Other Mag" || fileExists(filepath.Join(in, "Other Mag.cbz")) || !fileExists(filepath.Join(in, "Fresh.cbz")) {
		t.Errorf("the inbox: %d magazines", len(all))
	}
	id2 := s.all()[0].ID
	<-s.work
	// one refused before stays as it is, not taken in again
	os.WriteFile(filepath.Join(in, "Old.cbz.refused"), cbz, 0o644)
	os.Chtimes(filepath.Join(in, "Old.cbz.refused"), old, old)
	s.inbox()
	if len(s.all()) != 2 || !fileExists(filepath.Join(in, "Old.cbz.refused")) {
		t.Error("a refused file in the inbox was taken in again")
	}
	// not a magazine
	bad, err := s.add("notes.cbz", strings.NewReader("just some words, not an archive"))
	if err != nil {
		t.Fatal(err)
	}
	<-s.work
	s.make(bad)
	if m, _ := s.get(bad); m.Err == "" || m.done() {
		t.Errorf("not a magazine: %+v", m)
	}
	// removed
	if s.remove(id2) != nil || fileExists(filepath.Join(s.dir, id2, "meta.json")) || len(s.all()) != 2 {
		t.Error("removed")
	}
	// kept: read again
	s2 := newMags(dir)
	if m, ok := s2.get(id); !ok || !m.done() || len(m.Marks) != 3 {
		t.Errorf("read back: %+v", m)
	}
}
