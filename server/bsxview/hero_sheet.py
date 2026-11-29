#!/usr/bin/env python3
"""hero_sheet.py SRC ORIG OUT: a hero redrawn as a picture (five sprites in a
row on flat magenta, at any size, e.g. from an image model; the user
2026-11-28: "gör spritsen på gubbarna mer tydliga") to the game's sheet: 160 x
32, five 32 x 32 frames (idle, step, attack, cast, hurt), at most 15 colours,
each frame placed as the original's (ORIG: the exported heroes/<name>.png).
One scale for all five (the tallest fills 32; one too wide loses its left: a
blade's tip); each pixel the most common colour of its cell; the darks one
outline colour, metal (light, unsaturated) two neutral greys the wardrobe
does not recolour, the rest k-means. Then: ART_IMPORT (bsx_artfiles.go).""" 
import sys, colorsys
from collections import Counter
from PIL import Image

src, orig, out = sys.argv[1:4]
im = Image.open(src).convert('RGB'); W, H = im.size; px = im.load()
def mag(c):
    if c[0] > 170 and c[1] < 110 and c[2] > 170 and abs(c[0] - c[2]) < 90:
        return True
    h, s, v = colorsys.rgb_to_hsv(*(x / 255 for x in c))   # its fringe on the outline
    return 0.79 < h < 0.875 and s > 0.85 and v >= 0.25
def white(c): return c[0] > 235 and c[1] > 235 and c[2] > 235
def bg(c): return mag(c)            # (white only outside the band)
rows = [y for y in range(H) if sum(1 for x in range(0, W, 7) if mag(px[x, y])) > len(range(0, W, 7)) * 0.3]
y0, y1 = rows[0], rows[-1]
cols = [x for x in range(W) if any(not bg(px[x, y]) for y in range(y0 + 2, y1 - 1, 2))]
segs = []
for x in cols:
    if segs and x - segs[-1][1] <= 3: segs[-1][1] = x
    else: segs.append([x, x])
while True:                       # a narrow piece (sparks) joins the nearest figure
    small = [i for i, sg in enumerate(segs) if sg[1] - sg[0] < 60]
    if not small or len(segs) == 1:
        break
    i = small[0]
    gl = segs[i][0] - segs[i - 1][1] if i > 0 else 1 << 30
    gr = segs[i + 1][0] - segs[i][1] if i + 1 < len(segs) else 1 << 30
    j = i - 1 if gl <= gr else i + 1
    segs[min(i, j)] = [min(segs[i][0], segs[j][0]), max(segs[i][1], segs[j][1])]
    del segs[max(i, j)]
segs = segs[:5]
boxes = []
for a, b in segs:
    ys = [y for y in range(y0 + 2, y1 - 1) if any(not bg(px[x, y]) for x in range(a, b + 1))]
    boxes.append((a, ys[0], b, ys[-1]))
S = max(bx[3] - bx[1] + 1 for bx in boxes) / 32.0      # one scale: the tallest fits 32
print('scale %.2f' % S)
def cell(x0, y0):
    """the cell's colour: the most common, or None (clear)"""
    c = Counter()
    for y in range(int(y0 + S * .2), int(y0 + S * .8) + 1):
        for x in range(int(x0 + S * .2), int(x0 + S * .8) + 1):
            if 0 <= x < W and 0 <= y < H:
                p = px[x, y]
                c['bg' if bg(p) else (p[0] >> 3, p[1] >> 3, p[2] >> 3)] += 1
    if not c: return None
    k, n = c.most_common(1)[0]
    if k == 'bg' and n * 2 >= sum(c.values()): return None
    if k == 'bg': k = [kk for kk, _ in c.most_common() if kk != 'bg'][0]
    return tuple(v << 3 | v >> 2 for v in k)
frames = []
for (a, t, b, bot) in boxes:
    w = int(round((b - a + 1) / S)); h = int(round((bot - t + 1) / S))
    f = [[cell(a + x * S, bot + 1 - (h - y) * S) for x in range(w)] for y in range(h)]
    frames.append(f)
