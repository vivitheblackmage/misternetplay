package main

import (
	_ "embed"
	"encoding/binary"
	"strings"
	"time"
)

// The text viewer (bsxview/viewer.s, built by bsxview/build.sh): a small SNES
// program the BS-X BIOS downloads into PSRAM and starts when a player picks a
// line of a building's list. It shows a news item's whole text (a video's
// description); B or Start goes back to the town.
//
//go:embed bsx_viewer.bin
var bsxViewer []byte

const (
	viewDocOff    = 0x3000 // the document ($80:B000, viewer.s DOC)
	viewText      = 0x3200 // the text ($80:B200)
	viewHeader    = 0x7FB0 // the BS-X file header ($80:FFB0) and the vectors
	viewCols      = 28
	viewMaxLines  = 680 // the text stays below the header (viewer.s MAXLINES)
	viewMaxSlides = 60
	viewMaxPages  = 40     // viewer.s MAXPAGES
	viewMinFirst  = 0x4000 // the first fragment's least length: about 3 s at Main's pace
)

// A line's attribute (viewer.s render).
const (
	viewAttrText = 0
	viewAttrHead = 1 // red
	viewAttrGrey = 2 // the source and day, "Next:"
	viewAttrRule = 3 // a thin rule
	viewAttrBig  = 4 // the headline's first line, 8x16: its top half
	viewAttrBig2 = 5 // its bottom half (an empty line)
)

// Transitions between slides (viewer.s trans).
const (
	transFade   = 0
	transMosaic = 1
	transCut    = 2
)

// viewDoc is what the viewer shows: the title (yellow), a line under it (the
// source and the day), the text, a picture above it and slides (Y; or the
// slides first). Pictures are bsx_pic.go blocks; they go on fast channels
// (bsx_fast.go), not in the file.
type viewDoc struct {
	Title, Head, Body string
	Lead              []byte     // the picture above the title (picArticleW x picArticleH at most), nil: none
	Slides            [][]byte   // full screen (picSlideW x picSlideH), with their captions (picWithCaption)
	Slideshow         bool       // the slides first; B goes to the town
	Seconds           int        // a slide moves on after this long (0: by hand)
	Transition        int        // transFade, transMosaic, transCut
	Colours           [4]uint16  // its own: background, text, header, footer (bit 15 set; 0: the viewer's; bsx_colours.go)
	Key               string     // the pictures' name in the fast store ("": their contents)
	Pages             []viewDoc  // two or more: a magazine (Title and Head its cover), each page a document
	Poll              *pollView  // a poll or quiz (bsx_polls.go): the viewer asks it instead
	Live              *liveDoc   // the live quiz (bsx_live.go)
	Board             *boardDoc  // the challenge board (bsx_board.go)
	Radio             bool       // the radio (bsx_radio.go): its state comes on the live channel
	Player            bool       // the music player (bsx_player.bin): the radio with a spectrum
	Battle            *battleDoc // the boss fight's own program (bsx_battle.go; a duel's too)
	Mag               *magDoc    // a scanned magazine: the reader (bsx_mags.go)
}

// A line of a document's text that begins with viewMarkHead is a heading
// (red); with viewMarkRow, a time, a kind and what, tab between: the time
// and the kind on a line, what under them a little in (the schedule,
// bsx_schedule.go).
const (
	viewMarkHead = "\x01"
	viewMarkRow  = "\x02"
)

// viewChars: a text in the viewer's characters: ASCII and Latin-1 (å ä ö é ü
// and the rest of ISO 8859-1, viewer.s glyph) as single bytes, other letters
// folded as for the BIOS (bsxFold), a line break a space.
func viewChars(s string) string {
	var out []byte
	for _, r := range strings.ReplaceAll(s, "\r\n", "\n") {
		switch {
		case r == '\n' || r == '\r' || r == '\t' || r == 0xA0:
			out = append(out, ' ')
		case r >= 0x20 && r < 0x7F, r > 0xA0 && r <= 0xFF:
			out = append(out, byte(r))
		default:
			if a, ok := bsxFold[r]; ok {
				out = append(out, a...)
			}
		}
	}
	return string(out)
}

// viewUTF8: the viewer's characters back as text (the admin page's previews).
func viewUTF8(s string) string {
	r := make([]rune, len(s))
	for i := 0; i < len(s); i++ {
		r[i] = rune(s[i])
	}
	return string(r)
}

