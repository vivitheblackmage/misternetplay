package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Own art for the boss fight (the user 2026-11-28: "extrahera spritsen så man
// kan finjustera dom manuellt, eller tom kunna välja egna sprites för bossen
// i admin panelen", "och egen bakgrund, men måste så klart förhållas till
// snes upplösning och färger"): the boss's two frames and the battlefield out
// as PNG (as the SNES shows them), and in again from PNG, made to what the
// SNES and the fight program can show.
//
// The boss ("NPF1"): idle and attack, each an "NPI2" of at most 200 x 136
// with 4 palettes of 15 colours, both frames' tiles 511 at most together.
// The battlefield ("NPS1", bsxview/battle_art.py): 256 x 144 (BG2's rows
// 0-17) in palettes 5-6, then the marble behind the windows (rows 18-27,
// palette 7, kept as drawn), 512 tiles at most in all, and the light's pulse
// (8 steps of palettes 5-6; none for an own battlefield).

const (
	bossTilesMax  = 511 // both frames' tiles in BG1's VRAM
	sceneTilesMax = 512 // BG2's tiles
	sceneW        = 256
	sceneH        = 144 // the battlefield, rows 0-17
	sceneRows     = 28  // with the marble
)

// spritePNG: an "NPI2" (a boss's frame) at its own size, colour 0 clear.
func spritePNG(b []byte) ([]byte, error) {
	if !picValid(b) {
		return nil, errors.New("no picture")
	}
	tw, th, np := int(b[4]), int(b[5]), int(b[8])
	mapAt := picHead + np*32
	tilesAt := mapAt + tw*th*2
	img := image.NewNRGBA(image.Rect(0, 0, tw*8, th*8))
	for t := 0; t < tw*th; t++ {
		m := binary.LittleEndian.Uint16(b[mapAt+t*2:])
		n, p := int(m&0x3FF), int(m>>10&7)
		if n == 0 || p < 1 || p > np || tilesAt+n*32 > len(b) {
			continue
		}
		tile := b[tilesAt+(n-1)*32:]
		for y := 0; y < 8; y++ {
			for x := 0; x < 8; x++ {
				v := tilePixel(tile, x, y)
				if v == 0 {
					continue
				}
				w := binary.LittleEndian.Uint16(b[picHead+(p-1)*32+v*2:])
				img.SetNRGBA(t%tw*8+x, t/tw*8+y, rgb555(w))
			}
		}
	}
	var buf bytes.Buffer
	err := png.Encode(&buf, img)
	return buf.Bytes(), err
}

func tilePixel(tile []byte, x, y int) int {
	bit := uint(7 - x)
	return int((tile[y*2]>>bit)&1 | ((tile[y*2+1]>>bit)&1)<<1 | ((tile[16+y*2]>>bit)&1)<<2 | ((tile[16+y*2+1]>>bit)&1)<<3)
}

func rgb555(w uint16) color.NRGBA {
	c5 := func(x uint16) uint8 { return uint8(x<<3 | x>>2) }
	return color.NRGBA{c5(w & 31), c5(w >> 5 & 31), c5(w >> 10 & 31), 255}
}

// bossFramesFrom: an "NPF1" from an idle picture and an attack one (nil: one
// frame): both cut to what either shows and scaled alike, so the attack
// stays where it was against the idle; a transparent background stays clear
// (an opaque picture: all of it); each frame 4 palettes; made smaller, a
// tenth at a time, until both frames' tiles fit 511.
func bossFramesFrom(idle, attack []byte) ([]byte, error) {
	var srcs []image.Image
	for _, b := range [][]byte{idle, attack} {
		if len(b) == 0 {
			continue
		}
		img, _, err := image.Decode(bytes.NewReader(b))
		if err != nil {
			return nil, fmt.Errorf("not a picture (PNG): %v", err)
		}
		srcs = append(srcs, img)
	}
	if len(srcs) == 0 {
		return nil, errors.New("no picture")
	}
	// the canvas as it is when it fits (a frame exported here keeps its
	// place), else what either shows (alpha at least half), made to fit
	canvas := image.Rectangle{}
	for _, s := range srcs {
		canvas = canvas.Union(image.Rect(0, 0, s.Bounds().Dx(), s.Bounds().Dy()))
	}
	if canvas.Dx() <= bossFightW && canvas.Dy() <= bossFightH && canvas.Dx() >= 8 && canvas.Dy() >= 8 {
		w, h := (canvas.Dx()+7)/8*8, (canvas.Dy()+7)/8*8
		var frames [][]byte
		total := 0
		for _, s := range srcs {
			px, clear := sampleArea(s, image.Rect(0, 0, w, h), w, h)
			f := encodeFit(px, clear, w, h, bossFightPal)
			frames = append(frames, f)
			total += int(binary.LittleEndian.Uint16(f[6:]))
		}
		if total <= bossTilesMax {
			return npf1(frames), nil
		}
	}
	r := image.Rectangle{}
	opaque := true
	for _, s := range srcs {
		bd := s.Bounds()
		for y := bd.Min.Y; y < bd.Max.Y; y++ {
			for x := bd.Min.X; x < bd.Max.X; x++ {
				if _, _, _, a := s.At(x, y).RGBA(); a >= 0x8000 {
					r = r.Union(image.Rect(x-bd.Min.X, y-bd.Min.Y, x-bd.Min.X+1, y-bd.Min.Y+1))
				} else {
					opaque = false
				}
			}
		}
	}
	if r.Dx() < 8 || r.Dy() < 8 {
		return nil, errors.New("the picture shows too little (8 x 8 at least)")
	}
	w, h := bossFightW, r.Dy()*bossFightW/r.Dx()
	if h > bossFightH {
		w, h = r.Dx()*bossFightH/r.Dy(), bossFightH
	}
	for scale := 1.0; ; scale *= 0.9 {
		fw, fh := max((int(float64(w)*scale)+4)/8*8, 8), max((int(float64(h)*scale)+4)/8*8, 8)
		var frames [][]byte
		total := 0
		for _, s := range srcs {
			px, clear := sampleArea(s, r, fw, fh)
			if opaque {
				clear = nil
			}
			f := encodeFit(px, clear, fw, fh, bossFightPal)
			frames = append(frames, f)
			total += int(binary.LittleEndian.Uint16(f[6:]))
		}
		if total <= bossTilesMax || fw <= 32 {
			if total > bossTilesMax {
				return nil, fmt.Errorf("too much detail for the SNES: %d tiles (%d at most)", total, bossTilesMax)
			}
			return npf1(frames), nil
		}
	}
}

// npf1: frames ("NPI2") as an "NPF1"
func npf1(frames [][]byte) []byte {
	out := make([]byte, 16)
	copy(out, "NPF1")
	out[4] = byte(len(frames))
	at := 16
	for i, f := range frames {
		binary.LittleEndian.PutUint16(out[6+i*2:], uint16(at))
		at += len(f)
	}
	for _, f := range frames {
		out = append(out, f...)
	}
	return out
}

// sampleArea: area r of src (relative to its bounds) as w x h pixels, each
// the mean of what it covers; clear where less than half of it shows.
func sampleArea(src image.Image, r image.Rectangle, w, h int) ([][3]int, []bool) {
	bd := src.Bounds()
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
					all++
					if !image.Pt(xx+bd.Min.X, yy+bd.Min.Y).In(bd) {
						continue
					}
					cr, cg, cb, a := src.At(xx+bd.Min.X, yy+bd.Min.Y).RGBA()
					if a < 0x8000 {
						continue
					}
					s[0] += int(cr * 0xFFFF / a >> 8)
					s[1] += int(cg * 0xFFFF / a >> 8)
					s[2] += int(cb * 0xFFFF / a >> 8)
					n++
				}
			}
			if n*2 < all || n == 0 {
				clear[y*w+x] = true
				continue
			}
			px[y*w+x] = [3]int{s[0] / n, s[1] / n, s[2] / n}
		}
	}
	return px, clear
}

