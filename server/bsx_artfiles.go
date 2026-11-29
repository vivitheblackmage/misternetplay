package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
)

// The boss fight's drawn art as PNG files to touch up by hand, and back
// (the user 2026-11-28: "extrahera gärna de som finns i bossfighten nu så
// jag kan finjustera och så lägger vi tillbaka"): bsxview/art's parts
// (bsxview/battle_art.py made them from concept art) each as the pictures
// they hold, as the SNES shows them:
//
//	bosses/<key>_idle.png, <key>_attack.png   the "NPF1" frames (bossArts)
//	battlefield.png   256 x 144, scene.bin's rows 0-17
//	marble.png        128 x 80, under the windows (rows 18-27, twice across)
//	heroes/<name>.png 160 x 32: idle, step, attack, cast, hurt (heroes.bin)
//	ui/hand.png, shadow.png, motes.png, crystal.png, chest.png, digits.png
//	effects/<name>.png  its frames, 32 x 32 each, in a row (fx1.bin, fx2.bin)
//
// In again: a sprite's palette keeps the places of the colours still used
// (the wardrobe recolours the heroes' palettes, the digits are colours 1
// and 2 of the hand's), a new colour takes a place no pixel uses; the
// bosses and the battlefield as the admin page's own art (bsx_bossart.go),
// the battlefield with the light's pulse again.

var artHeroes = []string{"cael", "veyra", "brann", "astra"}
var artFX = []string{"slash", "fire", "blizzard", "thunder", "heal", "holy", "explosion", "shockwave", "dark", "spell_charge", "cast_flash", "status"}

const (
	nphTiles  = 384
	npxRecord = 16 + 32 + 128*32
	marbleW   = 16 // tiles across (the map repeats it)
	marbleH   = 10
)

// artPiece: a picture of w x h tiles; tile (tx, ty) is the part's tile at(tx, ty)
type artPiece struct {
	file string
	w, h int
	at   func(tx, ty int) int
}

// artGroup: pieces in one palette (16 words at pal), the part's tiles at tiles
type artGroup struct {
	part   string
	pieces []artPiece
	pal    int
	tiles  int
}

func heroAt(h int) func(tx, ty int) int {
	return func(tx, ty int) int {
		i := h*5 + tx/4
		return ((i/4)*4+ty)*16 + (i%4)*4 + tx%4
	}
}

func gridAt(col, row int) func(tx, ty int) int {
	return func(tx, ty int) int { return (row+ty)*16 + col + tx }
}

// artGroups: the sprites' groups in heroes.bin, fx1.bin and fx2.bin
func artGroups(parts map[string][]byte) ([]artGroup, error) {
	h := parts["heroes.bin"]
	if len(h) < 16 || string(h[:4]) != "NPH1" || binary.LittleEndian.Uint16(h[4:]) != nphTiles {
		return nil, errors.New("heroes.bin: not an NPH1 of 384 tiles")
	}
	palAt := int(binary.LittleEndian.Uint16(h[6:]))
	var gs []artGroup
	for i, n := range artHeroes {
		gs = append(gs, artGroup{"heroes.bin", []artPiece{{"heroes/" + n + ".png", 20, 4, heroAt(i)}}, palAt + i*32, 16})
	}
	gs = append(gs, artGroup{"heroes.bin", []artPiece{
		{"ui/hand.png", 2, 2, gridAt(0, 20)},
		{"ui/shadow.png", 2, 2, gridAt(2, 20)},
		{"ui/motes.png", 3, 1, gridAt(4, 20)},
		{"ui/crystal.png", 2, 2, gridAt(8, 20)},
		{"ui/chest.png", 4, 4, gridAt(12, 20)},
		{"ui/digits.png", 10, 1, gridAt(0, 22)},
	}, palAt + 4*32, 16})
	k := 0
	for _, name := range []string{"fx1.bin", "fx2.bin"} {
		x := parts[name]
		if len(x) < 16 || string(x[:4]) != "NPX1" || len(x) < 16+int(x[4])*npxRecord {
			return nil, fmt.Errorf("%s: not an NPX1", name)
		}
		for r := 0; r < int(x[4]); r++ {
			rec := 16 + r*npxRecord
			frames := int(x[rec])
			if frames < 1 || frames > 8 || k >= len(artFX) {
				return nil, fmt.Errorf("%s: record %d", name, r)
			}
			gs = append(gs, artGroup{name, []artPiece{{"effects/" + artFX[k] + ".png", frames * 4, 4, func(tx, ty int) int {
				f := tx / 4
				return ((f/4)*4+ty)*16 + (f%4)*4 + tx%4
			}}}, rec + 16, rec + 48})
			k++
		}
	}
	return gs, nil
}

