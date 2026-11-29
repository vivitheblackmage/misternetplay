#!/usr/bin/env python3
"""space_scene.py: the space battlefield's part ("NPS1" with its stars), the
alternative to the drawn Heavenly Core (battle_art.py), from the art that
space_art.py draws into art/space/:

  space_idx.png  BG2 rows 0-17: 0 clear (the stars, the black), else
                 palette * 16 + colour (palette 0 or 1: CGRAM palettes 5-6)
  stars_idx.png  BG3 rows 3-17 (screen lines 24-143), 2 bpp: 0 clear, else
                 palette * 4 + colour (BG3's text palettes 0-3, fixed)
  space.json     the two palettes, the pulse (8 steps of both), the bands
                 [first line, last line, pixels a frame (+ to the left)]

The marble under the windows (rows 18-27, palette 7) is the drawn scene's,
byte for byte. The part:

  0  "NPS1", tiles, the map's offset, the palettes', the pulse's, 8 steps,
     14 the stars' offset (0: none)
  tiles (32 bytes each), the map (28 x 32 words), palettes 5-7 (96 bytes),
  the pulse (8 x 64), the stars: tiles (16 bits, at most 64), bands (16
  bits, 1-24), their tiles (2 bpp, 16 bytes each; BG3 tile 256 on), their
  map (15 x 32 words: tile | palette << 10, priority 0: behind all), each
  band's lines and speed (16 bits each; the speed 8.8 pixels a frame)

    python3 space_scene.py      (PIL only; writes art/scene_space.bin)
"""
import json
import os
import struct
import sys

from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
ART = os.path.join(HERE, 'art')
SPACE = os.path.join(ART, 'space')
STAR0 = 256                       # battle.s STAR0: the stars' first BG3 tile


def snes_word(c):
    r, g, b = (int(v) >> 3 for v in c[:3])
    return r | g << 5 | b << 10


def pal_bytes(p):
    return b''.join(struct.pack('<H', snes_word(c) if i else 0) for i, c in enumerate(p))


def tile4(px, x0, y0):
    """an 8 x 8 tile of colour numbers (0-15) in the SNES's 4 bpp"""
    out = bytearray(32)
    for y in range(8):
        for x in range(8):
            v = px[x0 + x, y0 + y] % 16
            bit = 7 - x
            for p in range(4):
                if v >> p & 1:
                    out[(p >> 1) * 16 + y * 2 + (p & 1)] |= 1 << bit
    return bytes(out)


def tile2(px, x0, y0):
    """an 8 x 8 tile of colour numbers (0-3) in 2 bpp"""
    out = bytearray(16)
    for y in range(8):
        for x in range(8):
            v = px[x0 + x, y0 + y] % 4
            bit = 7 - x
            for p in range(2):
                if v >> p & 1:
                    out[y * 2 + p] |= 1 << bit
    return bytes(out)


def flips(t, w):
    """a tile's H, V and HV flips (w: bytes a row-plane pair: 4 bpp 2 planes
    of 16, 2 bpp one of 16)"""
    def hflip(b):
        return bytes(int('{:08b}'.format(v)[::-1], 2) for v in b)

    def vflip(b):
        out = bytearray(len(b))
        for base in range(0, len(b), 16):
            for y in range(8):
                out[base + y * 2:base + y * 2 + 2] = b[base + (7 - y) * 2:base + (7 - y) * 2 + 2]
        return bytes(out)
    return [(t, 0), (hflip(t), 0x4000), (vflip(t), 0x8000), (hflip(vflip(t)), 0xC000)]