// The "NPS1" head: "NPS1", tiles, the map's, palettes' and pulse's offsets,
// the pulse's steps, the stars' offset (0: none; 16-bit each). The stars
// (the starfield, bsxview/space_scene.py; battle.s pstars): their tiles (at
// most 64, 2 bpp, BG3 from tile 256), bands (1-24), the tiles, their map (15
// rows x 32: BG3's rows 3-17, behind all), each band's lines and speed.
type sceneHead struct{ tiles, mapAt, palAt, pulseAt, steps, starsAt int }

// starColours: BG3's palettes 0-3 (the fight's text: fixed), colours 1-3.
var starColours = [4][3]uint16{{0x7FFF, 0x0C43, 0x5214}, {0x137F, 0x0C43, 0x7D88}, {0x5AB5, 0x0C43, 0x5214}, {0x14DF, 0x0C43, 0x7D88}}

// starsValid: a scene's stars block, whole and within the program's limits.
func starsValid(s []byte) bool {
	if len(s) < 4 {
		return false
	}
	nt, nb := int(binary.LittleEndian.Uint16(s)), int(binary.LittleEndian.Uint16(s[2:]))
	if nt < 1 || nt > 64 || nb < 1 || nb > 24 || len(s) != 4+nt*16+15*64+nb*4 {
		return false
	}
	for i := 0; i < 15*32; i++ {
		if n := int(binary.LittleEndian.Uint16(s[4+nt*16+i*2:]) & 0x3FF); n < 256 || n >= 256+nt {
			return false
		}
	}
	lines := 0
	for k := 0; k < nb; k++ {
		l := int(binary.LittleEndian.Uint16(s[4+nt*16+15*64+k*4:]))
		if l < 1 || l > 120 {
			return false
		}
		lines += l
	}
	return lines == 120
}

