#!/usr/bin/env python3
"""battle_art.py: the boss fight's graphics from concept art (pictures made
with an image generator; ROADMAP 6 E2): scaled down to the SNES's size,
outlined, given palettes per 8 x 8 tile, and written as the parts the
program fetches from fast channels (bsx_battle.go):

  art/scene.bin    "NPS1": the battlefield (Heavenly Core, BG2) with the
                   marble under the windows, its palettes and the light's
                   pulse (8 steps of the bright colours)
  art/heroes.bin   "NPH1": four heroes x five poses (32 x 32 sprites), the
                   pointing hand, shadow, light motes, a chest, a crystal,
                   digits; sprite palettes 0-6
  art/fx1.bin, art/fx2.bin  "NPX1": the spells' effects, six each, up to
                   eight frames of 32 x 32, a palette each
  art/boss_<name>.bin  "NPF1": a boss's frames (idle, attack) as "NPI2"
                   pictures in four palettes, transparent

    python3 battle_art.py CONCEPT_DIR      (PIL only)
Only its subfolders are read (bosses, heroes, backgrounds, effects, ui,
extras). The concept pictures stay outside the project: only the converted
binaries are written here.
"""
import math
import os
import struct
import sys

from PIL import Image, ImageChops

if len(sys.argv) != 2:
    sys.exit('usage: battle_art.py CONCEPT_DIR')
SRC = sys.argv[1]
OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'art')
HERE = os.path.dirname(os.path.abspath(__file__))


def path(*p):
    return os.path.join(SRC, *p)


# ---------------------------------------------------------------- colours

def snes(c):
    """a colour as the SNES has it (5 bits a channel), back in 8 bits"""
    return tuple((v >> 3) << 3 | (v >> 5) for v in c)


def bgr(c):
    return (c[0] >> 3) | (c[1] >> 3) << 5 | (c[2] >> 3) << 10


def dist(a, b):
    return (a[0] - b[0]) ** 2 * 3 + (a[1] - b[1]) ** 2 * 4 + (a[2] - b[2]) ** 2 * 2