func savePNG(path string, img image.Image) error {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}

// pieceImage: a piece as the SNES shows it (colour 0 clear)
func pieceImage(part []byte, g artGroup, p artPiece) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, p.w*8, p.h*8))
	for ty := 0; ty < p.h; ty++ {
		for tx := 0; tx < p.w; tx++ {
			t := part[g.tiles+p.at(tx, ty)*32:]
			for y := 0; y < 8; y++ {
				for x := 0; x < 8; x++ {
					if v := tilePixel(t, x, y); v != 0 {
						img.SetNRGBA(tx*8+x, ty*8+y, rgb555(binary.LittleEndian.Uint16(part[g.pal+v*2:])))
					}
				}
			}
		}
	}
	return img
}

// artParts: bsxview/art's parts as the server has them
func artParts() map[string][]byte {
	m := map[string][]byte{}
	for _, n := range []string{"scene.bin", "heroes.bin", "fx1.bin", "fx2.bin"} {
		m[n] = artFile(n)
	}
	for _, a := range bossArts {
		m["boss_"+a.Key+".bin"] = artFile("boss_" + a.Key + ".bin")
	}
	return m
}

// artExport: the parts' pictures into dir
func artExport(parts map[string][]byte, dir string) error {
	gs, err := artGroups(parts)
	if err != nil {
		return err
	}
	for _, g := range gs {
		for _, p := range g.pieces {
			if err := savePNG(filepath.Join(dir, p.file), pieceImage(parts[g.part], g, p)); err != nil {
				return err
			}
		}
	}
	for _, a := range bossArts {
		f := parts["boss_"+a.Key+".bin"]
		for i, n := range []string{"idle", "attack"} {
			b, err := spritePNG(bossFrame(f, i))
			if err != nil {
				return fmt.Errorf("%s %s: %v", a.Key, n, err)
			}
			if err := os.MkdirAll(filepath.Join(dir, "bosses"), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dir, "bosses", a.Key+"_"+n+".png"), b, 0o644); err != nil {
				return err
			}
		}
	}
	scene := parts["scene.bin"]
	b, err := scenePNG(scene)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "battlefield.png"), b, 0o644); err != nil {
		return err
	}
	return savePNG(filepath.Join(dir, "marble.png"), marbleImage(scene))
}

// marbleImage: the marble (rows 18-27, its first 16 columns)
func marbleImage(scene []byte) *image.NRGBA {
	h, _ := sceneParse(scene)
	img := image.NewNRGBA(image.Rect(0, 0, marbleW*8, marbleH*8))
	for ty := 0; ty < marbleH; ty++ {
		for tx := 0; tx < marbleW; tx++ {
			m := binary.LittleEndian.Uint16(scene[h.mapAt+((18+ty)*32+tx)*2:])
			n, p := int(m&0x3FF), int(m>>10&7)
			for y := 0; y < 8; y++ {
				for x := 0; x < 8; x++ {
					sx, sy := x, y
					if m&0x4000 != 0 {
						sx = 7 - x
					}
					if m&0x8000 != 0 {
						sy = 7 - y
					}
					v := tilePixel(scene[16+n*32:], sx, sy)
					img.SetNRGBA(tx*8+x, ty*8+y, rgb555(binary.LittleEndian.Uint16(scene[h.palAt+(p-5)*32+v*2:])))
				}
			}
		}
	}
	return img
}

// readPNG: a picture of exactly w x h; each pixel as BGR555, clear: -1
func readPNG(path string, w, h int) ([]int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%s: %v", filepath.Base(path), err)
	}
	b := img.Bounds()
	if b.Dx() != w || b.Dy() != h {
		return nil, fmt.Errorf("%s: %d x %d, it must stay %d x %d", filepath.Base(path), b.Dx(), b.Dy(), w, h)
	}
	out := make([]int, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			if c.A < 128 {
				out[y*w+x] = -1
				continue
			}
			out[y*w+x] = int(bgr555([3]int{int(c.R), int(c.G), int(c.B)}))
		}
	}
	return out, nil
}