// starPixel: the stars' colour at x, y of the battlefield (lines 24-143),
// unscrolled; false where they are clear.
func starPixel(s []byte, x, y int) (color.NRGBA, bool) {
	if y < 24 || y >= sceneH {
		return color.NRGBA{}, false
	}
	nt := int(binary.LittleEndian.Uint16(s))
	m := binary.LittleEndian.Uint16(s[4+nt*16+((y-24)/8*32+x/8)*2:])
	n, p := int(m&0x3FF)-256, int(m>>10&3)
	sx, sy := x%8, y%8
	if m&0x4000 != 0 {
		sx = 7 - sx
	}
	if m&0x8000 != 0 {
		sy = 7 - sy
	}
	t := s[4+n*16:]
	bit := uint(7 - sx)
	v := int(t[sy*2]>>bit&1 | (t[sy*2+1]>>bit&1)<<1)
	if v == 0 {
		return color.NRGBA{}, false
	}
	return rgb555(starColours[p][v-1]), true
}

func sceneParse(b []byte) (sceneHead, bool) {
	if len(b) < 16 || string(b[:4]) != "NPS1" {
		return sceneHead{}, false
	}
	u := func(i int) int { return int(binary.LittleEndian.Uint16(b[i:])) }
	h := sceneHead{u(4), u(6), u(8), u(10), u(12), u(14)}
	end := h.pulseAt + h.steps*2*32
	ok := h.tiles > 0 && h.tiles <= sceneTilesMax && h.mapAt == 16+h.tiles*32 && h.palAt == h.mapAt+sceneRows*32*2 &&
		h.pulseAt == h.palAt+3*32 && h.steps > 0 && h.steps <= 16 && len(b) >= end &&
		(h.starsAt == 0 && len(b) == end || h.starsAt == end && starsValid(b[end:]))
	return h, ok
}

func sceneValid(b []byte) bool { _, ok := sceneParse(b); return ok }

// scenePNG: the battlefield (rows 0-17) of an "NPS1" as a PNG, 256 x 144.
func scenePNG(b []byte) ([]byte, error) {
	h, ok := sceneParse(b)
	if !ok {
		return nil, errors.New("no battlefield")
	}
	img := image.NewNRGBA(image.Rect(0, 0, sceneW, sceneH))
	for ty := 0; ty < sceneH/8; ty++ {
		for tx := 0; tx < 32; tx++ {
			m := binary.LittleEndian.Uint16(b[h.mapAt+(ty*32+tx)*2:])
			n, p, hf, vf := int(m&0x3FF), int(m>>10&7), m&0x4000 != 0, m&0x8000 != 0
			if n >= h.tiles || p < 5 || p > 7 {
				continue
			}
			tile := b[16+n*32:]
			for y := 0; y < 8; y++ {
				for x := 0; x < 8; x++ {
					sx, sy := x, y
					if hf {
						sx = 7 - x
					}
					if vf {
						sy = 7 - y
					}
					v := tilePixel(tile, sx, sy)
					if v == 0 && h.starsAt > 0 { // the stars behind (as they start)
						if c, ok := starPixel(b[h.starsAt:], tx*8+x, ty*8+y); ok {
							img.SetNRGBA(tx*8+x, ty*8+y, c)
							continue
						}
					}
					w := binary.LittleEndian.Uint16(b[h.palAt+(p-5)*32+v*2:])
					img.SetNRGBA(tx*8+x, ty*8+y, rgb555(w))
				}
			}
		}
	}
	var buf bytes.Buffer
	err := png.Encode(&buf, img)
	return buf.Bytes(), err
}

