#!/usr/bin/env python3
"""boss_sheet.py IDLE ATTACK PREFIX: a boss redrawn as two pictures (idle and
attack on flat magenta, at any size, e.g. from an image model) to the game's
size: both cut from one window (the two together) and scaled alike so the
taller fills 136 (the wider at most 200): the boss stays put between them;
each pixel the most common colour of its cell; the darks one outline colour,
the rest 47 by k-means. Writes PREFIX_idle.png and PREFIX_attack.png (clear
around); then ART_IMPORT (bsx_artfiles.go) fits them to the SNES.
"""
import colorsys, math, random, sys
from collections import Counter
from PIL import Image
def bg(c):
    if c[0] > 170 and c[1] < 110 and c[2] > 170 and abs(c[0]-c[2]) < 90: return True
    h,s,v = colorsys.rgb_to_hsv(*(x/255 for x in c)); return 0.79 < h < 0.875 and s > 0.85 and v >= 0.25
IDLE, ATTACK, PREFIX = sys.argv[1:4]
def box(path):
    im = Image.open(path).convert('RGB'); px = im.load()
    xs, ys = [], []
    for y in range(0, im.height, 2):
        for x in range(0, im.width, 2):
            if not bg(px[x, y]): xs.append(x); ys.append(y)
    return min(xs), min(ys), max(xs) + 2, max(ys) + 2
b1, b2 = box(IDLE), box(ATTACK)
X0, Y0, X1, Y1 = min(b1[0], b2[0]), min(b1[1], b2[1]), max(b1[2], b2[2]), max(b1[3], b2[3])
S = max((Y1 - Y0) / 136.0, (X1 - X0) / 200.0)
W, H = math.ceil((X1 - X0) / S), math.ceil((Y1 - Y0) / S)
print('scale %.2f -> %d x %d' % (S, W, H))
frames = {}
for n, path in (('idle', IDLE), ('attack', ATTACK)):
    im = Image.open(path).convert('RGB'); px = im.load()
    f = [[None] * W for _ in range(H)]
    for y in range(H):
        for x in range(W):
            c = Counter()
            for yy in range(int(Y0 + (y + .2) * S), min(im.height, int(Y0 + (y + .8) * S) + 1)):
                for xx in range(int(X0 + (x + .2) * S), min(im.width, int(X0 + (x + .8) * S) + 1)):
                    p = px[xx, yy]
                    c['bg' if bg(p) else (p[0] >> 3, p[1] >> 3, p[2] >> 3)] += 1
            if not c: continue
            k, m = c.most_common(1)[0]
            if k == 'bg' and m * 2 >= sum(c.values()): continue
            if k == 'bg': k = [kk for kk, _ in c.most_common() if kk != 'bg'][0]
            f[y][x] = tuple(v << 3 | v >> 2 for v in k)
    frames[n] = f
# colours: the darks one, the rest k-means (48), weighted by sqrt(count)
allc = Counter(c for f in frames.values() for r in f for c in r if c)
val = lambda c: max(c) / 255
dark = [c for c in allc if val(c) < 0.16]
dk = tuple(int(sum(c[k] * allc[c] for c in dark) / sum(allc[c] for c in dark)) for k in range(3))
pts = [(c, n) for c, n in allc.items() if val(c) >= 0.16]
random.seed(2)
cent = [max(pts, key=lambda t: t[1])[0]]
while len(cent) < 47:
    d = [min(sum((a - b) ** 2 for a, b in zip(c, m)) for m in cent) * math.sqrt(n) for c, n in pts]
    r = random.random() * sum(d)
    for (c, n), dd in zip(pts, d):
        r -= dd
        if r <= 0: cent.append(c); break
for _ in range(25):
    g = [[] for _ in cent]
    for c, n in pts:
        g[min(range(len(cent)), key=lambda i: sum((a - b) ** 2 for a, b in zip(c, cent[i])))].append((c, math.sqrt(n)))
    cent = [tuple(sum(c[j] * w for c, w in gg) / sum(w for _, w in gg) for j in range(3)) if gg else cent[i] for i, gg in enumerate(g)]
pal = [dk] + [tuple(int(v) for v in c) for c in cent]
pal = [tuple((v >> 3) << 3 | v >> 5 for v in c) for c in pal]
near = {}
def nc(c):
    if c not in near:
        near[c] = dk if val(c) < 0.16 else min(pal[1:], key=lambda p: (p[0]-c[0])**2*3 + (p[1]-c[1])**2*4 + (p[2]-c[2])**2*2)
    return near[c]
for n, f in frames.items():
    out = Image.new('RGBA', (W, H), (0, 0, 0, 0))
    for y in range(H):
        for x in range(W):
            if f[y][x]: out.putpixel((x, y), nc(f[y][x]) + (255,))
    out.save('%s_%s.png' % (PREFIX, n))
print(len(pal), 'colours')
