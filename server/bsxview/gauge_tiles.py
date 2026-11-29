#!/usr/bin/env python3
"""gauge_tiles.py: the duel's gauges (BG3, 2 bpp; after the windows' tiles:
battle.s GL2, GB2, GR2): a dark track, 6 pixels high, rounded at its ends,
the fill 4 high inside it with a light top row. Its left end starts at the
tile's first pixel, so a gauge lines up with the text above it (the user
2026-11-28: "aligna texten och barsen i en rak linje lodrätt").

  left end, filled 0-7   (its pixels 1-7 can fill)
  middle, filled 0-8
  right end, filled 0-7  (its pixels 0-6)

Colours: 1 the fill, 2 the track, 3 the fill's light row.

    python3 gauge_tiles.py      (writes art/gauge.bin)
"""
import os

HERE = os.path.dirname(os.path.abspath(__file__))


def tile2(px):
    out = bytearray(16)
    for y in range(8):
        for x in range(8):
            v = px[y][x]
            if v & 1:
                out[y * 2] |= 0x80 >> x
            if v & 2:
                out[y * 2 + 1] |= 0x80 >> x
    return bytes(out)


def track(x, end):
    """the track's rows at column x of an end tile (end: 'l', 'r' or '')"""
    if end == 'l' and x == 0 or end == 'r' and x == 7:
        return range(2, 6)          # (rounded)
    return range(1, 7)


def tile(end, fill):
    px = [[0] * 8 for _ in range(8)]
    cols = range(1, 8) if end == 'l' else range(0, 7) if end == 'r' else range(8)
    for x in range(8):
        for y in track(x, end):
            px[y][x] = 2
    for k, x in enumerate(cols):
        if k < fill:
            px[2][x] = 3
            for y in (3, 4, 5):
                px[y][x] = 1
    return tile2(px)


def main():
    out = b''.join(tile('l', f) for f in range(8))
    out += b''.join(tile('', f) for f in range(9))
    out += b''.join(tile('r', f) for f in range(8))
    open(os.path.join(HERE, 'art', 'gauge.bin'), 'wb').write(out)
    print('gauge.bin: %d tiles' % (len(out) // 16))


if __name__ == '__main__':
    main()
