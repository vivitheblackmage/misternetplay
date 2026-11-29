package main

import (
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestZZArtFiles: ART_EXPORT=dir writes the drawn art there as PNG;
// ART_IMPORT=dir reads it back and writes bsxview/art's parts (the notes:
// ART_NOTES=file, else the log).
func TestZZArtFiles(t *testing.T) {
	if d := os.Getenv("ART_EXPORT"); d != "" {
		if err := artExport(artParts(), d); err != nil {
			t.Fatal(err)
		}
	}
	d := os.Getenv("ART_IMPORT")
	if d == "" {
		return
	}
	parts, notes, err := artImport(artParts(), d)
	if f := os.Getenv("ART_NOTES"); f != "" {
		msg := strings.Join(notes, "\n")
		if err != nil {
			msg = "ERROR: " + err.Error() + "\n" + msg
		}
		os.WriteFile(f, []byte(msg+"\n"), 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	for n, b := range parts {
		if err := os.WriteFile(filepath.Join("bsxview", "art", n), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range notes {
		t.Log(n)
	}
	if f := os.Getenv("ART_LOOKS"); f != "" { // the heroes in the wardrobe's four colours
		h := parts["heroes.bin"]
		palAt := int(binary.LittleEndian.Uint16(h[6:]))
		looks := heroLooks(h[palAt : palAt+128])
		gs, _ := artGroups(parts)
		img := image.NewNRGBA(image.Rect(0, 0, 4*168, 4*40))
		for i := 0; i < 4; i++ {
			for l := 0; l < 4; l++ {
				c := append([]byte(nil), h...)
				copy(c[palAt+i*32:], looks[(i*4+l)*32:(i*4+l+1)*32])
				p := pieceImage(c, gs[i], gs[i].pieces[0])
				draw.Draw(img, p.Bounds().Add(image.Pt(l*168, i*40)), p, image.Point{}, draw.Over)
			}
		}
		big := image.NewNRGBA(image.Rect(0, 0, img.Bounds().Dx()*3, img.Bounds().Dy()*3))
		for y := 0; y < big.Bounds().Dy(); y++ {
			for x := 0; x < big.Bounds().Dx(); x++ {
				c := img.NRGBAAt(x/3, y/3)
				if c.A == 0 {
					c = color.NRGBA{104, 104, 112, 255}
				}
				big.SetNRGBA(x, y, c)
			}
		}
		if err := savePNG(f, big); err != nil {
			t.Fatal(err)
		}
	}
}
