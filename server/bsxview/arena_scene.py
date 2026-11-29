#!/usr/bin/env python3
"""arena_scene.py: a drawn arena as a battlefield part ("NPS1") for battle.s,
as the drawn scene's: BG2 rows 0-17 in palettes 5-6, the marble under the
windows (rows 18-27) the drawn scene's byte for byte, and a pulse.

  cave     the arena's duels (the user 2026-11-28: "den vill jag ha i pvp"):
           the flames flicker, the water shimmers
  seraph   Seraph Vorn's: a ruined temple in the clouds; the sunlight breathes
  abyssal  the Abyssal Maw's: a sunken temple; the water shimmers
           (the user 2026-11-29: "2 nya arena bilder ... använda dom på
           bossarna")

    python3 arena_scene.py NAME [PICTURE]   (PICTURE: a 16:9 picture made
                                             256 x 144 into art/arenas/NAME.png,
                                             each pixel its cell's most common
                                             colour; then the part)

Its tiles: each in one of two palettes (the tiles grouped by their colours,
k-means, then each tile in the palette that draws it best), 15 colours each
by k-means, no dither; the least alike tiles merged until 351 are left (512
with the clear one and the marble's 160). Writes art/scene_NAME.bin.
"""
import colorsys
import math
import os
import random
import struct
import sys
from collections import Counter

from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
ART = os.path.join(HERE, 'art')
W, H = 256, 144
TILES = 351


def src_path(name):
    return os.path.join(ART, 'arenas', name + '.png')


def from_picture(name, path):
    im = Image.open(path).convert('RGB')
    if im.size == (W, H):
        out = im
    else:
        px = im.load()
        sx, sy = im.width / W, im.height / H
        out = Image.new('RGB', (W, H))
        for y in range(H):
            for x in range(W):
                c = Counter()
                for yy in range(int((y + .2) * sy), int((y + .8) * sy) + 1):
                    for xx in range(int((x + .2) * sx), int((x + .8) * sx) + 1):
                        p = px[min(xx, im.width - 1), min(yy, im.height - 1)]
                        c[(p[0] >> 2, p[1] >> 2, p[2] >> 2)] += 1
                k = c.most_common(1)[0][0]
                out.putpixel((x, y), tuple(v << 2 | v >> 4 for v in k))
    os.makedirs(os.path.dirname(src_path(name)), exist_ok=True)
    out.save(src_path(name))
    print('art/arenas/%s.png from %s' % (name, os.path.basename(path)))


def snes(c):
    return tuple(((int(v) >> 3) << 3) | (int(v) >> 5) for v in c)


def d2(a, b):
    return (a[0] - b[0]) ** 2 * 3 + (a[1] - b[1]) ** 2 * 4 + (a[2] - b[2]) ** 2 * 2


def kmeans(pts, k, seed, rounds=30):
    """k centres for pts ((colour, weight)), started k-means++"""
    if len(pts) <= k:
        return [c for c, _ in pts]
    random.seed(seed)
    cent = [max(pts, key=lambda t: t[1])[0]]
    while len(cent) < k:
        d = [min(d2(c, m) for m in cent) * w for c, w in pts]
        r = random.random() * sum(d)
        for (c, w), dd in zip(pts, d):
            r -= dd
            if r <= 0:
                cent.append(c)
                break
        else:
            cent.append(pts[-1][0])
    for _ in range(rounds):
        g = [[] for _ in cent]
        for c, w in pts:
            g[min(range(len(cent)), key=lambda i: d2(c, cent[i]))].append((c, w))
        cent = [tuple(sum(c[j] * w for c, w in gg) / sum(w for _, w in gg) for j in range(3)) if gg else cent[i]
                for i, gg in enumerate(g)]
    return cent


def tile4(idx):
    out = bytearray(32)
    for y in range(8):
        for x in range(8):
            v = idx[y * 8 + x]
            for p in range(4):
                if v >> p & 1:
                    out[(p >> 1) * 16 + y * 2 + (p & 1)] |= 0x80 >> x
    return bytes(out)


def pal_bytes(p):
    return b''.join(struct.pack('<H', (c[0] >> 3) | (c[1] >> 3) << 5 | (c[2] >> 3) << 10) for c in p)