def main():
    drawn = open(os.path.join(ART, 'scene.bin'), 'rb').read()
    nt, mapoff, paloff, pulseoff, steps = struct.unpack_from('<HHHHH', drawn, 4)
    j = json.load(open(os.path.join(SPACE, 'space.json')))
    bg2 = Image.open(os.path.join(SPACE, 'space_idx.png'))
    bg3 = Image.open(os.path.join(SPACE, 'stars_idx.png'))
    if bg2.size != (256, 144) or bg3.size != (256, 120):
        sys.exit('sizes: %s %s' % (bg2.size, bg3.size))
    p2, p3 = bg2.load(), bg3.load()

    tiles, seen = [bytes(32)], {bytes(32): (0, 0)}    # tile 0: clear

    def tid(t):
        for f, bits in flips(t, 32):
            if f in seen:
                n, b0 = seen[f]
                return n, b0 ^ bits
        tiles.append(t)
        seen[t] = (len(tiles) - 1, 0)
        return len(tiles) - 1, 0
    mp = []
    for ty in range(18):
        for tx in range(32):
            pal = {p2[tx * 8 + x, ty * 8 + y] // 16 for y in range(8) for x in range(8) if p2[tx * 8 + x, ty * 8 + y]}
            if len(pal) > 1:
                sys.exit('tile %d,%d: two palettes' % (tx, ty))
            n, f = tid(tile4(p2, tx * 8, ty * 8))
            mp.append(n | (5 + (pal.pop() if pal else 0)) << 10 | f)
    # the marble: the drawn scene's rows 18-27, its tiles after these
    dmap = [struct.unpack_from('<H', drawn, mapoff + i * 2)[0] for i in range(28 * 32)]
    remap = {}
    for m in dmap[18 * 32:]:
        n = m & 0x3FF
        if n not in remap:
            tiles.append(drawn[16 + n * 32:16 + n * 32 + 32])
            remap[n] = len(tiles) - 1
        mp.append(m & ~0x3FF | remap[n])
    if len(tiles) > 512:
        sys.exit('%d tiles (512 at most)' % len(tiles))
    pals = j['palettes']
    pulse = j['pulse']
    # the stars: BG3, 2 bpp
    stiles, sseen = [bytes(16)], {bytes(16): (0, 0)}

    def sid(t):
        for f, bits in flips(t, 16):
            if f in sseen:
                n, b0 = sseen[f]
                return n, b0 ^ bits
        stiles.append(t)
        sseen[t] = (len(stiles) - 1, 0)
        return len(stiles) - 1, 0
    smap = []
    for ty in range(15):
        for tx in range(32):
            pal = {p3[tx * 8 + x, ty * 8 + y] // 4 for y in range(8) for x in range(8) if p3[tx * 8 + x, ty * 8 + y]}
            if len(pal) > 1:
                sys.exit('star tile %d,%d: two palettes' % (tx, ty))
            n, f = sid(tile2(p3, tx * 8, ty * 8))
            smap.append((STAR0 + n) | (pal.pop() if pal else 0) << 10 | f)
    if len(stiles) > 64:
        sys.exit('%d star tiles (64 at most)' % len(stiles))
    bands = j['bands']
    if not 1 <= len(bands) <= 24 or bands[0][0] != 24 or bands[-1][1] != 143:
        sys.exit('bands: %s' % bands)
    stars = struct.pack('<HH', len(stiles), len(bands)) + b''.join(stiles)
    stars += b''.join(struct.pack('<H', m) for m in smap)
    for a, z, sp in bands:
        lines = z - a + 1
        if not 1 <= lines <= 120:
            sys.exit('band %s' % ((a, z, sp),))
        stars += struct.pack('<Hh', lines, round(sp * 256))
    out = bytearray(16)
    out[0:4] = b'NPS1'
    mo = 16 + len(tiles) * 32
    po = mo + len(mp) * 2
    pu = po + 3 * 32
    so = pu + 8 * 64
    struct.pack_into('<HHHHHH', out, 4, len(tiles), mo, po, pu, 8, so)
    for t in tiles:
        out += t
    for m in mp:
        out += struct.pack('<H', m)
    out += pal_bytes(pals[0]) + pal_bytes(pals[1]) + drawn[paloff + 64:paloff + 96]
    for step in pulse:
        out += pal_bytes(step[0]) + pal_bytes(step[1])
    out += stars
    if len(out) > 32768:
        sys.exit('%d bytes' % len(out))
    open(os.path.join(ART, 'scene_space.bin'), 'wb').write(out)
    print('scene_space.bin: %d bytes, %d tiles, %d star tiles, %d bands' % (len(out), len(tiles), len(stiles), len(bands)))


if __name__ == '__main__':
    main()