// sceneFrom: an "NPS1" from a picture: the battlefield 256 x 144 (the
// picture fills it, what sticks out at the sides or the top and bottom
// cut), 2 palettes of 15 colours, a palette per tile; its tiles, then the
// marble's as base has them (the default scene's rows 18-27), at most 512:
// the battlefield's most alike tiles merged until they fit; no light pulse
// (8 steps of its own palettes).
func sceneFrom(b []byte, base []byte) ([]byte, error) {
	bh, ok := sceneParse(base)
	if !ok {
		return nil, errors.New("no scene to take the marble from")
	}
	// the marble's tiles (as base has them), numbered from 0
	var mt marbleParts
	marbleOf := map[int]int{}
	mt.mp = make([]uint16, 32*10)
	for i := range mt.mp {
		m := binary.LittleEndian.Uint16(base[bh.mapAt+(18*32+i)*2:])
		n := int(m & 0x3FF)
		k, seen := marbleOf[n]
		if !seen {
			k = len(mt.tiles)
			marbleOf[n] = k
			mt.tiles = append(mt.tiles, base[16+n*32:16+n*32+32])
		}
		mt.mp[i] = uint16(k) | m&^0x3FF
	}
	mt.pal = base[bh.palAt+64 : bh.palAt+96]
	return sceneMake(b, mt, false)
}

// marbleParts: the marble under the windows: its tiles, its map (rows
// 18-27, tile numbers from 0) and its palette (7: 16 words)
type marbleParts struct {
	tiles [][]byte
	mp    []uint16
	pal   []byte
}