// slotPalette: old (16 words, 0 clear) kept where its colours are still
// used, the new colours (the most used first) in places no pixel uses; the
// rest (more than 15 in all) to their nearest. It gives the palette and
// each colour's place, and how many pixels took a nearest colour.
func slotPalette(old []uint16, count map[int]int) ([]uint16, map[int]int, int) {
	pal := append([]uint16(nil), old...)
	place := map[int]int{}
	taken := make([]bool, 16)
	for i := 1; i < 16; i++ {
		c := int(pal[i])
		if _, ok := count[c]; ok && place[c] == 0 {
			place[c] = i
			taken[i] = true
		}
	}
	var fresh []int
	for c := range count {
		if place[c] == 0 {
			fresh = append(fresh, c)
		}
	}
	sort.Slice(fresh, func(a, b int) bool {
		if count[fresh[a]] != count[fresh[b]] {
			return count[fresh[a]] > count[fresh[b]]
		}
		return fresh[a] < fresh[b]
	})
	free := 1
	var left []int
	for _, c := range fresh {
		for free < 16 && taken[free] {
			free++
		}
		if free == 16 {
			left = append(left, c)
			continue
		}
		pal[free], place[c], taken[free] = uint16(c), free, true
	}
	moved := 0
	for _, c := range left {
		best, bd := 1, math.MaxInt
		for i := 1; i < 16; i++ {
			if taken[i] {
				if d := colourDist(c555(c), c555(int(pal[i]))); d < bd {
					best, bd = i, d
				}
			}
		}
		place[c] = best
		moved += count[c]
	}
	return pal, place, moved
}

func c555(w int) [3]int {
	c := rgb555(uint16(w))
	return [3]int{int(c.R), int(c.G), int(c.B)}
}

func setTilePixel(t []byte, x, y, v int) {
	bit := byte(0x80 >> x)
	for pl := 0; pl < 4; pl++ {
		i := pl>>1*16 + y*2 + pl&1
		if v>>pl&1 != 0 {
			t[i] |= bit
		} else {
			t[i] &^= bit
		}
	}
}

