package main

import (
	"bytes"
	"embed"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	_ "image/png"
	"sync"
)

// The duel's own effects (bsxview/duel_fx.py draws them): in a duel's
// program the part the boss fight's second effects come in ("NPX1", its
// effects 6-11) has these instead: Reflect, Protect, Shell, Guard, a spell
// sent back (bounce), and the fight's cast flash. Made from the PNG strips
// once: each frame 32 x 32, at most 15 colours, clear around.
//
//go:embed bsxview/art/duel/*.png
var duelArt embed.FS

var duelFXNames = []string{"reflect", "protect", "shell", "guard", "bounce"}

var duelFXOnce struct {
	sync.Once
	b   []byte
	err error
}

// duelFX: the duel's effects part (its first effect: 6).
func duelFX() ([]byte, error) {
	duelFXOnce.Do(func() {
		out := make([]byte, 16)
		copy(out, "NPX1")
		out[4], out[5] = 6, 6
		for _, n := range duelFXNames {
			raw, err := duelArt.ReadFile("bsxview/art/duel/" + n + ".png")
			if err != nil {
				duelFXOnce.err = err
				return
			}
			rec, err := npxFromPNG(raw)
			if err != nil {
				duelFXOnce.err = fmt.Errorf("%s: %v", n, err)
				return
			}
			out = append(out, rec...)
		}
		fx2 := artFile("fx2.bin") // the cast flash: the fight's (its fifth)
		at := 16 + 4*npxRecord
		out = append(out, fx2[at:at+npxRecord]...)
		duelFXOnce.b = out
	})
	return duelFXOnce.b, duelFXOnce.err
}

// npxFromPNG: an effect from a PNG strip of 32 x 32 frames (at most 8): a
// 16-byte head (its frames), its palette (colour 0 clear, the colours in
// the order they come), 128 tiles (frame f at column (f % 4) * 4, row
// (f / 4) * 4 of a 16-tile row).
func npxFromPNG(raw []byte) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	frames := b.Dx() / 32
	if b.Dy() != 32 || frames < 1 || frames > 8 || b.Dx()%32 != 0 {
		return nil, fmt.Errorf("%dx%d: frames of 32 x 32, 1 to 8 in a row", b.Dx(), b.Dy())
	}
	rec := make([]byte, npxRecord)
	rec[0] = byte(frames)
	place := map[uint16]int{}
	var pal []uint16
	for f := 0; f < frames; f++ {
		for ty := 0; ty < 4; ty++ {
			for tx := 0; tx < 4; tx++ {
				t := rec[48+(((f/4)*4+ty)*16+(f%4)*4+tx)*32:]
				for y := 0; y < 8; y++ {
					for x := 0; x < 8; x++ {
						c := color.NRGBAModel.Convert(img.At(b.Min.X+f*32+tx*8+x, b.Min.Y+ty*8+y)).(color.NRGBA)
						if c.A < 128 {
							continue
						}
						w := bgr555([3]int{int(c.R), int(c.G), int(c.B)})
						v, ok := place[w]
						if !ok {
							if len(pal) == 15 {
								return nil, fmt.Errorf("more than 15 colours")
							}
							pal = append(pal, w)
							v = len(pal)
							place[w] = v
						}
						setTilePixel(t, x, y, v)
					}
				}
			}
		}
	}
	for i, w := range pal {
		binary.LittleEndian.PutUint16(rec[16+(i+1)*2:], w)
	}
	return rec, nil
}
