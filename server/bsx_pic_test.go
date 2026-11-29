package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// A picture: the block is valid, fits the size asked for and keeps its shape,
// uses at most 7 palettes and never colour 0, identical tiles are kept once,
// and the caption and number are written into a copy. PIC_SAMPLE=<image>
// PIC_OUT=<folder> also writes previews of that image (to look at).
func TestPicture(t *testing.T) {
	src := testPicture(t) // 320 x 180
	b, err := snesPicture(src, picArticleW, picArticleH)
	if err != nil || !picValid(b) {
		t.Fatalf("%v valid %v", err, picValid(b))
	}
	if b[4] != 28 || b[5] != 16 || b[8] != picPalettes {
		t.Errorf("size %dx%d palettes %d", b[4], b[5], b[8])
	}
	tw, th, np := int(b[4]), int(b[5]), int(b[8])
	for i := 0; i < tw*th; i++ {
		m := binary.LittleEndian.Uint16(b[picHead+np*32+i*2:])
		if m&0x3FF == 0 || m>>10 < 1 || m>>10 > 7 {
			t.Fatalf("map %d: %04X", i, m)
		}
	}
	if b, _ := snesPicture(src, picSlideW, picSlideH); b[4] != 32 || b[5] != 18 {
		t.Errorf("slide size %dx%d", b[4], b[5])
	}
	// one colour: a single tile
	var one bytes.Buffer
	one.Write(src)
	flat := picEncode(make([][3]int, 64*32), 64, 32)
	if !picValid(flat) || binary.LittleEndian.Uint16(flat[6:]) != 1 {
		t.Errorf("flat: valid %v tiles %d", picValid(flat), binary.LittleEndian.Uint16(flat[6:]))
	}
	c := picWithCaption(b, 2, 5, "A caption that is long enough to need two lines, and more")
	if c[9] != 2 || c[10] != 5 || string(c[16:44]) != "A caption that is long      " || b[9] != 0 {
		t.Errorf("caption %q", c[16:72])
	}
	if p, err := picPNG(b); err != nil || !bytes.HasPrefix(p, []byte("\x89PNG")) {
		t.Errorf("png %v", err)
	}
	if _, err := snesPicture([]byte("nope"), 64, 64); err == nil {
		t.Error("not an image")
	}
	old, _ := snesThumb(src)
	if n := picFromNPIM(old); !picValid(n) || n[4] != 16 || n[5] != 9 {
		t.Error("from NPIM")
	}
	if s, o := os.Getenv("PIC_SAMPLE"), os.Getenv("PIC_OUT"); s != "" && o != "" {
		img, err := os.ReadFile(s)
		if err != nil {
			t.Fatal(err)
		}
		for _, sz := range [][2]int{{picArticleW, picArticleH}, {picSlideW, picSlideH}} {
			b, err := snesPicture(img, sz[0], sz[1])
			if err != nil {
				t.Fatal(err)
			}
			p, _ := picPNG(b)
			os.WriteFile(filepath.Join(o, "pic"+string(rune('0'+sz[0]/100))+".png"), p, 0o644)
			t.Logf("%dx%d tiles, %d unique, %d bytes", b[4], b[5], binary.LittleEndian.Uint16(b[6:]), len(b))
		}
		old, _ := snesThumb(img)
		p, _ := picPNG(picFromNPIM(old))
		os.WriteFile(filepath.Join(o, "old.png"), p, 0o644)
	}
}
