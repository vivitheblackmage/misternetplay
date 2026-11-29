package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"math"
	"sort"
)

// A scanned page for the reader (ROADMAP 5f, research/tidningar-i-staden.md):
// the reading level (800 pixels wide for a page: 9-point type about 6 pixels
// high) in one palette set (7 palettes of 15 colours, BG1 palettes 1-7) as
// the reader keeps it in PSRAM and scrolls it, the paper made white (tile 0,
// the backdrop), text tiles without dithering, pictures with ordered
// dithering, identical tiles once. A page with more tiles than its share of
// PSRAM is made smaller to fit (Nintendo Power 28, 108 dense pages in
// colour: a middle level beside it made most of them 81-90 tiles wide). The
// overview (the whole page on one screen) is an ordinary picture
// (snesPicture), the zoom out.
//
// The block ("NPS1"), all little-endian:
//
//	0   "NPS1"
//	4   the page's number (from 1), the number of pages (16 bits each)
//	8   0, 0, the width and height in tiles (bytes)
//	12  the tiles (16 bits; ids 1.., tile 0 is the paper and not sent)
//	14  0
//	16  where the map, the tiles' palettes and the tiles start (32 bits each,
//	    from the block's start), 0
//	32  the palettes: 7 x 16 colours (BGR555; colour 0 of each unused)
//	256 the map (width x height tile ids, 16 bits), each tile's palette (1-7,
//	    a byte each, padded to 32), the tiles (32 bytes each, 4bpp; from a
//	    multiple of 32, so that none crosses a 32 KB PSRAM bank) in the order
//	    they are first used, from the page's top
const (
	scanReadW    = 800      // the reading level's width for a page
	scanBudget   = 14 << 15 // a page's block at most: 14 PSRAM banks of 32 KB
	scanHead     = 256
	scanMaxTiles = 0xFFFF
)

type scanLevel struct {
	tw, th int
	ids    []uint16 // per tile position: the tile's id (0: paper)
}

// scanEncodePage: a page's picture as the reader's block (pageNo of pages).
func scanEncodePage(b []byte, pageNo, pages int) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	r := src.Bounds()
	if r.Dx() < 16 || r.Dy() < 16 {
		return nil, errors.New("page too small")
	}
	white := scanWhitePoint(src, r)
	readW := scanReadW
	for try := 0; try < 4; try++ {
		out := scanEncodeAt(src, r, white, readW, pageNo, pages)
		if len(out) <= scanBudget {
			return out, nil
		}
		// smaller by the area it is over, a little more
		readW = int(float64(readW) * math.Sqrt(float64(scanBudget)/float64(len(out))) * 0.97)
		if readW < 320 {
			break
		}
	}
	return nil, errors.New("the page has too much detail for the SNES's memory")
}

// scanWhitePoint: the paper's brightness (the 97th percentile of the
// brightest channel), so that the paper becomes white.
func scanWhitePoint(src image.Image, r image.Rectangle) int {
	var hist [256]int
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y += 4 {
		for x := r.Min.X; x < r.Max.X; x += 4 {
			cr, cg, cb, _ := src.At(x, y).RGBA()
			hist[max(cr, cg, cb)>>8]++
			n++
		}
	}
	k := 0
	for v := 255; v >= 0; v-- {
		k += hist[v]
		if k*100 >= n*3 {
			return max(v, 160)
		}
	}
	return 255
}

