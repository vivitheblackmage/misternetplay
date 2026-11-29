package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
)

// Pictures for the viewer (ROADMAP 6K I2): up to 7 palettes of 15 colours,
// each 8x8 tile with the palette that fits it best, Floyd-Steinberg dithered,
// identical tiles kept once. The block is what the viewer receives on a fast
// channel (one packet, bsx_fast.go) and copies to the PPU:
//
//	0   "NPI2"
//	4   width, height in tiles (at most 32 x 24)
//	6   tiles (16 bits; tile 0, empty, not counted or sent)
//	8   palettes (1-7: BG palettes 1.., colour 0 of each unused)
//	9   the picture's number in its document, 10 the number of pictures
//	11  5 bytes 0
//	16  the caption: 2 lines of 28 characters (ASCII, spaces)
//	72  the palettes: 16 colours each (BGR555)
//	    the map: width * height words (tile number 1.. | palette << 10)
//	    the tiles: 32 bytes each (4bpp), tile 1 first
const (
	picHead     = 72
	picCapCols  = 28
	picMaxW     = 32
	picMaxH     = 24
	picPalettes = 7
	picColors   = 15
	picRounds   = 8
	// sizes: in an article above the text, and full screen in a slideshow
	picArticleW, picArticleH = 224, 128
	picSlideW, picSlideH     = 256, 192
)

// snesSprite: as snesPicture, keeping a PNG's transparency (alpha below
// half: colour 0, the layers behind show), cut to what can be seen, with at
// most maxPal palettes (the boss in its fight: bsx_battle.go).
func snesSprite(b []byte, maxW, maxH, maxPal int) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	bd := src.Bounds()
	r := image.Rectangle{Min: bd.Max, Max: bd.Min}
	opaque := true
	for y := bd.Min.Y; y < bd.Max.Y; y++ {
		for x := bd.Min.X; x < bd.Max.X; x++ {
			if _, _, _, a := src.At(x, y).RGBA(); a >= 0x8000 {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			} else {
				opaque = false
			}
		}
	}
	if opaque {
		r = cropBars(src)
	}
	if r.Dx() < 8 || r.Dy() < 8 {
		return nil, errors.New("image too small")
	}
	w, h := maxW, r.Dy()*maxW/r.Dx()
	if h > maxH {
		w, h = r.Dx()*maxH/r.Dy(), maxH
	}
	w, h = max((w+4)/8*8, 8), max((h+4)/8*8, 8)
	px := make([][3]int, w*h)
	clear := make([]bool, w*h)
	for y := 0; y < h; y++ {
		y0, y1 := r.Min.Y+y*r.Dy()/h, max(r.Min.Y+(y+1)*r.Dy()/h, r.Min.Y+y*r.Dy()/h+1)
		for x := 0; x < w; x++ {
			x0, x1 := r.Min.X+x*r.Dx()/w, max(r.Min.X+(x+1)*r.Dx()/w, r.Min.X+x*r.Dx()/w+1)
			var s [3]int
			n, all := 0, 0
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					cr, cg, cb, a := src.At(xx, yy).RGBA()
					all++
					if a < 0x8000 {
						continue
					}
					// un-premultiply
					s[0] += int(cr * 0xFFFF / a >> 8)
					s[1] += int(cg * 0xFFFF / a >> 8)
					s[2] += int(cb * 0xFFFF / a >> 8)
					n++
				}
			}
			if n*2 < all {
				clear[y*w+x] = true
				continue
			}
			px[y*w+x] = [3]int{s[0] / n, s[1] / n, s[2] / n}
		}
	}
	if opaque {
		clear = nil
	}
	return picEncodeM(px, clear, w, h, maxPal), nil
}

// snesPicture converts an image (JPEG or PNG) into a block at most maxW x
// maxH pixels, keeping its shape (black bars at the edges cut off).
func snesPicture(b []byte, maxW, maxH int) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	r := cropBars(src)
	if r.Dx() < 8 || r.Dy() < 8 {
		return nil, errors.New("image too small")
	}
	w, h := maxW, r.Dy()*maxW/r.Dx()
	if h > maxH {
		w, h = r.Dx()*maxH/r.Dy(), maxH
	}
	w, h = (w+4)/8*8, (h+4)/8*8
	if w < 8 {
		w = 8
	}
	if h < 8 {
		h = 8
	}
	return picEncode(scaleBox(src, r, w, h), w, h), nil
}

// picEncode: the pixels (w x h, multiples of 8) as a block.
func picEncode(px [][3]int, w, h int) []byte {
	return picEncodeM(px, nil, w, h, picPalettes)
}

// picEncodeM: as picEncode, with a mask (true: transparent; nil: none),
// which becomes colour 0 (a tile all transparent: tile 0), and at most maxPal
// palettes.
func picEncodeM(px [][3]int, clear []bool, w, h, maxPal int) []byte {
	return picEncodeD(px, clear, w, h, maxPal, false)
}