def hsv(c):
    return colorsys.rgb_to_hsv(*(x / 255 for x in c))


# the pulses: per palette colour, a factor for each of the 8 steps
FLICK = [1.0, 1.10, 0.94, 1.14, 1.02, 0.90, 1.08, 0.97]     # flames
SHIM = [1.0, 1.04, 1.08, 1.04, 1.0, 0.96, 0.93, 0.96]       # water's light
BREATH = [1.0, 1.02, 1.04, 1.05, 1.04, 1.02, 1.0, 0.99]     # sunlight (gentle: much of the picture)


def pulse_of(name, c):
    h, s, v = hsv(c)
    if name == 'cave':
        if 0.03 <= h <= 0.17 and s > 0.35 and v > 0.85:
            return FLICK
        if 0.5 <= h <= 0.8 and v > 0.6:
            return SHIM
    elif name == 'seraph':
        if v > 0.82 and (h <= 0.17 or h >= 0.9 or s < 0.25):
            return BREATH
    elif name == 'abyssal':
        if 0.3 <= h <= 0.55 and v > 0.55:
            return SHIM
    return None


def build(name):
    im = Image.open(src_path(name)).convert('RGB')
    px = im.load()
    tiles_px = [[px[(i % 32) * 8 + x, (i // 32) * 8 + y] for y in range(8) for x in range(8)] for i in range(576)]
    # two palettes: the tiles grouped by their mean colour, the palettes from
    # their pixels, then each tile in the one that draws it best (twice)
    means = [tuple(sum(p[j] for p in t) / 64 for j in range(3)) for t in tiles_px]
    gc = kmeans([(m, 1) for m in means], 2, 3)
    group = [min((0, 1), key=lambda g: d2(m, gc[g])) for m in means]
    pals = None
    for _ in range(3):
        pals = []
        for g in (0, 1):
            cols = Counter(p for i, t in enumerate(tiles_px) if group[i] == g for p in t)
            pts = [(c, math.sqrt(n)) for c, n in cols.items()]
            pals.append([(0, 0, 0)] + [snes(c) for c in kmeans(pts, 15, 7 + g)])
        err = lambda t, g: sum(min(d2(p, q) for q in pals[g][1:]) for p in t)
        group = [min((0, 1), key=lambda g: err(t, g)) for t in tiles_px]
    near = {}

    def idx(c, g):
        if (c, g) not in near:
            near[c, g] = 1 + min(range(15), key=lambda i: d2(c, pals[g][1 + i]))
        return near[c, g]
    tiles = [tuple(idx(p, group[i]) for p in t) for i, t in enumerate(tiles_px)]

    def flips(t):
        rows = [t[y * 8:y * 8 + 8] for y in range(8)]
        h = tuple(v for r in rows for v in r[::-1])
        v = tuple(v for r in rows[::-1] for v in r)
        hv = tuple(v for r in rows[::-1] for v in r[::-1])
        return [(t, 0), (h, 0x4000), (v, 0x8000), (hv, 0xC000)]
    key, uniq, count, place = {}, [], [], []
    for i, t in enumerate(tiles):
        g = group[i]
        for f, bits in flips(t):
            if (f, g) in key:
                u, b0 = key[f, g]
                place.append((u, b0 ^ bits))
                count[u] += 1
                break
        else:
            key[t, g] = (len(uniq), 0)
            uniq.append((t, g))
            count.append(1)
            place.append((len(uniq) - 1, 0))
    # the merging: clusters of alike tiles, each shown by its medoid (the
    # member nearest to all its places), the cheapest merge first (the
    # distance of their tiles times the smaller one's places), the costs
    # again after each merge
    import heapq
    n = len(uniq)
    # (with the difference of their textures: how much each pixel differs
    # from its right and lower neighbours; else a flat tile, near the mean
    # of many textured ones, takes their places)
    def texture(t, pal):
        e = 0
        for y in range(8):
            for x in range(8):
                c = pal[t[y * 8 + x]]
                if x < 7:
                    e += d2(c, pal[t[y * 8 + x + 1]])
                if y < 7:
                    e += d2(c, pal[t[y * 8 + x + 8]])
        return e
    T = [texture(t, pals[g]) for t, g in uniq]
    D = [[0] * n for _ in range(n)]
    for a in range(n):
        ta, ga = uniq[a]
        pa = pals[ga]
        for b in range(a + 1, n):
            tb, gb = uniq[b]
            if ga == gb:
                D[a][b] = D[b][a] = sum(d2(pa[x], pa[y]) for x, y in zip(ta, tb)) + abs(T[a] - T[b])
    members = {u: [u] for u in range(n)}
    rep = {u: u for u in range(n)}
    cnt = {u: count[u] for u in range(n)}
    ver = {u: 0 for u in range(n)}
    heap = []

    def push(a, b):
        if uniq[a][1] == uniq[b][1]:
            heapq.heappush(heap, (D[rep[a]][rep[b]] * min(cnt[a], cnt[b]), a, b, ver[a], ver[b]))
    alive = set(range(n))
    for a in range(n):
        for b in range(a + 1, n):
            push(a, b)
    while len(alive) > TILES and heap:
        _, a, b, va, vb = heapq.heappop(heap)
        if a not in alive or b not in alive or ver[a] != va or ver[b] != vb:
            continue
        ms = members[a] + members[b]
        best = min(ms, key=lambda m: sum(count[x] * D[m][x] for x in ms))
        members[a], rep[a], cnt[a] = ms, best, cnt[a] + cnt[b]
        ver[a] += 1
        alive.discard(b)
        del members[b]
        for c in alive:
            if c != a:
                push(min(a, c), max(a, c)) if False else push(a, c)
    owner = {}
    for c in alive:
        for m in members[c]:
            owner[m] = c

    def root(u):
        return rep[owner[u]]
    used = sorted({root(u) for u, _ in place})
    num = {u: i + 1 for i, u in enumerate(used)}
    print('%s: %d unique tiles, %d after merging' % (name, n, len(used)))
    tbytes = [bytes(32)] + [tile4(uniq[u][0]) for u in used]
    mp = []
    for i, (u, bits) in enumerate(place):
        r = root(u)
        mp.append(num[r] | (5 + group[i]) << 10 | (bits if r == u else 0))
    drawn = open(os.path.join(ART, 'scene.bin'), 'rb').read()
    nt, mapoff, paloff, pulseoff, steps = struct.unpack_from('<HHHHH', drawn, 4)
    remap = {}
    for k in range(18 * 32, 28 * 32):
        m = struct.unpack_from('<H', drawn, mapoff + k * 2)[0]
        t = m & 0x3FF
        if t not in remap:
            tbytes.append(drawn[16 + t * 32:16 + t * 32 + 32])
            remap[t] = len(tbytes) - 1
        mp.append(m & ~0x3FF | remap[t])
    if len(tbytes) > 512:
        sys.exit('%d tiles' % len(tbytes))
    pulse = bytearray()
    lit = 0
    for k in range(8):
        for g in (0, 1):
            cols = []
            for i, c in enumerate(pals[g]):
                f = pulse_of(name, c) if i else None
                if f and k == 0:
                    lit += 1
                cols.append(snes(tuple(min(255, x * (f[k] if f else 1)) for x in c)))
            pulse += pal_bytes(cols)
    out = bytearray(16)
    out[0:4] = b'NPS1'
    mo = 16 + len(tbytes) * 32
    po = mo + len(mp) * 2
    pu = po + 3 * 32
    struct.pack_into('<HHHHH', out, 4, len(tbytes), mo, po, pu, 8)
    for t in tbytes:
        out += t
    for m in mp:
        out += struct.pack('<H', m)
    out += pal_bytes(pals[0]) + pal_bytes(pals[1]) + drawn[paloff + 64:paloff + 96]
    out += pulse
    open(os.path.join(ART, 'scene_%s.bin' % name), 'wb').write(out)
    print('scene_%s.bin: %d bytes, %d tiles, %d colours in its pulse' % (name, len(out), len(tbytes), lit))


if __name__ == '__main__':
    if len(sys.argv) < 2 or sys.argv[1] not in ('cave', 'seraph', 'abyssal'):
        sys.exit('arena_scene.py cave|seraph|abyssal [PICTURE]')
    if len(sys.argv) > 2:
        from_picture(sys.argv[1], sys.argv[2])
    build(sys.argv[1])
