package main

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"sort"
)

// A news item's thumbnail for the text viewer: 128x72 pixels (16x9 tiles of
// 8x8), 15 colours (BGR555) with Floyd-Steinberg dithering, as SNES 4bpp tiles.
// Block in the viewer file (bsx_view.go): "NPIM", width and height in tiles,
// 16 colours (colour 0 unused: the backdrop), then the tiles row by row.
const (
	thumbW      = 128
	thumbH      = 72
	thumbMax    = 1 << 20 // the image file's size
	thumbColors = 15
)

// snesThumb converts an image (JPEG or PNG) into the viewer's block.
func snesThumb(b []byte) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	r := cropBars(src)
	if r.Dx() < 16 || r.Dy() < 9 {
		return nil, errors.New("image too small")
	}
	// fit 16:9: crop the longer side around the centre
	if r.Dx()*9 > r.Dy()*16 {
		w := r.Dy() * 16 / 9
		r.Min.X += (r.Dx() - w) / 2
		r.Max.X = r.Min.X + w
	} else {
		h := r.Dx() * 9 / 16
		r.Min.Y += (r.Dy() - h) / 2
		r.Max.Y = r.Min.Y + h
	}
	px := scaleBox(src, r, thumbW, thumbH)
	pal := medianCut(px, thumbColors)
	idx := dither(px, pal, thumbW, thumbH)

	out := []byte("NPIM")
	out = append(out, thumbW/8, thumbH/8)
	out = append(out, 0, 0) // colour 0: not used
	for i := 0; i < thumbColors; i++ {
		c := pal[i]
		v := uint16(c[0]>>3) | uint16(c[1]>>3)<<5 | uint16(c[2]>>3)<<10
		out = append(out, byte(v), byte(v>>8))
	}
	for ty := 0; ty < thumbH/8; ty++ {
		for tx := 0; tx < thumbW/8; tx++ {
			var tile [32]byte
			for y := 0; y < 8; y++ {
				for x := 0; x < 8; x++ {
					v := idx[(ty*8+y)*thumbW+tx*8+x] + 1 // 1-15
					bit := byte(0x80 >> x)
					if v&1 != 0 {
						tile[y*2] |= bit
					}
					if v&2 != 0 {
						tile[y*2+1] |= bit
					}
					if v&4 != 0 {
						tile[16+y*2] |= bit
					}
					if v&8 != 0 {
						tile[16+y*2+1] |= bit
					}
				}
			}
			out = append(out, tile[:]...)
		}
	}
	return out, nil
}

// cropBars: the image without black bars at the edges (YouTube's 4:3
// thumbnails of 16:9 videos have them above and below).
func cropBars(img image.Image) image.Rectangle {
	b := img.Bounds()
	dark := func(x0, y0, x1, y1 int) bool {
		n, sum := 0, 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x += 2 {
				r, g, bl, _ := img.At(x, y).RGBA()
				sum += int(r>>8 + g>>8 + bl>>8)
				n++
			}
		}
		return n > 0 && sum/n < 3*24
	}
	r := b
	for r.Dy() > 8 && dark(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1) {
		r.Min.Y++
	}
	for r.Dy() > 8 && dark(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y) {
		r.Max.Y--
	}
	for r.Dx() > 8 && dark(r.Min.X, r.Min.Y, r.Min.X+1, r.Max.Y) {
		r.Min.X++
	}
	for r.Dx() > 8 && dark(r.Max.X-1, r.Min.Y, r.Max.X, r.Max.Y) {
		r.Max.X--
	}
	if r.Dx() < b.Dx()/2 || r.Dy() < b.Dy()/2 {
		return b // mostly dark: keep it all
	}
	return r
}

// scaleBox: the area r averaged down to w x h pixels (RGB, 0-255).
func scaleBox(img image.Image, r image.Rectangle, w, h int) [][3]int {
	out := make([][3]int, w*h)
	for y := 0; y < h; y++ {
		y0, y1 := r.Min.Y+y*r.Dy()/h, r.Min.Y+(y+1)*r.Dy()/h
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < w; x++ {
			x0, x1 := r.Min.X+x*r.Dx()/w, r.Min.X+(x+1)*r.Dx()/w
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var s [3]int
			n := 0
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					cr, cg, cb, _ := img.At(xx, yy).RGBA()
					s[0] += int(cr >> 8)
					s[1] += int(cg >> 8)
					s[2] += int(cb >> 8)
					n++
				}
			}
			out[y*w+x] = [3]int{s[0] / n, s[1] / n, s[2] / n}
		}
	}
	return out
}

// medianCut: n colours for the pixels (the box with the widest channel is
// split at its median until there are n), each the mean of its box.
func medianCut(px [][3]int, n int) [][3]int {
	boxes := [][][3]int{append([][3]int(nil), px...)}
	spread := func(b [][3]int) (int, int) {
		best, ch := -1, 0
		for c := 0; c < 3; c++ {
			lo, hi := 255, 0
			for _, p := range b {
				if p[c] < lo {
					lo = p[c]
				}
				if p[c] > hi {
					hi = p[c]
				}
			}
			if hi-lo > best {
				best, ch = hi-lo, c
			}
		}
		return best, ch
	}
	for len(boxes) < n {
		bi, bs, bc := -1, 0, 0
		for i, b := range boxes {
			if len(b) < 2 {
				continue
			}
			if s, c := spread(b); s > bs {
				bi, bs, bc = i, s, c
			}
		}
		if bi < 0 {
			break
		}
		b := boxes[bi]
		sort.Slice(b, func(i, j int) bool { return b[i][bc] < b[j][bc] })
		m := len(b) / 2
		boxes[bi] = b[:m]
		boxes = append(boxes, b[m:])
	}
	pal := make([][3]int, n)
	for i, b := range boxes {
		var s [3]int
		for _, p := range b {
			s[0] += p[0]
			s[1] += p[1]
			s[2] += p[2]
		}
		if len(b) > 0 {
			pal[i] = [3]int{s[0] / len(b), s[1] / len(b), s[2] / len(b)}
		}
	}
	// the SNES has 5 bits per channel: match against what it will show
	for i := range pal {
		for c := 0; c < 3; c++ {
			pal[i][c] = pal[i][c] >> 3 << 3
		}
	}
	return pal
}

// dither: palette indexes (0-based) for the pixels, Floyd-Steinberg.
func dither(px [][3]int, pal [][3]int, w, h int) []byte {
	work := make([][3]int, len(px))
	copy(work, px)
	idx := make([]byte, len(px))
	clamp := func(v int) int {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return v
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p := work[y*w+x]
			for c := range p {
				p[c] = clamp(p[c])
			}
			best, bd := 0, 1<<30
			for i, q := range pal {
				dr, dg, db := p[0]-q[0], p[1]-q[1], p[2]-q[2]
				if d := 3*dr*dr + 4*dg*dg + 2*db*db; d < bd {
					best, bd = i, d
				}
			}
			idx[y*w+x] = byte(best)
			q := pal[best]
			e := [3]int{p[0] - q[0], p[1] - q[1], p[2] - q[2]}
			add := func(xx, yy, k int) {
				if xx < 0 || xx >= w || yy >= h {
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
	return idx
}