# 15 colours for all: the darks (the outline) one colour, the rest by
# k-means over the cells' colours (weighted by the square root of their
# count, so the small materials keep their shades), snapped to 15 bits
import math, random
def val(c): return max(c) / 255
allc = Counter(c for f in frames for r in f for c in r if c)
import colorsys
def sat(c): return colorsys.rgb_to_hsv(*(v / 255 for v in c))[1]
dark = [c for c in allc if val(c) < 0.2]
greys = {c: n for c, n in allc.items() if val(c) >= 0.45 and sat(c) < 0.25}   # metal: a blade
light = {c: n for c, n in allc.items() if val(c) >= 0.2 and c not in greys}
dk = tuple(int(sum(c[k] * allc[c] for c in dark) / max(1, sum(allc[c] for c in dark))) for k in range(3))
pts = list(light.items())
random.seed(1)
cent = [c for c, _ in sorted(pts, key=lambda t: -t[1])[:1]]
NK = 14 - (2 if greys else 0)
while len(cent) < NK:                      # k-means++ start
    d = [min(sum((a - b) ** 2 for a, b in zip(c, m)) for m in cent) * math.sqrt(n) for c, n in pts]
    r = random.random() * sum(d)
    for (c, n), dd in zip(pts, d):
        r -= dd
        if r <= 0:
            cent.append(c); break
for _ in range(40):
    groups = [[] for _ in cent]
    for c, n in pts:
        k = min(range(len(cent)), key=lambda i: sum((a - b) ** 2 for a, b in zip(c, cent[i])))
        groups[k].append((c, math.sqrt(n)))
    cent = [tuple(sum(c[j] * w for c, w in g) / sum(w for _, w in g) for j in range(3)) if g else cent[i] for i, g in enumerate(groups)]
pal = [dk] + [tuple(int(v) for v in c) for c in cent]
if greys:                                  # the metal: its light and its shade
    gs = sorted(greys, key=val)
    half = len(gs) // 2 or 1
    for part in (gs[:half], gs[half:] or gs[:half]):
        w = sum(greys[c] for c in part)
        g = int(sum(sum(c) / 3 * greys[c] for c in part) / w)   # neutral: no hue the wardrobe recolours
        pal.append((g, g, g))
pal = [tuple((v >> 3) << 3 | v >> 5 for v in c) for c in pal]
def near(c): return min(pal, key=lambda p: (p[0]-c[0])**2*3 + (p[1]-c[1])**2*4 + (p[2]-c[2])**2*2)
# placement: as the original frames (their bottom, their middle)
o = Image.open(orig).convert('RGBA')
sheet = Image.new('RGBA', (160, 32), (0, 0, 0, 0))
for i, f in enumerate(frames):
    h, w = len(f), len(f[0])
    ob = o.crop((i * 32, 0, i * 32 + 32, 32)).getbbox()
    cut = 0
    if w > 32:                       # too wide: its left (the blade's tip) cut
        cut = w - 32; w = 32
    mid = (ob[0] + ob[2]) / 2
    x0 = int(round(mid - w / 2)); x0 = max(0, min(32 - w, x0))
    y0 = ob[3] - h; y0 = max(0, y0)
    for y in range(h):
        for x in range(w):
            c = f[y][x + cut]
            if c and 0 <= y0 + y < 32:
                sheet.putpixel((i * 32 + x0 + x, y0 + y), near(c) + (255,))
    print('frame %d: %d x %d at %d,%d (cut %d), original box %s' % (i, w + cut, h, x0, y0, cut, ob))
sheet.save(out)
for c in sorted(pal, key=lambda c: sum(c)):
    hh, ss, vv = colorsys.rgb_to_hsv(*(v / 255 for v in c))
    print('#%02X%02X%02X hue %3d sat %.2f val %.2f' % (c + (hh * 360, ss, vv)))