// sceneMake: as sceneFrom with the marble given; pulse: the light's pulse
// as battle_art.py makes it (the warm bright colours of palettes 5-6
// brighter, 8 steps; the drawn battlefield), else none.
func sceneMake(b []byte, mt marbleParts, pulse bool) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("not a picture: %v", err)
	}
	bd := src.Bounds()
	if bd.Dx() < 32 || bd.Dy() < 18 {
		return nil, errors.New("the picture is too small")
	}
	// fill 256 x 144: the area of the picture with that shape, in its middle
	r := image.Rect(0, 0, bd.Dx(), bd.Dy())
	if bd.Dx()*sceneH > bd.Dy()*sceneW { // wider: cut the sides
		w := bd.Dy() * sceneW / sceneH
		r.Min.X, r.Max.X = (bd.Dx()-w)/2, (bd.Dx()-w)/2+w
	} else {
		h := bd.Dx() * sceneH / sceneW
		r.Min.Y, r.Max.Y = (bd.Dy()-h)/2, (bd.Dy()-h)/2+h
	}
	if bd.Dx() == sceneW && bd.Dy() == sceneH {
		r = image.Rect(0, 0, sceneW, sceneH)
	}
	px, _ := sampleArea(src, r, sceneW, sceneH)
	pic := encodeFit(px, nil, sceneW, sceneH, 2)
	np := int(pic[8])
	mapAt := picHead + np*32
	tilesAt := mapAt + 32*18*2
	nt := int(binary.LittleEndian.Uint16(pic[6:]))
	tiles := make([][]byte, nt+1)
	tiles[0] = make([]byte, 32) // (an empty tile: colour 0)
	for i := 1; i <= nt; i++ {
		tiles[i] = pic[tilesAt+(i-1)*32 : tilesAt+i*32]
	}
	mp := make([]int, 32*18)
	for i := range mp {
		mp[i] = int(binary.LittleEndian.Uint16(pic[mapAt+i*2:]))
	}
	// a tile that is another mirrored: that one, flipped (as the drawn
	// battlefield's left half)
	canon := map[string]int{}
	for i := 1; i < len(tiles); i++ {
		t := tiles[i]
		if j, ok := canon[string(flipH(t))]; ok && string(flipH(t)) != string(t) {
			for k, m := range mp {
				if m&0x3FF == i {
					mp[k] = j | m&^0x3FF | 1<<16 // (the flip, above the map's 16 bits)
				}
			}
			continue
		}
		if _, ok := canon[string(t)]; !ok {
			canon[string(t)] = i
		}
	}
	marble, marbleMap := mt.tiles, mt.mp
	// what each place shows (tile, palette, mirrored), merged while the
	// tiles are too many
	looks, at := sceneLooks(mp)
	cols := make([][64][3]int, len(looks))
	for i, l := range looks {
		for y := 0; y < 8; y++ {
			for x := 0; x < 8; x++ {
				sx := x
				if l.flip {
					sx = 7 - x
				}
				v := tilePixel(tiles[l.n], sx, y)
				w := binary.LittleEndian.Uint16(pic[picHead+(l.pal-1)*32+v*2:])
				c := rgb555(w)
				cols[i][y*8+x] = [3]int{int(c.R), int(c.G), int(c.B)}
			}
		}
	}
	into := mergeLooks(looks, at, cols, sceneTilesMax-len(marble))
	// renumber: the battlefield's tiles from 0, then the marble's
	var out [][]byte
	num := map[int]int{}
	field := make([]uint16, len(mp))
	for i := range mp {
		l := looks[into[at[i]]]
		k, seen := num[l.n]
		if !seen {
			k = len(out)
			num[l.n] = k
			out = append(out, tiles[l.n])
		}
		field[i] = uint16(k) | uint16(4+l.pal)<<10
		if l.flip {
			field[i] |= 0x4000
		}
	}
	first := len(out)
	out = append(out, marble...)
	if len(out) > sceneTilesMax {
		return nil, fmt.Errorf("too many tiles: %d (%d at most)", len(out), sceneTilesMax)
	}
	res := make([]byte, 16)
	copy(res, "NPS1")
	mapOff := 16 + len(out)*32
	palOff := mapOff + sceneRows*32*2
	pulseOff := palOff + 3*32
	for i, v := range []int{len(out), mapOff, palOff, pulseOff, 8} {
		binary.LittleEndian.PutUint16(res[4+i*2:], uint16(v))
	}
	for _, t := range out {
		res = append(res, t...)
	}
	for _, m := range field {
		res = binary.LittleEndian.AppendUint16(res, m)
	}
	for _, m := range marbleMap {
		res = binary.LittleEndian.AppendUint16(res, m+uint16(first))
	}
	pals := make([]byte, 64) // palettes 5-6 (one of two unused: black)
	copy(pals, pic[picHead:picHead+np*32])
	res = append(res, pals...)
	res = append(res, mt.pal...) // palette 7: the marble's
	for k := 0; k < 8; k++ {
		if !pulse {
			res = append(res, pals...)
			continue
		}
		a := 0.5 - 0.5*math.Cos(2*math.Pi*float64(k)/8) // 0 .. 1 .. 0
		for i := 0; i < 32; i++ {
			w := binary.LittleEndian.Uint16(pals[i*2:])
			if i%16 != 0 {
				c := rgb555(w)
				r, g, bl := int(c.R), int(c.G), int(c.B)
				if r > 150 && r >= bl && r+g > 300 {
					t := 0.30 * a
					up := func(v int) int { return int(float64(v) + float64(255-v)*t) }
					w = bgr555([3]int{up(r), up(g), up(bl)})
				}
			}
			res = binary.LittleEndian.AppendUint16(res, w)
		}
	}
	return res, nil
}

type sceneLook struct {
	n, pal int
	flip   bool
}

// sceneLooks: the looks the map uses (its 16 bits: tile, palette; bit 16:
// mirrored) and each place's.
func sceneLooks(mp []int) ([]sceneLook, []int) {
	var looks []sceneLook
	of := map[sceneLook]int{}
	at := make([]int, len(mp))
	for i, m := range mp {
		l := sceneLook{m & 0x3FF, max(m>>10&7, 1), m>>16&1 != 0}
		k, ok := of[l]
		if !ok {
			k = len(looks)
			of[l] = k
			looks = append(looks, l)
		}
		at[i] = k
	}
	return looks, at
}