// scanEncodeAt: the block with the reading level readW wide.
func scanEncodeAt(src image.Image, r image.Rectangle, white, readW, pageNo, pages int) []byte {
	rw := (readW + 7) / 8 * 8
	rh := min((r.Dy()*rw/r.Dx()+7)/8*8, 255*8)
	levels := [1][][3]int{scanPrepare(scaleBox(src, r, rw, rh), white)}
	sizes := [1][2]int{{rw, rh}}

	// the palettes from the tiles of both levels
	type tileRef struct{ lv, t int }
	var refs []tileRef
	var means [][3]int
	for lv := 0; lv < 1; lv++ {
		w, h := sizes[lv][0], sizes[lv][1]
		for t := 0; t < (w/8)*(h/8); t++ {
			m, paper := scanTileMean(levels[lv], w, t)
			if paper {
				continue
			}
			refs = append(refs, tileRef{lv, t})
			means = append(means, m)
		}
	}
	np := min(picPalettes, max(1, len(refs)))
	pals := make([][][3]int, np)
	group := make([]int, len(refs))
	if len(refs) > 0 {
		centres := medianCut(means, np)
		for i, m := range means {
			group[i] = nearest(m, centres)
		}
		for round := 0; round < 3; round++ {
			for g := range pals {
				var pix [][3]int
				for i, rf := range refs {
					if group[i] == g {
						pix = append(pix, scanTilePx(levels[rf.lv], sizes[rf.lv][0], rf.t, 2)...)
					}
				}
				if len(pix) == 0 {
					pix = [][3]int{{0, 0, 0}}
				}
				pals[g] = medianCut(pix, picColors)
			}
			if round == 2 {
				break
			}
			for i, rf := range refs {
				group[i] = scanBestPalette(scanTilePx(levels[rf.lv], sizes[rf.lv][0], rf.t, 1), pals)
			}
		}
	} else {
		pals[0] = [][3]int{{0, 0, 0}}
	}
	for g := range pals {
		for len(pals[g]) < picColors {
			pals[g] = append(pals[g], [3]int{0, 0, 0})
		}
	}

	// the tiles: text and flat ones nearest, the rest ordered-dithered;
	// identical ones once, numbered as first used
	bayer := [4][4]int{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}
	type key struct {
		px  [32]byte
		pal byte
	}
	ids := map[key]uint16{}
	var tiles [][32]byte
	var tilePal []byte
	var lv [1]scanLevel
	gi := 0
	for l := 0; l < 1; l++ {
		w, h := sizes[l][0], sizes[l][1]
		lv[l] = scanLevel{w / 8, h / 8, make([]uint16, (w/8)*(h/8))}
		for t := 0; t < (w/8)*(h/8); t++ {
			if gi < len(refs) && refs[gi].lv == l && refs[gi].t == t {
				pal := pals[group[gi]]
				px := scanTilePx(levels[l], w, t, 1)
				flat := scanFlat(px)
				var tile [32]byte
				for i, p := range px {
					x, y := i%8, i/8
					if !flat {
						d := (bayer[y&3][x&3] - 8) * 3
						p = [3]int{p[0] + d, p[1] + d, p[2] + d}
					}
					v := byte(nearest(p, pal) + 1)
					bit := byte(0x80 >> x)
					for pl := 0; pl < 4; pl++ {
						if v>>pl&1 != 0 {
							tile[pl>>1*16+y*2+pl&1] |= bit
						}
					}
				}
				k := key{tile, byte(group[gi] + 1)}
				id, ok := ids[k]
				if !ok && len(tiles) < scanMaxTiles {
					tiles = append(tiles, tile)
					tilePal = append(tilePal, k.pal)
					id = uint16(len(tiles))
					ids[k] = id
				}
				lv[l].ids[t] = id
				gi++
			}
		}
	}

	// the block
	out := make([]byte, scanHead)
	copy(out, "NPS1")
	binary.LittleEndian.PutUint16(out[4:], uint16(pageNo))
	binary.LittleEndian.PutUint16(out[6:], uint16(pages))
	out[10], out[11] = byte(lv[0].tw), byte(lv[0].th)
	binary.LittleEndian.PutUint16(out[12:], uint16(len(tiles)))
	for g := 0; g < picPalettes; g++ {
		for i := 0; i < 16; i++ {
			var c uint16
			if g < len(pals) && i > 0 {
				c = bgr555(pals[g][i-1])
			}
			binary.LittleEndian.PutUint16(out[32+g*32+i*2:], c)
		}
	}
	offs := [3]int{}
	offs[0] = len(out)
	for _, id := range lv[0].ids {
		out = binary.LittleEndian.AppendUint16(out, id)
	}
	offs[1] = len(out)
	out = append(out, tilePal...)
	for len(out)%32 != 0 {
		out = append(out, 0)
	}
	offs[2] = len(out)
	for _, t := range tiles {
		out = append(out, t[:]...)
	}
	for i, o := range offs {
		binary.LittleEndian.PutUint32(out[16+4*i:], uint32(o))
	}
	return out
}

// scanPrepare: the pixels with the paper made white (above the white point
// and nearly grey: white) and the rest stretched to it.
func scanPrepare(px [][3]int, white int) [][3]int {
	out := make([][3]int, len(px))
	for i, p := range px {
		hi, lo := max(p[0], p[1], p[2]), min(p[0], p[1], p[2])
		if hi >= white-12 && hi-lo < 40 {
			out[i] = [3]int{255, 255, 255}
			continue
		}
		for c := 0; c < 3; c++ {
			out[i][c] = min(255, p[c]*255/max(white, 1))
		}
	}
	return out
}

// scanTileMean: a tile's mean colour, and whether it is all paper.
func scanTileMean(px [][3]int, w, t int) ([3]int, bool) {
	tw := w / 8
	x0, y0 := t%tw*8, t/tw*8
	var s [3]int
	paper := true
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			p := px[(y0+y)*w+x0+x]
			s[0], s[1], s[2] = s[0]+p[0], s[1]+p[1], s[2]+p[2]
			if p != [3]int{255, 255, 255} {
				paper = false
			}
		}
	}
	return [3]int{s[0] / 64, s[1] / 64, s[2] / 64}, paper
}