// viewLines: the document as the viewer's lines, 28 characters each, words
// wrapped, with an attribute (1 heading, 0 text).
func viewLines(d viewDoc) (attrs []byte, lines []string) {
	add := func(attr byte, para string) {
		for _, l := range viewWrap(viewChars(para), viewCols) {
			attrs, lines = append(attrs, attr), append(lines, l)
		}
	}
	if picValid(d.Lead) {
		// the picture's rows and one more stay empty; the viewer draws it there
		for i := 0; i <= int(d.Lead[5]); i++ {
			attrs, lines = append(attrs, 0), append(lines, "")
		}
	}
	// the headline: its first line 8x16 (attributes 4 and 5: the viewer draws
	// the halves), the rest red; the source and day grey; a thin rule
	for i, l := range viewWrap(viewChars(d.Title), viewCols) {
		if i == 0 {
			attrs, lines = append(attrs, viewAttrBig, viewAttrBig2), append(lines, l, "")
		} else {
			attrs, lines = append(attrs, viewAttrHead), append(lines, l)
		}
	}
	if d.Head != "" {
		add(viewAttrGrey, d.Head)
	}
	attrs, lines = append(attrs, viewAttrRule), append(lines, "")
	for _, p := range strings.Split(d.Body, "\n") {
		switch {
		case strings.HasPrefix(p, viewMarkHead): // a heading in the text, red
			add(viewAttrHead, p[len(viewMarkHead):])
		case strings.HasPrefix(p, viewMarkRow): // a time and a kind, what under them
			tm, rest, _ := strings.Cut(p[len(viewMarkRow):], "\t")
			kind, what, _ := strings.Cut(rest, "\t")
			head := strings.TrimSpace(tm + " " + kind)
			if len(viewChars(head)) > viewCols { // a long kind goes before what
				head, what = tm, kind+": "+what
			}
			add(0, head)
			for _, l := range viewWrap(viewChars(what), viewCols-2) {
				attrs, lines = append(attrs, 0), append(lines, "  "+l)
			}
		default:
			add(0, p)
		}
	}
	if len(lines) > viewMaxLines {
		attrs, lines = attrs[:viewMaxLines], lines[:viewMaxLines]
		lines[viewMaxLines-1] = "..."
	}
	return attrs, lines
}

// viewWrap: one paragraph in lines of at most n characters, broken between
// words (a longer word is cut); an empty paragraph is one empty line.
func viewWrap(s string, n int) []string {
	var out []string
	line := ""
	for _, w := range strings.Fields(s) {
		for len(w) > n {
			if line != "" {
				out, line = append(out, line), ""
			}
			out, w = append(out, w[:n]), w[n:]
		}
		switch {
		case line == "":
			line = w
		case len(line)+1+len(w) <= n:
			line += " " + w
		default:
			out, line = append(out, line), w
		}
	}
	if line != "" || len(out) == 0 {
		out = append(out, line)
	}
	return out
}

// viewerFile: the viewer with the document (the code at 0, the document at
// $2A00, the text at $2C00, the header and the vectors at $7FB0) as two parts
// and the file's size for the directory (32 KiB, the whole LoROM bank the
// parts are placed in). The pictures go into the fast store (nil: none).
func viewerFile(d viewDoc, now time.Time, fast *fastStore) ([]bsxPart, int) {
	if d.Poll != nil {
		return pollFile(d.Poll, now)
	}
	if d.Live != nil {
		return liveFile(d.Live, now)
	}
	if d.Board != nil {
		return boardFile(d.Board, now)
	}
	if d.Player {
		return playerFile(d.Title, now)
	}
	if d.Radio {
		return radioFile(d.Title, now)
	}
	if d.Battle != nil {
		return battleFile(d.Battle, now, fast)
	}
	if d.Mag != nil {
		return readerFile(d.Mag, now, fast)
	}
	img := make([]byte, len(bsxViewer))
	copy(img, bsxViewer)
	pages := d.Pages
	magazine := len(pages) >= 2
	if !magazine {
		pages = []viewDoc{d}
	}
	if len(pages) > viewMaxPages {
		pages = pages[:viewMaxPages]
	}
	// the pictures: per page the one above the text, then its slides
	type pics struct{ lead, first, n int }
	var blocks [][]byte
	where := make([]pics, len(pages))
	for i := range pages {
		p := &pages[i]
		where[i] = pics{lead: -1}
		if picValid(p.Lead) {
			where[i].lead = len(blocks)
			blocks = append(blocks, p.Lead)
		} else {
			p.Lead = nil
		}
		where[i].first = len(blocks)
		for _, b := range p.Slides {
			if picValid(b) && where[i].n < viewMaxSlides {
				blocks = append(blocks, b)
				where[i].n++
			}
		}
	}
	base := uint16(0)
	if len(blocks) > 0 {
		base = fast.put(d.Key, blocks)
	}
	doc := make([]byte, viewText-viewDocOff)
	copy(doc, "NPD3")
	if !magazine {
		if d.Slideshow {
			doc[5] = 1
		}
		doc[6] = byte(min(max(d.Seconds, 0), 255))
		doc[7] = byte(d.Transition)
	}
	// the cover, lines 0 and 1: a magazine's name and the line under it (the
	// masthead and the running head); a document's running head (its source
	// and day)
	attrs := []byte{1, 0}
	lines := []string{firstLine(d.Title), firstLine(d.Head)}
	if !magazine {
		run := d.Head
		if run == "" {
			run = d.Title
		}
		lines = []string{firstLine(run), ""}
	}
	npages := 0
	for i, p := range pages {
		if base == 0 {
			p.Lead = nil
		}
		pa, pl := viewLines(p)
		if magazine {
			// the way on: the next page's title (the last: the contents)
			next := "B: back to the contents"
			if i+1 < len(pages) {
				next = "X: next - " + viewChars(pages[i+1].Title)
			}
			if len(next) > viewCols {
				next = next[:viewCols-3] + "..."
			}
			pa, pl = append(pa, viewAttrText, viewAttrRule, viewAttrGrey), append(pl, "", "", next)
		}
		room := viewMaxLines - len(lines)
		if room < 2 {
			break
		}
		if len(pl) > room {
			pa, pl = pa[:room], pl[:room]
			pl[room-1] = "..."
		}
		e := doc[16+npages*12:]
		binary.LittleEndian.PutUint16(e[0:], uint16(len(lines)))
		binary.LittleEndian.PutUint16(e[2:], uint16(len(pl)))
		if t := viewTeaser(p); t > 0 && t < len(pl) {
			binary.LittleEndian.PutUint16(e[10:], uint16(len(lines)+t))
		}
		if base != 0 {
			if w := where[i]; w.lead >= 0 {
				binary.LittleEndian.PutUint16(e[4:], base+uint16(w.lead))
				e[9] = p.Lead[5]
			}
			if w := where[i]; w.n > 0 {
				binary.LittleEndian.PutUint16(e[6:], base+uint16(w.first))
				e[8] = byte(w.n)
			}
		}
		attrs, lines = append(attrs, pa...), append(lines, pl...)
		npages++
	}
	doc[4] = byte(npages)
	if d.Colours[0]&0x8000 != 0 && 16+12*npages <= viewColOff {
		// its own colours: the text's 16 at viewColOff (viewer.s tpal)
		doc[8] = 1
		for i, c := range textPalette(d.Colours) {
			binary.LittleEndian.PutUint16(doc[viewColOff+2*i:], c)
		}
	}
	text := []byte("NPTV")
	text = append(text, byte(len(lines)), byte(len(lines)>>8))
	for i, l := range lines {
		text = append(text, attrs[i])
		text = append(text, padText([]byte(l), viewCols)...)
		for j := len(text) - viewCols; j < len(text); j++ {
			if text[j] == 0 {
				text[j] = ' '
			}
		}
	}
	copy(img[viewDocOff:], doc)
	copy(img[viewText:], text)
	bsxProgramHeader(img, d.Title, now)
	return viewParts(img, len(text)), len(img)
}