// mergeLooks: the looks merged, the least seen difference first (the
// colours' squared distance times the places that change), until their
// tiles are at most budget; into[look] = the look shown in its place.
func mergeLooks(looks []sceneLook, at []int, cols [][64][3]int, budget int) []int {
	into := make([]int, len(looks))
	uses := make([]int, len(looks))
	tileUse := map[int]int{}
	for i, l := range looks {
		into[i] = i
		tileUse[l.n]++
	}
	for _, k := range at {
		uses[k]++
	}
	if len(tileUse) <= budget {
		return into
	}
	diff := func(a, b int) int {
		d := 0
		for k := 0; k < 64; k++ {
			for c := 0; c < 3; c++ {
				e := cols[a][k][c] - cols[b][k][c]
				d += e * e
			}
		}
		return d
	}
	alive := map[int]bool{}
	for i := range looks {
		alive[i] = true
	}
	near, dist := make([]int, len(looks)), make([]int, len(looks))
	find := func(i int) {
		near[i], dist[i] = -1, math.MaxInt
		for j := range alive {
			if j != i {
				if d := diff(i, j); d < dist[i] || d == dist[i] && j < near[i] {
					near[i], dist[i] = j, d
				}
			}
		}
	}
	for i := range alive {
		find(i)
	}
	for len(tileUse) > budget && len(alive) > 1 {
		// a look whose tile only it uses (merging it frees a tile), the cheapest
		gone, cost := -1, math.MaxInt
		for i := range alive {
			if tileUse[looks[i].n] != 1 || near[i] < 0 {
				continue
			}
			if c := dist[i] * uses[i]; c < cost || c == cost && i < gone {
				gone, cost = i, c
			}
		}
		if gone < 0 {
			break
		}
		keep := near[gone]
		delete(alive, gone)
		delete(tileUse, looks[gone].n)
		uses[keep] += uses[gone]
		for i := range into {
			if into[i] == gone {
				into[i] = keep
			}
		}
		for i := range alive {
			if near[i] == gone {
				find(i)
			}
		}
	}
	return into
}

// The boss's own battlefield (bsx/boss.s.bin), for every boss until it is
// set back; none: the drawn one.
func (b *boss) scenePath() string { return filepath.Join(b.dir, "boss.s.bin") }

// scene: the battlefield the fight shows (its own, else the built-in one
// picked: the drawn Heavenly Core or the starfield).
func (b *boss) scene() []byte {
	e, _, _ := b.snapshot()
	return b.sceneFor(e)
}

// sceneFor: the battlefield of boss e's fight (nil: none in town): an own
// one, else the built-in one picked; the default each boss's own arena
// (bossArena), the Heavenly Core for a boss without one.
func (b *boss) sceneFor(e *bossEvent) []byte {
	if raw, err := os.ReadFile(b.scenePath()); err == nil && sceneValid(raw) {
		return raw
	}
	switch b.sceneKind() {
	case "space":
		if s := artFile("scene_space.bin"); sceneValid(s) {
			return s
		}
	case "":
		if a := b.bossArena(e); a != "" {
			if s := artFile("scene_" + a + ".bin"); sceneValid(s) {
				return s
			}
		}
	}
	return artFile("scene.bin")
}

// bossArena: the drawn arena of boss e (the user 2026-11-29: "2 nya arena
// bilder ... använda dom på bossarna"; bsxview/arena_scene.py): the
// seraph's ruined temple in the clouds, the abyssal's sunken temple; by its
// look, else its mechanics, an own boss by its look or its base; "" none.
func (b *boss) bossArena(e *bossEvent) string {
	if e == nil {
		return ""
	}
	pick := func(k string) string {
		if k == "seraph" || k == "abyssal" {
			return k
		}
		return ""
	}
	own := func(key string) string {
		if o, ok := b.own(key); ok {
			if a := pick(o.Look); a != "" {
				return a
			}
			return pick(o.Base)
		}
		return ""
	}
	if a := pick(e.Art); a != "" {
		return a
	}
	if k, ok := strings.CutPrefix(e.Art, "own:"); ok {
		return own(k)
	}
	if a := pick(e.Mech); a != "" {
		return a
	}
	if e.Def != nil && strings.HasPrefix(e.Def.Key, "own") {
		return own(e.Def.Key)
	}
	return ""
}

// The built-in battlefields (the user 2026-11-28: "gör alternativ så ser vi
// sen vad som blir bäst"): "" each boss's own arena (the Heavenly Core for
// one without), "core" the drawn Heavenly Core, "space" the starfield
// (bsxview/space_scene.py). An own one comes before them.
var sceneKinds = []struct{ Key, Label string }{
	{"", "Each boss's own arena"},
	{"core", "Heavenly Core (golden light)"},
	{"space", "Starfield (space)"},
}

func (b *boss) sceneKindPath() string { return filepath.Join(b.dir, "boss.s.kind") }

// sceneKind: the built-in battlefield picked ("", "core" or "space").
func (b *boss) sceneKind() string {
	raw, _ := os.ReadFile(b.sceneKindPath())
	switch k := strings.TrimSpace(string(raw)); k {
	case "core", "space":
		return k
	}
	return ""
}

