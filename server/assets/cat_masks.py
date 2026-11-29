#!/usr/bin/env python3
"""cat_masks.py: MiSTer-Kun, the MiSTer FPGA cat by HeWhoIsRed (free to use:
MiSTer-devel's MkDocs_MiSTer, its LICENSE; the cat from its
docs/assets/combined_logo_mascot_fullcolor_horzontal_leftcat.svg; see
README.md) as three masks
the pages colour with their theme (ui_style.go .mcat): its lines, its fur and
its pink parts; its outer white rim left out. Also the tab's icon.

    python3 cat_masks.py MASCOT.png      (PIL only; writes cat-*.png here)

MASCOT.png is the SVG drawn at 950 pixels high with a clear background (the
cat is its first 985 columns), e.g. by a browser's screenshot.
"""
import os
import sys
from collections import deque

from PIL import Image, ImageDraw

src = Image.open(sys.argv[1]).convert('RGBA')
w0, h0 = src.size
alpha = src.getchannel('A')
cols = [max(alpha.crop((x, 0, x + 1, h0)).getdata()) for x in range(w0)]
x0 = next(x for x in range(w0) if cols[x] > 0)
x1 = next(x for x in range(x0 + 50, w0) if cols[x] == 0)
src = src.crop((x0, 0, x1, h0))
H = 80                                   # twice the 40 pixels it is shown at
src = src.resize((round(src.width * H / src.height), H), Image.LANCZOS)
w, h = src.size
px = src.load()


def parts(p):
    """A pixel as (dark, light, pink) shares of its alpha."""
    r, g, b, a = p
    if a == 0:
        return 0, 0, 0
    pink = max(0, min(1, (r - g - 30) / 60))
    lum = min(1, (r + g + b) / 765 / 0.9)  # (its light grey fur is white)
    rest = 1 - pink
    return rest * (1 - lum), rest * lum, pink


# the outside: from the border through what is not the black outline (the
# white rim belongs to it and is left out, but for the outline's soft edge)
dark = [[parts(px[x, y])[0] * px[x, y][3] / 255 for x in range(w)] for y in range(h)]
outside = [[False] * w for _ in range(h)]
q = deque((x, y) for x in range(w) for y in (0, h - 1)) + deque((x, y) for y in range(h) for x in (0, w - 1))
while q:
    x, y = q.popleft()
    if not (0 <= x < w and 0 <= y < h) or outside[y][x] or dark[y][x] > 0.5:
        continue
    outside[y][x] = True
    q.extend(((x + 1, y), (x - 1, y), (x, y + 1), (x, y - 1)))

out = {k: Image.new('L', (w, h), 0) for k in ('line', 'fill', 'acc')}
for y in range(h):
    for x in range(w):
        a = px[x, y][3]
        if a == 0:
            continue
        d, l, p = parts(px[x, y])
        if outside[y][x]:
            near = any(0 <= x + dx < w and 0 <= y + dy < h and dark[y + dy][x + dx] > 0.5
                       for dx in (-1, 0, 1) for dy in (-1, 0, 1))
            if near:
                out['line'].putpixel((x, y), int(a * d))
            continue
        out['line'].putpixel((x, y), int(a * d))
        out['fill'].putpixel((x, y), int(a * l))
        out['acc'].putpixel((x, y), int(a * p))
here = os.path.dirname(os.path.abspath(__file__))
for k, m in out.items():
    img = Image.new('RGBA', (w, h), (0, 0, 0, 0))
    img.putalpha(m)
    img.save(os.path.join(here, 'cat-%s.png' % k), optimize=True)
print('%d x %d' % (w, h))

# the tab's icon: the cat as in the dark theme, on a dark rounded square
# (fixed colours: a browser shows it outside the page's theme)
S = 64
icon = Image.new('RGBA', (S, S), (0, 0, 0, 0))
ImageDraw.Draw(icon).rounded_rectangle((0, 0, S - 1, S - 1), radius=12, fill=(43, 45, 49, 255))
cat = Image.new('RGBA', (w, h), (0, 0, 0, 0))
for k, c in (('fill', (242, 243, 245, 255)), ('acc', (255, 59, 65, 255)), ('line', (12, 12, 16, 255))):
    l = Image.new('RGBA', (w, h), c)
    l.putalpha(out[k])
    cat.alpha_composite(l)
sc = 54 / max(w, h)
cat = cat.resize((round(w * sc), round(h * sc)), Image.LANCZOS)
icon.alpha_composite(cat, ((S - cat.width) // 2, (S - cat.height) // 2))
icon.save(os.path.join(here, 'cat-icon.png'), optimize=True)