// viewParts: the viewer's file as its two fragments: from the code to the
// end of the text (at least viewMinFirst) in one, the header and the vectors
// in the other. Three (the code, the document with the text, the header)
// worked in Mesen; on the MiSTer the screen stayed black after the download,
// as four had earlier: the BIOS waits in its sound handshake when the
// download ends too soon after the button that started it (SPEC 16). The
// size reaches the end of the last part: the BIOS fails a fragment beyond it
// (Error 21 when it was the sum of the parts).
func viewParts(img []byte, textLen int) []bsxPart {
	first := max(viewText+textLen, viewMinFirst)
	return []bsxPart{{0, img[:first]}, {viewHeader, img[viewHeader:]}}
}

// viewTeaser: where a page's text starts in its lines (after the picture's
// rows, the title, the line under it and the empty line), 0 without text: the
// contents shows that line under the title.
func viewTeaser(p viewDoc) int {
	if strings.TrimSpace(p.Body) == "" {
		return 0
	}
	n := len(viewWrap(viewChars(p.Title), viewCols)) + 2 // the headline's two rows, the rule
	if picValid(p.Lead) {
		n += int(p.Lead[5]) + 1
	}
	if p.Head != "" {
		n += len(viewWrap(viewChars(p.Head), viewCols))
	}
	for _, l := range strings.Split(p.Body, "\n") { // the first paragraph with text
		if strings.TrimSpace(l) != "" {
			break
		}
		n++
	}
	return n
}

// firstLine: a text's first line in the viewer (a magazine's cover).
func firstLine(s string) string {
	return viewWrap(viewChars(s), viewCols)[0]
}

// bsxProgramHeader writes a downloaded program's BS-X header ($FFB0-$FFDF of
// its 32 KiB LoROM bank, file offset $7FB0): the title (16 characters), the
// day, and the checksum over the bank with $FFB0-$FFDF as 0 and its complement
// (the BIOS does not check the sum for PSRAM, but the complement must match).
func bsxProgramHeader(img []byte, title string, now time.Time) {
	h := img[viewHeader:]
	t := padText(bsxText(title, false), 16)
	for i := range t {
		if t[i] == 0 {
			t[i] = ' '
		}
	}
	copy(h[0x10:0x20], t)                                       // $FFC0
	h[0x26], h[0x27] = byte(now.Month())<<4, byte(now.Day())<<3 // $FFD6
	var sum uint16
	for i, b := range img {
		if i < viewHeader || i >= viewHeader+0x30 {
			sum += uint16(b)
		}
	}
	h[0x2C], h[0x2D], h[0x2E], h[0x2F] = byte(^sum), byte(^sum>>8), byte(sum), byte(sum>>8)
}
