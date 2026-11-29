package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

func pngOf(img image.Image) []byte {
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

// a magazine page: grey-yellow paper with scanner noise, lines of "type"
// (dark strokes), and a picture (a gradient) in a corner
func testMagPage(seed int64) image.Image {
	rnd := rand.New(rand.NewSource(seed))
	w, h := 1280, 1720
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			n := uint8(rnd.Intn(14))
			img.Set(x, y, color.RGBA{236 + n/2, 232 + n/2, 220 + n/2, 255})
		}
	}
	for line := 0; line < 60; line++ {
		y0 := 120 + line*22
		for x := 80; x < 1200; x++ {
			if (x/9+line)%7 == 0 || x%23 < 2 {
				continue
			}
			for y := y0; y < y0+11; y++ {
				if (x*7+y*3+line)%5 < 2 {
					img.Set(x, y, color.RGBA{20, 20, 25, 255})
				}
			}
		}
	}
	for y := 1400; y < 1680; y++ {
		for x := 760; x < 1220; x++ {
			img.Set(x, y, color.RGBA{uint8(x / 5), uint8(y / 7), 160, 255})
		}
	}
	return img
}

// A scanned page for the reader (SPEC.md 16.9): the reading level's header,
// the paper as tile 0, the tiles in the order they are first used from the
// top, their palettes 1-7, within its share of PSRAM; a page of nothing but
// noise made narrower to fit.
func TestScanEncodePage(t *testing.T) {
	b, err := scanEncodePage(pngOf(testMagPage(1)), 3, 108)
	if err != nil {
		t.Fatal(err)
	}
	read, tiles, ok := scanParse(b)
	if !ok || read.tw != 100 || read.th != 135 || len(b) > scanBudget || b[4] != 3 || b[6] != 108 {
		t.Fatalf("the block: ok %v, read %dx%d, %d bytes", ok, read.tw, read.th, len(b))
	}
	paper, next := 0, 1
	for _, id := range read.ids {
		if id == 0 {
			paper++
		} else if int(id) > next {
			t.Fatalf("tile %d used before tile %d", id, next)
		} else if int(id) == next {
			next++
		}
	}
	if next != tiles+1 {
		t.Errorf("%d of %d tiles used", next-1, tiles)
	}
	pals := int(binary.LittleEndian.Uint32(b[20:]))
	for i, p := range b[pals : pals+tiles] {
		if p < 1 || p > 7 {
			t.Fatalf("tile %d's palette %d", i+1, p)
		}
	}
	if paper*100 < len(read.ids)*15 || tiles*100 > len(read.ids)*85 {
		t.Errorf("paper %d of %d tile places, %d tiles", paper, len(read.ids), tiles)
	}
	// noise everywhere: smaller until it fits
	rnd := rand.New(rand.NewSource(2))
	noise := image.NewRGBA(image.Rect(0, 0, 1280, 1720))
	for i := range noise.Pix {
		noise.Pix[i] = uint8(rnd.Intn(256))
	}
	b, err = scanEncodePage(pngOf(noise), 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if read, _, ok := scanParse(b); !ok || read.tw >= 100 || len(b) > scanBudget {
		t.Errorf("noise: ok %v, read %d tiles wide, %d bytes", ok, read.tw, len(b))
	}
	if _, _, ok := scanParse(append(b, 0)); ok {
		t.Error("a block a byte too long")
	}
}

// The user's magazine (NP_SCAN_SAMPLE): every page fits; the sizes logged.
func TestScanEncodeSample(t *testing.T) {
	src := os.Getenv("NP_SCAN_SAMPLE")
	if src == "" {
		t.Skip("NP_SCAN_SAMPLE not set")
	}
	dir := t.TempDir()
	n, err := scanImport(src, dir)
	if err != nil {
		t.Fatal(err)
	}
	ents, _ := os.ReadDir(dir)
	var names []string
	for _, e := range ents {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	scanSortPages(names)
	var sizes, tileCounts, widths []int
	var slow time.Duration
	for i, name := range names {
		data, _ := os.ReadFile(filepath.Join(dir, name))
		t0 := time.Now()
		b, err := scanEncodePage(data, i+1, n)
		d := time.Since(t0)
		slow = max(slow, d)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		read, tiles, ok := scanParse(b)
		if !ok {
			t.Errorf("%s: not a block", name)
		}
		sizes = append(sizes, len(b))
		widths = append(widths, read.tw)
		if out := os.Getenv("NP_SCAN_OUT"); out != "" && (i == 0 || i == 25 || i == 50 || i == 60) {
			if img, ok := scanRender(b); ok {
				os.WriteFile(filepath.Join(out, name+".png"), pngOf(img), 0o644)
			}
		}
		tileCounts = append(tileCounts, tiles)
		if i < 4 || i%25 == 0 {
			t.Logf("%s: read %dx%d, %d tiles, %d KB, %v", name, read.tw, read.th, tiles, len(b)>>10, d.Round(time.Millisecond))
		}
	}
	sort.Ints(sizes)
	sort.Ints(widths)
	full := 0
	for _, w := range widths {
		if w == 100 {
			full++
		}
	}
	t.Logf("reading level: %d of %d pages 100 tiles wide, the narrowest %d", full, len(widths), widths[0])
	sort.Ints(tileCounts)
	t.Logf("%d pages: blocks %d-%d KB (median %d), tiles %d-%d, slowest %v", len(sizes), sizes[0]>>10, sizes[len(sizes)-1]>>10,
		sizes[len(sizes)/2]>>10, tileCounts[0], tileCounts[len(tileCounts)-1], slow.Round(time.Millisecond))
}
