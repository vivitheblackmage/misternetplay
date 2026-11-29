package main

import (
	"fmt"
	"math"
	"strconv"
)

// An article's own colours (ROADMAP 5c, SPEC.md 16.5, the articles): the
// background, the text, the header (the band at the top and the headings)
// and the footer, as the admin page gives them (#rrggbb), rounded to the
// SNES's 15 bits. The viewer gets the text's 16 colours (BG3 palettes 0-3,
// in place of its own "paper") at viewColOff in the document, with byte 8
// set; the letters on the two bands and the grey line (the category and the
// day) are worked out here, so that the viewer only copies them. The admin
// page's preview works them out the same way (admin_page.go s5, let5, grey5).

type articleColours struct {
	BG   string `json:"bg"`
	Text string `json:"text"`
	Head string `json:"head"`
	Foot string `json:"foot"`
}

// defaultColours: the viewer's own (viewer.s paper: the backdrop, the text,
// the red band, the footer), where the admin page's form starts.
var defaultColours = articleColours{BG: "#efe7ce", Text: "#181829", Head: "#a51821", Foot: "#182142"}

// viewColOff: the text's 16 colours in the document (a document's pages end
// before it: 38 at most, 16 + 12 each).
const viewColOff = 0x1E0

// snesColour: #rrggbb as the SNES's BGR555, bit 15 set (false: not one).
func snesColour(s string) (uint16, bool) {
	if len(s) != 7 || s[0] != '#' {
		return 0, false
	}
	n, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return 0, false
	}
	q := func(v uint64) uint16 { return uint16((v*31 + 127) / 255) }
	return 0x8000 | q(n&255)<<10 | q(n>>8&255)<<5 | q(n>>16&255), true
}

// snes8: a 5-bit channel as 8 bits, as the screen shows it.
func snes8(v uint16) uint16 { return v<<3 | v>>2 }

// snesHex: a BGR555 colour as #rrggbb.
func snesHex(c uint16) string {
	return fmt.Sprintf("#%02x%02x%02x", snes8(c&31), snes8(c>>5&31), snes8(c>>10&31))
}

// snesLum: WCAG's relative luminance.
func snesLum(c uint16) float64 {
	ch := func(v uint16) float64 {
		x := float64(snes8(v)) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(c&31) + 0.7152*ch(c>>5&31) + 0.0722*ch(c>>10&31)
}

// snesContrast: WCAG's contrast ratio of two colours (1 to 21).
func snesContrast(a, b uint16) float64 {
	x, y := snesLum(a), snesLum(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// bandLetters: the letters on a band: the background or the text when it
// stands out (4.5:1), else white or black.
func bandLetters(band, bg, text uint16) uint16 {
	switch {
	case snesContrast(bg, band) >= 4.5:
		return bg
	case snesContrast(text, band) >= 4.5:
		return text
	case snesContrast(0x7FFF, band) >= snesContrast(0, band):
		return 0x7FFF
	}
	return 0
}

// textGrey: the grey line: the text a third (then a sixth) of the way to the
// background while it stands out (4.5:1), else the text.
func textGrey(text, bg uint16) uint16 {
	for k := uint16(2); ; k-- {
		var g uint16
		for s := 0; s < 15; s += 5 {
			t, b := text>>s&31, bg>>s&31
			g |= (t*(6-k) + b*k + 3) / 6 << s
		}
		if k == 0 || snesContrast(g, bg) >= 4.5 {
			return g
		}
	}
}

// textPalette: the text's 16 colours for an article's own (viewer.s paper:
// the backdrop; palette 0 the text, the footer, its letters; 1 the headings;
// 2 the band at the top, its letters; 3 the grey line).
func textPalette(c [4]uint16) [16]uint16 {
	bg, tx, hd, ft := c[0]&0x7FFF, c[1]&0x7FFF, c[2]&0x7FFF, c[3]&0x7FFF
	var p [16]uint16
	p[0], p[1], p[2], p[3] = bg, tx, ft, bandLetters(ft, bg, tx)
	p[5] = hd
	p[10], p[11] = hd, bandLetters(hd, bg, tx)
	p[13] = textGrey(tx, bg)
	return p
}

// Col: the article's colours for the admin page's form (the viewer's own
// when it has none).
func (x article) Col() articleColours {
	if x.Colours != nil {
		return *x.Colours
	}
	return defaultColours
}
