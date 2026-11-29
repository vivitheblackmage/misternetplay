package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The drawn art out as PNG and in again (bsx_artfiles.go): every picture
// the same pixel for pixel after the trip, the sprites' parts byte for byte,
// the battlefield's light pulse again; a touched-up hero keeps its other
// colours' places (the wardrobe), a new colour takes a free one; a picture
// of another size refused.
func TestArtFiles(t *testing.T) {
	dir := t.TempDir()
	old := artParts()
	if err := artExport(old, dir); err != nil {
		t.Fatal(err)
	}
	var files []string
	filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() {
			files = append(files, p)
		}
		return nil
	})
	if len(files) != 4+2+4+6+12 {
		t.Fatalf("%d files", len(files))
	}
	parts, notes, err := artImport(old, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range notes {
		if strings.Contains(n, "changed") || strings.Contains(n, "nearest") {
			t.Errorf("as drawn: %s", n)
		}
	}
	for _, n := range []string{"heroes.bin", "fx1.bin", "fx2.bin"} {
		if !bytes.Equal(parts[n], old[n]) {
			t.Errorf("%s not as it was", n)
		}
	}
	again := t.TempDir()
	if err := artExport(parts, again); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		a, _ := os.ReadFile(f)
		b, _ := os.ReadFile(filepath.Join(again, strings.TrimPrefix(f, dir)))
		if pngDiff(a, b) != 0 {
			t.Errorf("%s: %d pixels differ", strings.TrimPrefix(f, dir), pngDiff(a, b))
		}
	}
	s := parts["scene.bin"]
	h, ok := sceneParse(s)
	if !ok {
		t.Fatal("the scene")
	}
	if !bytes.Equal(s[h.pulseAt:h.pulseAt+64], s[h.palAt:h.palAt+64]) || bytes.Equal(s[h.pulseAt+4*64:h.pulseAt+5*64], s[h.palAt:h.palAt+64]) {
		t.Error("the light's pulse: step 0 as drawn, step 4 brighter")
	}

	// Cael touched up: one colour in another, a new one
	p := filepath.Join(dir, "heroes", "cael.png")
	raw, _ := os.ReadFile(p)
	src, _ := png.Decode(bytes.NewReader(raw))
	img := image.NewNRGBA(src.Bounds())
	var first color.NRGBA
	used := map[color.NRGBA]bool{}
	for y := 0; y < 32; y++ {
		for x := 0; x < 160; x++ {
			c := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
			img.SetNRGBA(x, y, c)
			if c.A != 0 {
				used[c] = true
				if first.A == 0 {
					first = c
				}
			}
		}
	}
	if len(used) == 15 {
		// all places in use: one colour goes, so the new one has a place
		for y := 0; y < 32; y++ {
			for x := 0; x < 160; x++ {
				if img.NRGBAAt(x, y) == first {
					img.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 0})
				}
			}
		}
	}
	img.SetNRGBA(16, 16, color.NRGBA{248, 0, 248, 255})
	var b bytes.Buffer
	png.Encode(&b, img)
	os.WriteFile(p, b.Bytes(), 0o644)
	parts2, notes, err := artImport(old, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range notes {
		if strings.Contains(n, "cael") {
			t.Errorf("Cael: %s", n)
		}
	}
	palAt := int(binary.LittleEndian.Uint16(old["heroes.bin"][6:]))
	po, pn := old["heroes.bin"][palAt:palAt+32], parts2["heroes.bin"][palAt:palAt+32]
	diff := 0
	for i := 1; i < 16; i++ {
		if binary.LittleEndian.Uint16(po[i*2:]) != binary.LittleEndian.Uint16(pn[i*2:]) {
			diff++
		}
	}
	if diff != 1 {
		t.Errorf("Cael's palette: %d places changed (one)", diff)
	}
	if !bytes.Equal(parts2["heroes.bin"][palAt+32:], old["heroes.bin"][palAt+32:]) {
		t.Error("the other palettes changed")
	}
	small := image.NewNRGBA(image.Rect(0, 0, 150, 32))
	b.Reset()
	png.Encode(&b, small)
	os.WriteFile(p, b.Bytes(), 0o644)
	if _, _, err := artImport(old, dir); err == nil || !strings.Contains(err.Error(), "must stay 160 x 32") {
		t.Errorf("another size: %v", err)
	}
}