// picEncodeD: as picEncodeM; soft: the dithering's error three quarters,
// at most 40 a colour, and not into a tile of another palette (the boss
// fight's own art, bsx_bossart.go: with few palettes a full error runs
// away into stray dots of another colour).
func picEncodeD(px [][3]int, clear []bool, w, h, maxPal int, soft bool) []byte {
	tw, th := w/8, h/8
	nt := tw * th
	see := func(i int) bool { return clear == nil || !clear[i] }
	tilePx := func(t int) [][3]int {
		out := make([][3]int, 0, 64)
		x0, y0 := t%tw*8, t/tw*8
		for y := 0; y < 8; y++ {
			for x := 0; x < 8; x++ {
				if i := (y0+y)*w + x0 + x; see(i) {
					out = append(out, px[i])
				}
			}
		}
		return out
	}
	np := maxPal
	if nt < np {
		np = nt
	}
	// the tiles in np groups: first by their mean colour, then each to the
	// palette that shows it best, the palettes made again from their tiles
	means := make([][3]int, nt)
	for t := range means {
		var s [3]int
		tp := tilePx(t)
		for _, p := range tp {
			s[0], s[1], s[2] = s[0]+p[0], s[1]+p[1], s[2]+p[2]
		}
		if n := len(tp); n > 0 {
			means[t] = [3]int{s[0] / n, s[1] / n, s[2] / n}
		}
	}
	centres := medianCut(means, np)
	group := make([]int, nt)
	for t, m := range means {
		group[t] = nearest(m, centres)
	}
	var pals [][][3]int
	for round := 0; round < picRounds; round++ {
		pals = make([][][3]int, np)
		for g := range pals {
			var pix [][3]int
			for t := 0; t < nt; t++ {
				if group[t] == g {
					pix = append(pix, tilePx(t)...)
				}
			}
			if len(pix) == 0 {
				pix = append(pix, [3]int{0, 0, 0})
			}
			pals[g] = medianCut(pix, picColors)
		}
		if round == picRounds-1 {
			break
		}
		for t := 0; t < nt; t++ {
			tp := tilePx(t)
			best, bc := 0, math.MaxInt
			for g, pal := range pals {
				c := 0
				for _, p := range tp {
					c += colourDist(p, pal[nearest(p, pal)])
				}
				if c < bc {
					best, bc = g, c
				}
			}
			group[t] = best
		}
	}
	// dither, each pixel with its tile's palette
	work := make([][3]int, len(px))
	copy(work, px)
	idx := make([]byte, len(px))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !see(y*w + x) {
				idx[y*w+x] = 0xFF // colour 0
				continue
			}
			p := work[y*w+x]
			for c := range p {
				p[c] = min(max(p[c], 0), 255)
			}
			pal := pals[group[y/8*tw+x/8]]
			i := nearest(p, pal)
			idx[y*w+x] = byte(i)
			q := pal[i]
			e := [3]int{p[0] - q[0], p[1] - q[1], p[2] - q[2]}
			if soft {
				for c := range e {
					e[c] = min(max(e[c]*3/4, -40), 40)
				}
			}
			add := func(xx, yy, k int) {
				if xx < 0 || xx >= w || yy >= h || !see(yy*w+xx) {
					return
				}
				if soft && group[yy/8*tw+xx/8] != group[y/8*tw+x/8] {
					return
				}
				for c := 0; c < 3; c++ {
					work[yy*w+xx][c] += e[c] * k / 16
				}
			}
			add(x+1, y, 7)
			add(x-1, y+1, 3)
			add(x, y+1, 5)
			add(x+1, y+1, 1)
		}
	}
	// the tiles, identical ones once
	var tiles [][32]byte
	seen := map[[32]byte]int{}
	mp := make([]uint16, nt)
	for t := 0; t < nt; t++ {
		var tile [32]byte
		x0, y0 := t%tw*8, t/tw*8
		for y := 0; y < 8; y++ {
			for x := 0; x < 8; x++ {
				v := idx[(y0+y)*w+x0+x] + 1 // 1-15 (0: transparent)
				bit := byte(0x80 >> x)
				for pl := 0; pl < 4; pl++ {
					if v>>pl&1 != 0 {
						tile[pl>>1*16+y*2+pl&1] |= bit
					}
				}
			}
		}
		if tile == ([32]byte{}) && clear != nil {
			mp[t] = 0 // all transparent: the empty tile 0
			continue
		}
		n, ok := seen[tile]
		if !ok {
			tiles = append(tiles, tile)
			n = len(tiles)
			seen[tile] = n
		}
		mp[t] = uint16(n) | uint16(group[t]+1)<<10
	}
	out := make([]byte, picHead, picHead+np*32+nt*2+len(tiles)*32)
	copy(out, "NPI2")
	out[4], out[5] = byte(tw), byte(th)
	binary.LittleEndian.PutUint16(out[6:], uint16(len(tiles)))
	out[8] = byte(np)
	for i := 16; i < picHead; i++ {
		out[i] = ' '
	}
	for _, pal := range pals {
		out = append(out, 0, 0)
		for i := 0; i < picColors; i++ {
			out = binary.LittleEndian.AppendUint16(out, bgr555(pal[i]))
		}
	}
	for _, m := range mp {
		out = binary.LittleEndian.AppendUint16(out, m)
	}
	for _, t := range tiles {
		out = append(out, t[:]...)
	}
	return out
}