// scanTilePx: a tile's 64 pixels (every step-th, for the palettes' rounds).
func scanTilePx(px [][3]int, w, t, step int) [][3]int {
	tw := w / 8
	x0, y0 := t%tw*8, t/tw*8
	out := make([][3]int, 0, 64/step/step+1)
	for y := 0; y < 8; y += step {
		for x := 0; x < 8; x += step {
			out = append(out, px[(y0+y)*w+x0+x])
		}
	}
	return out
}

// scanFlat: a tile of text or one colour (few distinct colours, or two
// clear groups): no dithering, so that type stays sharp.
func scanFlat(px [][3]int) bool {
	seen := map[[3]int]bool{}
	for _, p := range px {
		seen[[3]int{p[0] >> 4, p[1] >> 4, p[2] >> 4}] = true
		if len(seen) > 6 {
			break
		}
	}
	if len(seen) <= 6 {
		return true
	}
	// mostly near white or near dark: type, anti-aliased
	n := 0
	for _, p := range px {
		l := (p[0]*3 + p[1]*6 + p[2]) / 10
		if l > 215 || l < 70 {
			n++
		}
	}
	return n*100 >= len(px)*80
}

func scanBestPalette(px [][3]int, pals [][][3]int) int {
	best, bc := 0, math.MaxInt
	for g, pal := range pals {
		c := 0
		for _, p := range px {
			c += colourDist(p, pal[nearest(p, pal)])
			if c >= bc {
				break
			}
		}
		if c < bc {
			best, bc = g, c
		}
	}
	return best
}

// scanParse: a block's level (tests, the admin's preview) and its tiles'
// count; false when it is not one.
func scanParse(b []byte) (read scanLevel, tiles int, ok bool) {
	if len(b) < scanHead || string(b[:4]) != "NPS1" {
		return
	}
	read.tw, read.th = int(b[10]), int(b[11])
	tiles = int(binary.LittleEndian.Uint16(b[12:]))
	var offs [3]int
	for i := range offs {
		offs[i] = int(binary.LittleEndian.Uint32(b[16+4*i:]))
	}
	if offs[0] != scanHead || offs[1] != offs[0]+read.tw*read.th*2 || offs[2] != (offs[1]+tiles+31)&^31 || len(b) != offs[2]+tiles*32 {
		return
	}
	read.ids = make([]uint16, read.tw*read.th)
	next := uint16(1)
	for i := range read.ids {
		id := binary.LittleEndian.Uint16(b[offs[0]+2*i:])
		read.ids[i] = id
		if id == next {
			next++
		} else if id > next {
			return // (not in the order first used)
		}
	}
	for _, p := range b[offs[1] : offs[1]+tiles] {
		if p < 1 || p > picPalettes {
			return
		}
	}
	ok = int(next)-1 == tiles
	return
}

// scanSortPages: page files in their order (0001.jpg ...).
func scanSortPages(names []string) {
	sort.Slice(names, func(i, j int) bool { return natLess(names[i], names[j]) })
}

// scanRender: a block as the SNES shows it (the admin's preview; tests):
// the reading level, the paper white.
func scanRender(b []byte) (image.Image, bool) {
	read, tiles, ok := scanParse(b)
	if !ok {
		return nil, false
	}
	offs := [3]int{}
	for i := range offs {
		offs[i] = int(binary.LittleEndian.Uint32(b[16+4*i:]))
	}
	var pal [8][16]color.RGBA
	for g := 0; g < picPalettes; g++ {
		for i := 0; i < 16; i++ {
			c := binary.LittleEndian.Uint16(b[32+g*32+i*2:])
			r, gg, bb := uint8(c&31), uint8(c>>5&31), uint8(c>>10&31)
			pal[g+1][i] = color.RGBA{r<<3 | r>>2, gg<<3 | gg>>2, bb<<3 | bb>>2, 255}
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, read.tw*8, read.th*8))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	for t, id := range read.ids {
		if id == 0 {
			continue
		}
		p := int(b[offs[1]+int(id)-1])
		tile := b[offs[2]+(int(id)-1)*32:]
		x0, y0 := t%read.tw*8, t/read.tw*8
		for y := 0; y < 8; y++ {
			for x := 0; x < 8; x++ {
				bit := byte(0x80 >> x)
				v := 0
				for pl := 0; pl < 4; pl++ {
					if tile[pl>>1*16+y*2+pl&1]&bit != 0 {
						v |= 1 << pl
					}
				}
				if v != 0 {
					img.SetRGBA(x0+x, y0+y, pal[p][v])
				}
			}
		}
	}
	_ = tiles
	return img, true
}