// setSceneKind: the built-in battlefield for every boss and the arena.
func (b *boss) setSceneKind(k string) error {
	switch k {
	case "":
		if err := os.Remove(b.sceneKindPath()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	case "core", "space":
		os.MkdirAll(b.dir, dirPerm)
		return writeAtomic(b.sceneKindPath(), []byte(k+"\n"), 0o644)
	}
	return fmt.Errorf("No such battlefield: %s.", k)
}

// ownScene: an own battlefield is set.
func (b *boss) ownScene() bool {
	raw, err := os.ReadFile(b.scenePath())
	return err == nil && sceneValid(raw)
}

// setScene: an own battlefield from a picture (nil: the drawn one again).
func (b *boss) setScene(pic []byte) error {
	if len(pic) == 0 {
		err := os.Remove(b.scenePath())
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	s, err := sceneFrom(pic, artFile("scene.bin"))
	if err != nil {
		return err
	}
	os.MkdirAll(b.dir, dirPerm)
	return writeAtomic(b.scenePath(), s, 0o644)
}

// setSprites: the boss's own frames from pictures (attack nil: one frame);
// its look its own from now on.
func (b *boss) setSprites(idle, attack []byte) error {
	f, err := bossFramesFrom(idle, attack)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Ev == nil {
		return errors.New("There is no boss.")
	}
	os.MkdirAll(b.dir, dirPerm)
	if err := writeAtomic(b.fightPath(), f, 0o644); err != nil {
		return err
	}
	b.Ev.Art = ""
	b.keepStage()
	return b.save()
}

// picEncodeExact: the pixels as they are, when they already fit the SNES:
// each tile at most 15 colours and the tiles' colours shared out among at
// most maxPal palettes of 15 (a picture exported here and touched up keeps
// every pixel); false when they do not (picEncodeM makes them fit).
func picEncodeExact(px [][3]int, clear []bool, w, h, maxPal int) ([]byte, bool) {
	tw, th := w/8, h/8
	nt := tw * th
	sets := make([]map[[3]int]bool, nt)
	for t := 0; t < nt; t++ {
		s := map[[3]int]bool{}
		x0, y0 := t%tw*8, t/tw*8
		for y := 0; y < 8; y++ {
			for x := 0; x < 8; x++ {
				i := (y0+y)*w + x0 + x
				if clear != nil && clear[i] {
					continue
				}
				s[px[i]] = true
			}
		}
		if len(s) > picColors {
			return nil, false
		}
		sets[t] = s
	}
	// the tiles with the most colours first, each into the palette it adds least to
	order := make([]int, nt)
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return len(sets[order[a]]) > len(sets[order[b]]) })
	var pals []map[[3]int]bool
	group := make([]int, nt)
	for _, t := range order {
		best, add := -1, picColors+1
		for p, pal := range pals {
			n := 0
			for c := range sets[t] {
				if !pal[c] {
					n++
				}
			}
			if len(pal)+n <= picColors && n < add {
				best, add = p, n
			}
		}
		if best < 0 {
			if len(pals) == maxPal {
				return nil, false
			}
			pals = append(pals, map[[3]int]bool{})
			best = len(pals) - 1
		}
		for c := range sets[t] {
			pals[best][c] = true
		}
		group[t] = best
	}
	if len(pals) == 0 {
		pals = append(pals, map[[3]int]bool{})
	}
	lists := make([][][3]int, len(pals))
	index := make([]map[[3]int]int, len(pals))
	for p, pal := range pals {
		for c := range pal {
			lists[p] = append(lists[p], c)
		}
		sort.Slice(lists[p], func(a, b int) bool { return bgr555(lists[p][a]) < bgr555(lists[p][b]) })
		index[p] = map[[3]int]int{}
		for i, c := range lists[p] {
			index[p][c] = i + 1
		}
	}
	var tiles [][32]byte
	seen := map[[32]byte]int{}
	mp := make([]uint16, nt)
	for t := 0; t < nt; t++ {
		var tile [32]byte
		x0, y0 := t%tw*8, t/tw*8
		empty := true
		for y := 0; y < 8; y++ {
			for x := 0; x < 8; x++ {
				i := (y0+y)*w + x0 + x
				if clear != nil && clear[i] {
					continue
				}
				empty = false
				v := index[group[t]][px[i]]
				bit := byte(0x80 >> x)
				for pl := 0; pl < 4; pl++ {
					if v>>pl&1 != 0 {
						tile[pl>>1*16+y*2+pl&1] |= bit
					}
				}
			}
		}
		if empty && clear != nil {
			continue // (the empty tile 0)
		}
		n, ok := seen[tile]
		if !ok {
			tiles = append(tiles, tile)
			n = len(tiles)
			seen[tile] = n
		}
		mp[t] = uint16(n) | uint16(group[t]+1)<<10
	}
	out := make([]byte, picHead, picHead+len(pals)*32+nt*2+len(tiles)*32)
	copy(out, "NPI2")
	out[4], out[5] = byte(tw), byte(th)
	binary.LittleEndian.PutUint16(out[6:], uint16(len(tiles)))
	out[8] = byte(len(pals))
	for i := 16; i < picHead; i++ {
		out[i] = ' '
	}
	for _, l := range lists {
		out = append(out, 0, 0)
		for i := 0; i < picColors; i++ {
			var c [3]int
			if i < len(l) {
				c = l[i]
			}
			out = binary.LittleEndian.AppendUint16(out, bgr555(c))
		}
	}
	for _, m := range mp {
		out = binary.LittleEndian.AppendUint16(out, m)
	}
	for _, t := range tiles {
		out = append(out, t[:]...)
	}
	return out, true
}