def median_cut(px, n):
    boxes = [list(px)]
    while len(boxes) < n:
        best, bi, bc = -1, 0, 0
        for i, b in enumerate(boxes):
            if len(b) < 2:
                continue
            for c in range(3):
                lo = min(p[c] for p in b)
                hi = max(p[c] for p in b)
                if hi - lo > best:
                    best, bi, bc = hi - lo, i, c
        if best <= 0:
            break
        b = sorted(boxes[bi], key=lambda p: p[bc])
        m = len(b) // 2
        boxes[bi:bi + 1] = [b[:m], b[m:]]
    out = [tuple(sum(p[c] for p in b) // len(b) for c in range(3)) for b in boxes if b]
    while len(out) < n:
        out.append((0, 0, 0))
    out = [snes(c) for c in out]
    out.sort(key=lambda c: c[0] * 3 + c[1] * 4 + c[2] * 2)   # dark to light
    return out


def nearest(p, pal):
    bi, bd = 0, 1 << 60
    for i, q in enumerate(pal):
        d = dist(p, q)
        if d < bd:
            bi, bd = i, d
    return bi


# ---------------------------------------------------------------- pictures

def opaque(img):
    """alpha to 0/255"""
    img = img.convert('RGBA')
    px = img.load()
    for y in range(img.height):
        for x in range(img.width):
            r, g, b, a = px[x, y]
            px[x, y] = (r, g, b, 255) if a >= 128 else (0, 0, 0, 0)
    return img


def scale(img, s):
    """img (RGBA, 0/255 alpha) scaled by s with a box filter weighted by alpha"""
    w, h = max(1, round(img.width * s)), max(1, round(img.height * s))
    pre = Image.new('RGBA', img.size)
    sp, pp = img.load(), pre.load()
    for y in range(img.height):
        for x in range(img.width):
            r, g, b, a = sp[x, y]
            pp[x, y] = (r * a // 255, g * a // 255, b * a // 255, a)
    small = pre.resize((w, h), Image.BOX)
    p = small.load()
    for y in range(h):
        for x in range(w):
            r, g, b, a = p[x, y]
            p[x, y] = (0, 0, 0, 0) if a < 110 else (min(255, r * 255 // a), min(255, g * 255 // a), min(255, b * 255 // a), 255)
    return small


def outline(img, k=(4, 5, 3)):
    """the edge pixels a deep shade of themselves (a clean outline)"""
    px = img.load()
    w, h = img.size
    edge = []
    for y in range(h):
        for x in range(w):
            if px[x, y][3]:
                for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1)):
                    xx, yy = x + dx, y + dy
                    if not (0 <= xx < w and 0 <= yy < h) or px[xx, yy][3] == 0:
                        edge.append((x, y))
                        break
    for x, y in edge:
        r, g, b, a = px[x, y]
        px[x, y] = (r // k[0] + 8, g // k[1] + 4, b // k[2] + 14, 255)
    return img


def place(img, w, h, ax='center', ay='bottom'):
    """img on a clear w x h canvas (cropped if larger)"""
    out = Image.new('RGBA', (w, h), (0, 0, 0, 0))
    x = {'left': 0, 'center': (w - img.width) // 2, 'right': w - img.width}[ax]
    y = {'top': 0, 'center': (h - img.height) // 2, 'bottom': h - img.height}[ay]
    out.paste(img, (x, y), img)
    return out


def pixels(img):
    px = img.load()
    return [px[x, y][:3] for y in range(img.height) for x in range(img.width) if px[x, y][3]]


def index_sprite(img, pal):
    """palette indexes (1-15, 0 clear) for an RGBA picture"""
    px = img.load()
    return [[(nearest(px[x, y][:3], pal) + 1) if px[x, y][3] else 0 for x in range(img.width)] for y in range(img.height)]


def tile4(idx, x0, y0):
    b = bytearray(32)
    for y in range(8):
        for x in range(8):
            v = idx[y0 + y][x0 + x]
            bit = 0x80 >> x
            for pl in range(4):
                if v >> pl & 1:
                    b[(pl >> 1) * 16 + y * 2 + (pl & 1)] |= bit
    return bytes(b)


def palette_words(pal):
    """16 colours BGR555: colour 0 clear, then the 15"""
    return struct.pack('<16H', 0, *[bgr(c) for c in pal[:15]] + [0] * (15 - len(pal[:15])))


# tile palettes for BGs: n palettes of 15 colours, each tile the one that fits
def tile_palettes(img, npal):
    """img RGBA (w, h multiples of 8) -> (index rows, the tile's palette,
    palettes); clear pixels index 0"""
    w, h = img.size
    px = img.load()
    tw, th = w // 8, h // 8
    tiles = []
    for ty in range(th):
        for tx in range(tw):
            tiles.append([px[tx * 8 + x, ty * 8 + y][:3] for y in range(8) for x in range(8) if px[tx * 8 + x, ty * 8 + y][3]])
    used = [i for i, t in enumerate(tiles) if t]
    means = [tuple(sum(p[c] for p in t) // len(t) for c in range(3)) if t else (0, 0, 0) for t in tiles]
    centres = median_cut([means[i] for i in used], npal)
    group = [nearest(m, centres) for m in means]
    pals = None
    for rnd in range(5):
        pals = []
        for g in range(npal):
            pix = [p for i in used if group[i] == g for p in tiles[i]]
            pals.append(median_cut(pix, 15) if pix else [(0, 0, 0)] * 15)
        for i in used:
            best, bc = 0, 1 << 62
            for g, pal in enumerate(pals):
                c = sum(dist(p, pal[nearest(p, pal)]) for p in tiles[i])
                if c < bc:
                    best, bc = g, c
            group[i] = best
    idx = [[0] * w for _ in range(h)]
    for y in range(h):
        for x in range(w):
            if px[x, y][3]:
                idx[y][x] = nearest(px[x, y][:3], pals[group[(y // 8) * tw + x // 8]]) + 1
    return idx, group, pals


def npi2(img, npal):
    """a picture (RGBA) as an "NPI2" block (bsx_pic.go), clear tiles tile 0,
    identical ones once"""
    w, h = (img.width + 7) // 8 * 8, (img.height + 7) // 8 * 8
    img = place(img, w, h, 'left', 'top')
    idx, group, pals = tile_palettes(img, npal)
    tw, th = w // 8, h // 8
    tiles, seen, mp = [], {}, []
    for ty in range(th):
        for tx in range(tw):
            t = tile4(idx, tx * 8, ty * 8)
            if t == bytes(32):
                mp.append(0)
                continue
            if t not in seen:
                tiles.append(t)
                seen[t] = len(tiles)
            mp.append(seen[t] | (group[ty * tw + tx] + 1) << 10)
    out = bytearray(72)
    out[0:4] = b'NPI2'
    out[4], out[5] = tw, th
    struct.pack_into('<H', out, 6, len(tiles))
    out[8] = npal
    for i in range(16, 72):
        out[i] = 0x20
    for p in pals:
        out += palette_words(p)
    for m in mp:
        out += struct.pack('<H', m)
    for t in tiles:
        out += t
    return bytes(out), len(tiles)


# ---------------------------------------------------------------- segmenting strips

def frames_of(img, band=8, widest=70):
    """the frames in a strip, left to right: the label's remains (parts that
    stay in the top band rows) dropped; the frames found from the columns
    under the band: slivers of a few pixels go to the nearest frame, a span
    wider than `widest` is split where it is thinnest"""
    img = opaque(img)
    px = img.load()
    w, h = img.size
    seen = [[False] * w for _ in range(h)]
    for y in range(h):
        for x in range(w):
            if px[x, y][3] and not seen[y][x]:
                stack, part = [(x, y)], []
                seen[y][x] = True
                while stack:
                    cx, cy = stack.pop()
                    part.append((cx, cy))
                    for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1)):
                        nx, ny = cx + dx, cy + dy
                        if 0 <= nx < w and 0 <= ny < h and px[nx, ny][3] and not seen[ny][nx]:
                            seen[ny][nx] = True
                            stack.append((nx, ny))
                if max(p[1] for p in part) < band or len(part) < 3:
                    for p in part:
                        px[p[0], p[1]] = (0, 0, 0, 0)
    occ = [sum(1 for y in range(band, h) if px[x, y][3]) for x in range(w)]
    spans, x = [], 0
    while x < w:
        if occ[x]:
            s0 = x
            while x < w and occ[x]:
                x += 1
            spans.append([s0, x])
        else:
            x += 1
    # slivers to the nearest neighbour
    changed = True
    while changed:
        changed = False
        for i, (s0, e) in enumerate(spans):
            if e - s0 <= 4 and len(spans) > 1:
                left = s0 - spans[i - 1][1] if i > 0 else 1 << 30
                right = spans[i + 1][0] - e if i + 1 < len(spans) else 1 << 30
                if left <= right:
                    spans[i - 1][1] = e
                else:
                    spans[i + 1][0] = s0
                del spans[i]
                changed = True
                break
    # too wide: split at the thinnest column (pieces of 20 at least)
    out_spans = []
    todo = list(spans)
    while todo:
        s0, e = todo.pop(0)
        if e - s0 > widest:
            cut = min(range(s0 + 20, e - 20), key=lambda c: (occ[c], abs(c - (s0 + e) // 2)))
            todo[0:0] = [[s0, cut], [cut, e]]
        else:
            out_spans.append([s0, e])
    out = []
    for s0, e in out_spans:
        f = img.crop((s0, 0, e, h))
        bb = f.getbbox()
        if bb:
            out.append(f.crop(bb))
    return out


# ---------------------------------------------------------------- the heroes

HEROES = ['cael', 'veyra', 'brann', 'astra']   # knight, mage, ranger, cleric (the server's order)
POSES = ['idle', 'step', 'attack', 'cast', 'hurt']


def hero_sprites():
    """per hero five 32 x 32 sprites (index rows) and one palette"""
    out = []
    for name in HEROES:
        imgs = {p: opaque(Image.open(path('heroes', '%s_%s.png' % (name, p)))) for p in POSES}
        imgs = {p: im.crop(im.getbbox()) for p, im in imgs.items()}
        s = 31.0 / imgs['idle'].height       # the same scale for every pose
        poses = {}
        for p in POSES:
            sm = outline(scale(imgs[p], s))
            if sm.width > 32:                # the front (left) cut
                sm = sm.crop((sm.width - 32, 0, sm.width, sm.height))
            poses[p] = place(sm, 32, 32, 'right', 'bottom')
        pal = median_cut([c for p in POSES for c in pixels(poses[p])], 15)
        out.append(([index_sprite(poses[p], pal) for p in POSES], pal))
    return out


def ui_sprites():
    """the pointing hand (16), shadow (16), three light motes (8), a crystal
    (16), a chest (32): RGBA"""
    icons = opaque(Image.open(path('ui', 'bars_icons.png')))
    hand = icons.crop((0, 10, 30, 38))     # the pointing hand (its glove: 28 x 23)
    hand = hand.crop(hand.getbbox())
    hand = place(outline(scale(hand, 15.0 / max(hand.size))), 16, 16, 'center', 'center')
    shadow = Image.new('RGBA', (16, 16), (0, 0, 0, 0))
    for y in range(16):
        for x in range(16):
            if ((x - 7.5) / 7.5) ** 2 + ((y - 12) / 2.6) ** 2 <= 1:
                shadow.putpixel((x, y), (16, 12, 24, 255))
    motes = []
    for k, (core, ray) in enumerate((((255, 255, 240), 1), ((255, 244, 180), 2), ((255, 232, 120), 3))):
        m = Image.new('RGBA', (8, 8), (0, 0, 0, 0))
        for r in range(ray + 1):
            for x, y in ((3 - r, 3), (4 + r, 3), (3, 3 - r), (3, 4 + r)):
                if 0 <= x < 8 and 0 <= y < 8:
                    m.putpixel((x, y), (255, 224, 96, 255) if r else core + (255,))
        m.putpixel((3, 3), core + (255,))
        m.putpixel((4, 4), core + (255,))
        motes.append(m)
    props = opaque(Image.open(path('extras', 'props.png')))
    chest = props.crop((6, 0, 50, 46))   # (the picture has a line at its left edge)
    chest = chest.crop(chest.getbbox())
    chest = place(outline(scale(chest, 30.0 / max(chest.size))), 32, 32, 'center', 'bottom')
    crystal = props.crop((100, 0, 130, 60))
    crystal = crystal.crop(crystal.getbbox())
    crystal = place(scale(crystal, 15.0 / max(crystal.size)), 16, 16, 'center', 'center')
    return hand, shadow, motes, crystal, chest


DIGITS = [
    ["..kkkk..", ".kwwwwk.", "kwwkkwwk", "kwwkkwwk", "kwwkkwwk", "kwwkkwwk", ".kwwwwk.", "..kkkk.."],
    ["...kk...", "..kwwk..", ".kwwwk..", "..kwwk..", "..kwwk..", "..kwwk..", ".kwwwwk.", "..kkkk.."],
    ["..kkkk..", ".kwwwwk.", "kwkkkwwk", "..kkwwk.", ".kwwwk..", "kwwkkkk.", "kwwwwwwk", ".kkkkkk."],
    ["..kkkk..", ".kwwwwk.", "kwkkkwwk", "...kwwk.", "kwkkkwwk", "kwwkkwwk", ".kwwwwk.", "..kkkk.."],
    ["....kk..", "...kwwk.", "..kwwwk.", ".kwkwwk.", "kwwwwwwk", ".kkkwwk.", "...kwwk.", "....kk.."],
    [".kkkkkk.", "kwwwwwwk", "kwwkkkk.", "kwwwwwk.", ".kkkkwwk", "kwkkkwwk", ".kwwwwk.", "..kkkk.."],
    ["..kkkk..", ".kwwwwk.", "kwwkkkk.", "kwwwwwk.", "kwwkkwwk", "kwwkkwwk", ".kwwwwk.", "..kkkk.."],
    [".kkkkkk.", "kwwwwwwk", ".kkkkwwk", "...kwwk.", "..kwwk..", "..kwwk..", "..kwwk..", "...kk..."],
    ["..kkkk..", ".kwwwwk.", "kwwkkwwk", ".kwwwwk.", "kwwkkwwk", "kwwkkwwk", ".kwwwwk.", "..kkkk.."],
    ["..kkkk..", ".kwwwwk.", "kwwkkwwk", "kwwkkwwk", ".kwwwwwk", "..kkkwwk", ".kwwwwk.", "..kkkk.."],
]


def heroes_part():
    """"NPH1": 384 sprite tiles in VRAM order (16 a row) and palettes 0-6"""
    tiles = [bytes(32)] * 384
    heroes = hero_sprites()
    for h, (poses, pal) in enumerate(heroes):
        for p, idx in enumerate(poses):
            i = h * 5 + p
            col, row = (i % 4) * 4, (i // 4) * 4
            for ty in range(4):
                for tx in range(4):
                    tiles[(row + ty) * 16 + col + tx] = tile4(idx, tx * 8, ty * 8)
    hand, shadow, motes, crystal, chest = ui_sprites()
    misc = [hand, shadow, crystal, chest] + motes
    # palette 4: the white digits, the hand, the shadow, motes, crystal, chest
    digit_cols = [(255, 255, 255), (24, 16, 32)]
    pal4 = median_cut([c for m in misc for c in pixels(m)], 13)
    pal4 = [snes((24, 16, 32)), snes((255, 255, 255))] + pal4

    def put(img, col, row):
        idx = index_sprite(img, pal4)
        for ty in range(img.height // 8):
            for tx in range(img.width // 8):
                tiles[(row + ty) * 16 + col + tx] = tile4(idx, tx * 8, ty * 8)
    put(hand, 0, 20)
    put(shadow, 2, 20)
    for k, m in enumerate(motes):
        put(m, 4 + k, 20)
    put(crystal, 8, 20)
    put(chest, 12, 20)
    for d in range(10):   # digits: w the number (colour 2), k its outline (1)
        rows = [[2 if c == 'w' else 1 if c == 'k' else 0 for c in r] for r in DIGITS[d]]
        tiles[22 * 16 + d] = tile4(rows, 0, 0)
    out = bytearray(16)
    out[0:4] = b'NPH1'
    struct.pack_into('<HH', out, 4, 384, 16 + 384 * 32)
    for t in tiles:
        out += t
    for poses, pal in heroes:
        out += palette_words(pal)
    out += palette_words(pal4)
    green = [pal4[0], snes((112, 248, 136))] + pal4[2:]
    yellow = [pal4[0], snes((255, 232, 96))] + pal4[2:]
    out += palette_words(green)
    out += palette_words(yellow)
    return bytes(out), heroes, pal4


# ---------------------------------------------------------------- the effects

FX = ['slash', 'fire', 'blizzard', 'thunder', 'heal', 'holy',            # part 1
      'explosion', 'shockwave', 'dark', 'spell_charge', 'cast_flash', 'status']   # part 2


def fx_record(name):
    """one effect: its frames (up to 8) at 32 x 32 in one palette: a 16-byte
    head (frames), the palette, 128 tiles (8 tile rows of 16: frame f at
    column (f % 4) * 4, row (f // 4) * 4)"""
    fr = frames_of(Image.open(path('effects', name + '.png')))[:8]
    big = max(max(f.size) for f in fr)
    s = min(1.0, 31.0 / big) if name != 'status' else min(1.0, 15.0 / big)
    imgs = [place(scale(f, s), 32, 32, 'center', 'center') for f in fr]
    pal = median_cut([c for im in imgs for c in pixels(im)], 15)
    tiles = [bytes(32)] * 128
    for f, im in enumerate(imgs):
        idx = index_sprite(im, pal)
        col, row = (f % 4) * 4, (f // 4) * 4
        for ty in range(4):
            for tx in range(4):
                tiles[(row + ty) * 16 + col + tx] = tile4(idx, tx * 8, ty * 8)
    head = bytearray(16)
    head[0] = len(imgs)
    return bytes(head) + palette_words(pal) + b''.join(tiles), imgs, pal


def fx_part(names, first):
    out = bytearray(16)
    out[0:4] = b'NPX1'
    out[4], out[5] = len(names), first
    shown = []
    for n in names:
        rec, imgs, pal = fx_record(n)
        out += rec
        shown.append((n, imgs))
    return bytes(out), shown


# ---------------------------------------------------------------- the scene

def marble_texture(w, h, block=26, overlap=5, seed=11, contrast=1.45):
    """the windows' marble, w x h and seamless across: blocks from the
    concept window's clean marble (right of its words, left under its hand),
    turned at random, laid with soft edges into each other"""
    import random
    cw = opaque(Image.open(path('ui', 'command_window.png')))
    srcs = [cw.crop((110, 34, 144, 94)), cw.crop((12, 48, 40, 106))]
    srcs += [im.transpose(Image.FLIP_LEFT_RIGHT) for im in srcs]
    srcs += [im.transpose(Image.FLIP_TOP_BOTTOM) for im in srcs]
    rnd = random.Random(seed)
    acc = [[[0.0, 0.0, 0.0, 0.0] for _ in range(w)] for _ in range(h)]
    step = block - overlap

    def ramp(i):
        return min(1.0, (i + 1) / (overlap + 1), (block - i) / (overlap + 1))
    for by in range(-overlap, h, step):
        for bx in range(0, w, step):
            src = rnd.choice(srcs)
            sx = rnd.randint(0, src.width - block)
            sy = rnd.randint(0, src.height - block)
            sp = src.load()
            for y in range(block):
                yy = by + y
                if not 0 <= yy < h:
                    continue
                for x in range(block):
                    r, g, b, a = sp[sx + x, sy + y]
                    if not a:
                        continue
                    k = ramp(x) * ramp(y)
                    c = acc[yy][(bx + x) % w]
                    c[0] += r * k
                    c[1] += g * k
                    c[2] += b * k
                    c[3] += k
    out = Image.new('RGBA', (w, h))
    px = out.load()
    cols = [(r / k, g / k, b / k) if k else (120.0, 96.0, 80.0) for row in acc for r, g, b, k in row]
    mean = [sum(c[i] for c in cols) / len(cols) for i in range(3)]
    for i, c in enumerate(cols):     # the veins back (the blending softens them)
        px[i % w, i // w] = tuple(max(0, min(255, int(mean[j] + (c[j] - mean[j]) * contrast))) for j in range(3)) + (255,)
    return out


def scene_part():
    """"NPS1": Heavenly Core (rows 0-17, palettes 5-6, its left half the
    right one mirrored: the tiles fit and the boss stands there) and the
    marble (rows 18-27, palette 7); the light's pulse"""
    src = Image.open(path('backgrounds', 'heavenly_core_256x224.png')).convert('RGBA').crop((0, 24, 256, 168))
    p = src.load()
    for y in range(144):
        for x in range(128):
            p[x, y] = p[255 - x, y]
    idx, group, pals = tile_palettes(src, 2)
    marble = marble_texture(128, 80)
    mpal = median_cut(pixels(marble), 15)
    midx = index_sprite(marble, mpal)
    tiles, seen = [], {}

    def tid(t):
        """a tile's number and its flips (dedupe mirrored ones)"""
        if t in seen:
            return seen[t]
        tiles.append(t)
        seen[t] = (len(tiles) - 1, 0)
        return seen[t]

    def flip_h(b):
        out = bytearray(32)
        for i in range(32):
            v = b[i]
            out[i] = int('{:08b}'.format(v)[::-1], 2)
        return bytes(out)
    mp = []
    for ty in range(18):
        for tx in range(32):
            t = tile4(idx, tx * 8, ty * 8)
            pal = 5 + group[ty * 32 + tx]
            if t in seen:
                n, f = seen[t]
            elif flip_h(t) in seen:
                n, f = seen[flip_h(t)][0], 1
            else:
                n, f = tid(t)
            mp.append(n | pal << 10 | (0x4000 if f else 0))
    for ty in range(10):
        for tx in range(32):
            t = tile4(midx, (tx % 16) * 8, ty * 8)
            n, f = seen[t] if t in seen else tid(t)
            mp.append(n | 7 << 10)
    if len(tiles) > 512:
        raise SystemExit('the scene has %d tiles (512 at most)' % len(tiles))
    # the light's pulse: the warm bright colours of palettes 5-6 brighter, 8 steps
    pulse = bytearray()
    for k in range(8):
        a = 0.5 - 0.5 * math.cos(2 * math.pi * k / 8)   # 0 .. 1 .. 0
        for pal in pals:
            cols = []
            for c in pal:
                warm = c[0] > 150 and c[0] >= c[2] and (c[0] + c[1]) > 300
                if warm:
                    t = 0.30 * a
                    c = snes(tuple(int(v + (255 - v) * t) for v in c))
                cols.append(c)
            pulse += palette_words(cols)
    out = bytearray(16)
    out[0:4] = b'NPS1'
    mapoff = 16 + len(tiles) * 32
    paloff = mapoff + len(mp) * 2
    pulseoff = paloff + 3 * 32
    struct.pack_into('<HHHHH', out, 4, len(tiles), mapoff, paloff, pulseoff, 8)
    for t in tiles:
        out += t
    for m in mp:
        out += struct.pack('<H', m)
    for pal in pals:
        out += palette_words(pal)
    out += palette_words(mpal)
    out += pulse
    return bytes(out), len(tiles), (idx, group, pals, midx, mpal)


# ---------------------------------------------------------------- bosses

BOSSES = {'seraph': 'seraph_vorn', 'abyssal': 'abyssal_throne'}


def align(a, b):
    """b's x offset against a (both standing on the same line) where their
    shapes cover each other best"""
    ma = a.split()[3].point(lambda v: 255 if v else 0)
    mb = b.split()[3].point(lambda v: 255 if v else 0)
    h = max(a.height, b.height)
    best, bx = -1.0, 0
    for dx in range(-a.width // 3, a.width // 3 + 1):
        x0 = min(0, dx)
        w = max(a.width, dx + b.width) - x0
        ca = Image.new('L', (w, h))
        cb = Image.new('L', (w, h))
        ca.paste(ma, (-x0, h - a.height))
        cb.paste(mb, (dx - x0, h - b.height))
        both = ImageChops.logical_and(ca.convert('1'), cb.convert('1')).histogram()[255]
        either = ImageChops.logical_or(ca.convert('1'), cb.convert('1')).histogram()[255]
        if either and both / either > best:
            best, bx = both / either, dx
    return bx


def boss_part(stem=None, png=None):
    """"NPF1": frames idle and attack (one frame from a single picture) at
    one scale, matched to each other and on one canvas (the program places
    them the same), 200 x 136 at most, four palettes each"""
    if png:
        frames = [opaque(Image.open(png))]
    else:
        frames = [opaque(Image.open(path('bosses', '%s_%s.png' % (stem, f)))) for f in ('idle_a', 'attack')]
    frames = [f.crop(f.getbbox()) for f in frames]
    s = min(168.0 / frames[0].width, 136.0 / frames[0].height, 1.0)
    small = [scale(f, s) for f in frames]
    offs = [0] + [align(small[0], f) for f in small[1:]]
    x0 = min(offs)
    w = max(o + f.width for o, f in zip(offs, small)) - x0
    h = max(f.height for f in small)
    if w > 200:                          # too wide together: smaller
        k = 200.0 / w
        s *= k
        small = [scale(f, s) for f in frames]
        offs = [int(o * k) for o in offs]
        x0 = min(offs)
        w = max(o + f.width for o, f in zip(offs, small)) - x0
        h = max(f.height for f in small)
    blocks = []
    for o, f in zip(offs, small):
        c = Image.new('RGBA', (w, h), (0, 0, 0, 0))
        c.paste(f, (o - x0, h - f.height), f)
        blocks.append(npi2(outline(c), 4))
    out = bytearray(16)
    out[0:4] = b'NPF1'
    out[4] = len(blocks)
    off = 16
    for i, (b, n) in enumerate(blocks):
        struct.pack_into('<H', out, 6 + i * 2, off)
        off += len(b)
    for b, n in blocks:
        out += b
    return bytes(out), [n for b, n in blocks]


# ---------------------------------------------------------------- windows

def tile2(px):
    b = bytearray(16)
    for y in range(8):
        for x in range(8):
            v = px[y][x]
            if v & 1:
                b[y * 2] |= 0x80 >> x
            if v & 2:
                b[y * 2 + 1] |= 0x80 >> x
    return bytes(b)


FRAME_LINES = [2, 3, 1, 3, 2]   # from the outside in: dark, lilac, white, lilac, dark shade


def frame_tile(top, bottom, left, right):
    """a window's frame (BG3, 2 bpp; palette 0: 1 white, 2 dark, 3 lilac):
    the lines of FRAME_LINES along the edges it has, rounded corners dark
    outside, clear inside (the marble is BG2's)"""
    px = [[0] * 8 for _ in range(8)]

    def depth(x, y):
        """how far into the frame (0 the outer line), None inside"""
        d = []
        if top:
            d.append(y)
        if bottom:
            d.append(7 - y)
        if left:
            d.append(x)
        if right:
            d.append(7 - x)
        if not d:
            return None
        k = min(d)
        return k if k < len(FRAME_LINES) else None
    for y in range(8):
        for x in range(8):
            k = depth(x, y)
            if k is not None:
                px[y][x] = FRAME_LINES[k]
    if (top or bottom) and (left or right):  # the corner rounded: two lines cut
        cy = 0 if top else 7
        cx = 0 if left else 7
        sy = 1 if top else -1
        sx = 1 if left else -1
        for dy, dx in ((0, 0), (0, 1), (1, 0), (0, 2), (2, 0), (1, 1)):
            y, x = cy + sy * dy, cx + sx * dx
            px[y][x] = 2 if (dy, dx) in ((1, 1), (0, 2), (2, 0)) else 0
        px[cy + sy * 1][cx + sx * 2] = 3
        px[cy + sy * 2][cx + sx * 1] = 3
    return tile2(px)


def windows():
    """9 frame tiles; a gauge in 9 steps (0-8 pixels full: palette 1's 1
    yellow, 2 dark, 3 the blue frame), its left and right ends"""
    out = []
    for top, bottom in ((1, 0), (0, 0), (0, 1)):
        for left, right in ((1, 0), (0, 0), (0, 1)):
            out.append(frame_tile(top, bottom, left, right))
    for k in range(9):
        px = [[0] * 8 for _ in range(8)]
        for x in range(8):
            px[1][x] = px[6][x] = 3
            px[2][x] = px[5][x] = 2
            px[3][x] = px[4][x] = 1 if x < k else 2
        out.append(tile2(px))
    for right in (0, 1):
        px = [[0] * 8 for _ in range(8)]
        cols = {5: (3, 4), 6: (2, 5), 7: (1, 6)}
        for x, (y0, y1) in cols.items():
            xx = 7 - x if right else x
            for y in range(y0, y1 + 1):
                px[y][xx] = 3 if y in (y0, y1) or x == 5 else 2
        out.append(tile2(px))
    return b''.join(out)


def main():
    os.makedirs(OUT, exist_ok=True)

    def write(name, data):
        with open(os.path.join(OUT, name), 'wb') as f:
            f.write(data)
        print('%-18s %6d bytes' % (name, len(data)))
    write('win.bin', windows())
    scene, nt, _ = scene_part()
    write('scene.bin', scene)
    print('  scene tiles: %d' % nt)
    heroes, _, _ = heroes_part()
    write('heroes.bin', heroes)
    fx1, _ = fx_part(FX[:6], 0)
    write('fx1.bin', fx1)
    fx2, _ = fx_part(FX[6:], 6)
    write('fx2.bin', fx2)
    for key, stem in BOSSES.items():
        b, counts = boss_part(stem)
        write('boss_%s.bin' % key, b)
        print('  %s tiles: %s' % (key, counts))


if __name__ == '__main__':
    main()