func bgr555(c [3]int) uint16 {
	return uint16(c[0]>>3) | uint16(c[1]>>3)<<5 | uint16(c[2]>>3)<<10
}

func colourDist(p, q [3]int) int {
	dr, dg, db := p[0]-q[0], p[1]-q[1], p[2]-q[2]
	return 3*dr*dr + 4*dg*dg + 2*db*db
}

func nearest(p [3]int, pal [][3]int) int {
	best, bd := 0, math.MaxInt
	for i, q := range pal {
		if d := colourDist(p, q); d < bd {
			best, bd = i, d
		}
	}
	return best
}

// picValid: the block's sizes agree with its length.
func picValid(b []byte) bool {
	if len(b) < picHead || string(b[:4]) != "NPI2" {
		return false
	}
	tw, th, nt, np := int(b[4]), int(b[5]), int(binary.LittleEndian.Uint16(b[6:])), int(b[8])
	return tw >= 1 && tw <= picMaxW && th >= 1 && th <= picMaxH && np >= 1 && np <= picPalettes &&
		nt <= tw*th && len(b) == picHead+np*32+tw*th*2+nt*32
}

// picWithCaption: a copy of the block with its number, the number of
// pictures and the caption (two lines, words wrapped).
func picWithCaption(b []byte, n, count int, caption string) []byte {
	out := append([]byte(nil), b...)
	out[9], out[10] = byte(n), byte(count)
	lines := viewWrap(viewChars(caption), picCapCols)
	for i := 0; i < 2 && i < len(lines); i++ {
		copy(out[16+i*picCapCols:16+(i+1)*picCapCols], lines[i])
	}
	return out
}

// picLines: the caption as the viewer shows it (for the admin page).
func picLines(caption string) string {
	l := viewWrap(string(bsxText(caption, false)), picCapCols)
	if len(l) > 2 {
		l = l[:2]
	}
	return viewUTF8(strings.Join(l, "\n"))
}

// picPNG: a block as the SNES shows it, twice the size (the admin page).
func picPNG(b []byte) ([]byte, error) {
	if !picValid(b) {
		return nil, errors.New("no picture")
	}
	tw, th, np := int(b[4]), int(b[5]), int(b[8])
	pal := make([]color.RGBA, 16*(np+1))
	for i := 16; i < len(pal); i++ {
		v := binary.LittleEndian.Uint16(b[picHead+(i-16)*2:])
		c5 := func(x uint16) uint8 { return uint8(x<<3 | x>>2) }
		pal[i] = color.RGBA{c5(v & 31), c5(v >> 5 & 31), c5(v >> 10 & 31), 255}
	}
	mapAt := picHead + np*32
	tilesAt := mapAt + tw*th*2
	img := image.NewRGBA(image.Rect(0, 0, tw*16, th*16))
	for t := 0; t < tw*th; t++ {
		m := binary.LittleEndian.Uint16(b[mapAt+t*2:])
		n, p := int(m&0x3FF), int(m>>10&7)
		if n == 0 {
			continue
		}
		tile := b[tilesAt+(n-1)*32:]
		for y := 0; y < 8; y++ {
			for x := 0; x < 8; x++ {
				bit := uint(7 - x)
				v := (tile[y*2]>>bit)&1 | ((tile[y*2+1]>>bit)&1)<<1 | ((tile[16+y*2]>>bit)&1)<<2 | ((tile[16+y*2+1]>>bit)&1)<<3
				c := pal[p*16+int(v)]
				px, py := (t%tw*8+x)*2, (t/tw*8+y)*2
				img.SetRGBA(px, py, c)
				img.SetRGBA(px+1, py, c)
				img.SetRGBA(px, py+1, c)
				img.SetRGBA(px+1, py+1, c)
			}
		}
	}
	var buf bytes.Buffer
	err := png.Encode(&buf, img)
	return buf.Bytes(), err
}

// picFromNPIM: an older picture block (one palette, bsx_thumb.go) as a new one.
func picFromNPIM(b []byte) []byte {
	if len(b) < 38 || string(b[:4]) != "NPIM" {
		return nil
	}
	tw, th := int(b[4]), int(b[5])
	nt := tw * th
	if tw < 1 || tw > picMaxW || th < 1 || th > picMaxH || len(b) < 38+nt*32 {
		return nil
	}
	out := make([]byte, picHead)
	copy(out, "NPI2")
	out[4], out[5] = byte(tw), byte(th)
	binary.LittleEndian.PutUint16(out[6:], uint16(nt))
	out[8] = 1
	for i := 16; i < picHead; i++ {
		out[i] = ' '
	}
	out = append(out, b[6:38]...)
	for t := 0; t < nt; t++ {
		out = binary.LittleEndian.AppendUint16(out, uint16(t+1)|1<<10)
	}
	return append(out, b[38:38+nt*32]...)
}
