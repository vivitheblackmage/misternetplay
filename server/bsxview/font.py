#!/usr/bin/env python3
"""font.py: the viewer's 8x8 font, ASCII 0x20-0x7E and Latin-1 0xA0-0xFF
(95 + 96 glyphs, 8 bytes each, 1 bit per pixel, top row first) from a Linux
console font (console-setup's fonts are public domain). Writes font.bin.

    python3 -I font.py /usr/share/consolefonts/Lat15-VGA8.psf.gz font.bin
"""
import gzip
import struct
import sys


def load(path):
    b = gzip.open(path).read() if path.endswith(".gz") else open(path, "rb").read()
    if b[:2] == b"\x36\x04":  # PSF1
        mode, size = b[2], b[3]
        count = 512 if mode & 1 else 256
        glyphs = [b[4 + i * size:4 + (i + 1) * size] for i in range(count)]
        table, pos = {}, 4 + count * size
        if mode & 2:  # unicode table: u16 values per glyph, 0xFFFF ends one
            g = 0
            while g < count and pos + 1 < len(b):
                (u,) = struct.unpack_from("<H", b, pos)
                pos += 2
                if u == 0xFFFF:
                    g += 1
                elif u != 0xFFFE:
                    table.setdefault(u, g)
        return glyphs, table, size
    raise SystemExit("not a PSF1 font")


glyphs, table, size = load(sys.argv[1])
if size != 8:
    raise SystemExit("not an 8x8 font")
out = bytearray()
for c in list(range(0x20, 0x7F)) + list(range(0xA0, 0x100)):
    out += glyphs[table.get(c, c)]
open(sys.argv[2], "wb").write(out)
print(len(out), "bytes")