// encodeFit: exactly when the pixels fit, else made to fit.
func encodeFit(px [][3]int, clear []bool, w, h, maxPal int) []byte {
	if b, ok := picEncodeExact(px, clear, w, h, maxPal); ok {
		return b
	}
	return picEncodeD(px, clear, w, h, maxPal, true)
}

// flipH: a 4bpp tile mirrored left to right
func flipH(t []byte) []byte {
	out := make([]byte, 32)
	for i, v := range t {
		var r byte
		for k := 0; k < 8; k++ {
			if v>>k&1 != 0 {
				r |= 0x80 >> k
			}
		}
		out[i] = r
	}
	return out
}

// curFrames: the boss's frames in its fight now (none: the seraph's).
func (b *boss) curFrames() []byte {
	b.mu.Lock()
	e := b.Ev
	b.mu.Unlock()
	if e == nil {
		return bossArt("seraph")
	}
	return b.frames(e)
}

// artVersion: changes when the boss's look or the battlefield does (the
// admin page's pictures fetched again).
func (b *boss) artVersion() int64 {
	var v int64
	for _, p := range []string{b.fightPath(), b.scenePath(), b.sceneKindPath(), filepath.Join(b.dir, "boss.json")} {
		if st, err := os.Stat(p); err == nil {
			v += st.ModTime().UnixNano() / 1e6
		}
	}
	return v
}

// artPNG: the fight's art as a PNG and its file name: "idle" and "attack"
// (the boss's frames as the SNES has them, clear around), "scene" (the
// battlefield, 256 x 144) and "view" (the boss on the battlefield where the
// fight puts it).
func (b *boss) artPNG(what string) ([]byte, string, error) {
	f := b.curFrames()
	switch what {
	case "idle", "attack":
		n := 0
		if what == "attack" {
			n = 1
		}
		p := bossFrame(f, n)
		if p == nil {
			return nil, "", errors.New("no such frame")
		}
		png, err := spritePNG(p)
		return png, "boss_" + what + ".png", err
	case "scene":
		png, err := scenePNG(b.scene())
		return png, "battlefield.png", err
	case "view":
		s, err := scenePNG(b.scene())
		if err != nil {
			return nil, "", err
		}
		bg, err := png.Decode(bytes.NewReader(s))
		if err != nil {
			return nil, "", err
		}
		img := image.NewNRGBA(bg.Bounds())
		draw.Draw(img, img.Bounds(), bg, image.Point{}, draw.Src)
		if p := bossFrame(f, 0); p != nil {
			sp, err := spritePNG(p)
			if err != nil {
				return nil, "", err
			}
			fr, err := png.Decode(bytes.NewReader(sp))
			if err != nil {
				return nil, "", err
			}
			// battle.s: x (21 - width) / 2 tiles, standing on row 18
			x0 := max(21-int(p[4]), 0) / 2 * 8
			y0 := (18 - int(p[5])) * 8
			draw.Draw(img, fr.Bounds().Add(image.Pt(x0, y0)), fr, image.Point{}, draw.Over)
		}
		var buf bytes.Buffer
		err = png.Encode(&buf, img)
		return buf.Bytes(), "fight.png", err
	}
	return nil, "", errors.New("no such picture")
}
