package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"testing"
	"time"
)

// The duel's effects part (bsx_duelfx.go): "NPX1" from 6, six records of
// the fight's size (reflect 8 frames, protect 8, shell 8, guard 4, bounce
// 6, the fight's cast flash as it is), each frame its PNG's pixels again;
// a duel's program has it as its fifth part, a boss fight's program the
// fight's own.
func TestDuelFX(t *testing.T) {
	b, err := duelFX()
	if err != nil {
		t.Fatal(err)
	}
	if string(b[:4]) != "NPX1" || b[4] != 6 || b[5] != 6 || len(b) != 16+6*npxRecord {
		t.Fatalf("the part: % x, %d bytes", b[:6], len(b))
	}
	for i, want := range []int{8, 8, 8, 4, 6} {
		rec := b[16+i*npxRecord:]
		if int(rec[0]) != want {
			t.Errorf("%s: %d frames", duelFXNames[i], rec[0])
		}
		raw, _ := duelArt.ReadFile("bsxview/art/duel/" + duelFXNames[i] + ".png")
		src, _ := png.Decode(bytes.NewReader(raw))
		for f := 0; f < want; f++ { // each pixel again from the tiles and the palette
			for y := 0; y < 32; y++ {
				for x := 0; x < 32; x++ {
					tile := rec[48+(((f/4)*4+y/8)*16+(f%4)*4+x/8)*32:]
					v := tilePixel(tile, x%8, y%8)
					_, _, _, a := src.At(f*32+x, y).RGBA()
					if (v == 0) != (a < 0x8000) {
						t.Fatalf("%s frame %d (%d,%d): clear %v, index %d", duelFXNames[i], f, x, y, a < 0x8000, v)
					}
					if v != 0 {
						r, g, bl, _ := src.At(f*32+x, y).RGBA()
						if binary.LittleEndian.Uint16(rec[16+v*2:]) != bgr555([3]int{int(r >> 8), int(g >> 8), int(bl >> 8)}) {
							t.Fatalf("%s frame %d (%d,%d): colour", duelFXNames[i], f, x, y)
						}
					}
				}
			}
		}
	}
	fx2 := artFile("fx2.bin")
	if !bytes.Equal(b[16+5*npxRecord:], fx2[16+4*npxRecord:16+5*npxRecord]) {
		t.Error("the cast flash is not the fight's")
	}
	// the programs' fifth part
	for _, duel := range []bool{true, false} {
		fast := newFastStore()
		parts, size := battleFile(&battleDoc{Name: "X", Duel: duel}, time.Now(), fast)
		full := make([]byte, size)
		for _, p := range parts {
			copy(full[p.Off:], p.Data)
		}
		base := binary.LittleEndian.Uint16(full[battleDocOff+4:])
		got := fast.get(base + 4)
		if duel && !bytes.Equal(got, b) || !duel && !bytes.Equal(got, fx2) || duel != (full[battleDocOff+8] == 1) {
			t.Errorf("duel %v: its effects part, its mode byte %d", duel, full[battleDocOff+8])
		}
	}
	_ = image.Point{}
}