// artImport: the parts again from the pictures in dir; notes: what was not
// kept as drawn (and why)
func artImport(old map[string][]byte, dir string) (map[string][]byte, []string, error) {
	parts := map[string][]byte{}
	for k, v := range old {
		parts[k] = append([]byte(nil), v...)
	}
	gs, err := artGroups(parts)
	if err != nil {
		return nil, nil, err
	}
	var notes []string
	for _, g := range gs {
		part := parts[g.part]
		px := make([][]int, len(g.pieces))
		count := map[int]int{}
		for i, p := range g.pieces {
			if px[i], err = readPNG(filepath.Join(dir, p.file), p.w*8, p.h*8); err != nil {
				return nil, nil, err
			}
			for _, c := range px[i] {
				if c >= 0 {
					count[c]++
				}
			}
		}
		oldPal := make([]uint16, 16)
		for i := range oldPal {
			oldPal[i] = binary.LittleEndian.Uint16(part[g.pal+i*2:])
		}
		pal, place, moved := slotPalette(oldPal, count)
		if moved > 0 {
			notes = append(notes, fmt.Sprintf("%s: %d colours, 15 fit one palette: %d pixels took the nearest", g.pieces[0].file, len(count), moved))
		}
		for i, w := range pal {
			binary.LittleEndian.PutUint16(part[g.pal+i*2:], w)
		}
		for i, p := range g.pieces {
			for ty := 0; ty < p.h; ty++ {
				for tx := 0; tx < p.w; tx++ {
					t := part[g.tiles+p.at(tx, ty)*32 : g.tiles+p.at(tx, ty)*32+32]
					for y := 0; y < 8; y++ {
						for x := 0; x < 8; x++ {
							v := 0
							if c := px[i][(ty*8+y)*p.w*8+tx*8+x]; c >= 0 {
								v = place[c]
							}
							setTilePixel(t, x, y, v)
						}
					}
				}
			}
		}
		if g.part == "heroes.bin" && g.pal == int(binary.LittleEndian.Uint16(part[6:]))+4*32 {
			// palettes 5-6: the hand's with colour 2 (the digits) green and yellow
			for _, q := range []int{5, 6} {
				at := g.pal + (q-4)*32
				keep := binary.LittleEndian.Uint16(part[at+4:])
				copy(part[at:at+32], part[g.pal:g.pal+32])
				binary.LittleEndian.PutUint16(part[at+4:], keep)
			}
		}
	}
	// the bosses: as the admin page's own frames, both alike
	for _, a := range bossArts {
		idle, err := os.ReadFile(filepath.Join(dir, "bosses", a.Key+"_idle.png"))
		if err != nil {
			return nil, nil, err
		}
		att, err := os.ReadFile(filepath.Join(dir, "bosses", a.Key+"_attack.png"))
		if err != nil {
			return nil, nil, err
		}
		f, err := bossFramesFrom(idle, att)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %v", a.Key, err)
		}
		for i, src := range [][]byte{idle, att} {
			got, _ := spritePNG(bossFrame(f, i))
			if n := pngDiff(src, got); n != 0 {
				notes = append(notes, fmt.Sprintf("bosses/%s_%s.png: %d pixels changed to fit the SNES (at most 200 x 136, each 8 x 8 tile 15 colours, 4 palettes of 15, 511 tiles in both frames)", a.Key, []string{"idle", "attack"}[i], n))
			}
		}
		parts["boss_"+a.Key+".bin"] = f
		tiles := 0
		for i := 0; i < int(f[4]); i++ {
			tiles += int(binary.LittleEndian.Uint16(bossFrame(f, i)[6:]))
		}
		notes = append(notes, fmt.Sprintf("bosses/%s: %d of 511 tiles", a.Key, tiles))
	}
	// the battlefield and the marble
	field, err := os.ReadFile(filepath.Join(dir, "battlefield.png"))
	if err != nil {
		return nil, nil, err
	}
	mpx, err := readPNG(filepath.Join(dir, "marble.png"), marbleW*8, marbleH*8)
	if err != nil {
		return nil, nil, err
	}
	scene := parts["scene.bin"]
	sh, _ := sceneParse(scene)
	oldPal := make([]uint16, 16)
	for i := range oldPal {
		oldPal[i] = binary.LittleEndian.Uint16(scene[sh.palAt+64+i*2:])
	}
	count := map[int]int{}
	for _, c := range mpx {
		if c < 0 {
			return nil, nil, errors.New("marble.png: no clear pixels (it is behind the windows)")
		}
		count[c]++
	}
	pal, place, moved := slotPalette(oldPal, count)
	if moved > 0 {
		notes = append(notes, fmt.Sprintf("marble.png: %d colours, 15 fit: %d pixels took the nearest", len(count), moved))
	}
	var mt marbleParts
	seen := map[string]int{}
	mt.mp = make([]uint16, 32*marbleH)
	for ty := 0; ty < marbleH; ty++ {
		for tx := 0; tx < marbleW; tx++ {
			t := make([]byte, 32)
			for y := 0; y < 8; y++ {
				for x := 0; x < 8; x++ {
					setTilePixel(t, x, y, place[mpx[(ty*8+y)*marbleW*8+tx*8+x]])
				}
			}
			k, ok := seen[string(t)]
			if !ok {
				k = len(mt.tiles)
				seen[string(t)] = k
				mt.tiles = append(mt.tiles, t)
			}
			mt.mp[ty*32+tx] = uint16(k) | 7<<10
			mt.mp[ty*32+tx+16] = uint16(k) | 7<<10
		}
	}
	for _, w := range pal {
		mt.pal = binary.LittleEndian.AppendUint16(mt.pal, w)
	}
	s, err := sceneMake(field, mt, true)
	if err != nil {
		return nil, nil, fmt.Errorf("battlefield: %v", err)
	}
	if got, _ := scenePNG(s); pngDiff(field, got) != 0 {
		notes = append(notes, fmt.Sprintf("battlefield.png: %d pixels changed to fit the SNES (2 palettes of 15, each 8 x 8 tile in one, %d tiles with the marble's)", pngDiff(field, got), sceneTilesMax))
	}
	h, _ := sceneParse(s)
	notes = append(notes, fmt.Sprintf("battlefield: %d of %d tiles (the marble's %d with them)", h.tiles, sceneTilesMax, len(mt.tiles)))
	parts["scene.bin"] = s
	return parts, notes, nil
}

// pngDiff: the pixels two PNGs differ in (as the SNES has their colours;
// clear as clear), -1 when they cannot be compared
func pngDiff(a, b []byte) int {
	ia, _, err1 := image.Decode(bytes.NewReader(a))
	ib, _, err2 := image.Decode(bytes.NewReader(b))
	if err1 != nil || err2 != nil || ia.Bounds().Size() != ib.Bounds().Size() {
		return -1
	}
	n := 0
	ba, bb := ia.Bounds(), ib.Bounds()
	for y := 0; y < ba.Dy(); y++ {
		for x := 0; x < ba.Dx(); x++ {
			ca := color.NRGBAModel.Convert(ia.At(ba.Min.X+x, ba.Min.Y+y)).(color.NRGBA)
			cb := color.NRGBAModel.Convert(ib.At(bb.Min.X+x, bb.Min.Y+y)).(color.NRGBA)
			wa, wb := -1, -1
			if ca.A >= 128 {
				wa = int(bgr555([3]int{int(ca.R), int(ca.G), int(ca.B)}))
			}
			if cb.A >= 128 {
				wb = int(bgr555([3]int{int(cb.R), int(cb.G), int(cb.B)}))
			}
			if wa != wb {
				n++
			}
		}
	}
	return n
}
