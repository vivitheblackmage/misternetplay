#!/usr/bin/env python3
"""duel_fx.py: the arena duel's own effects (bsx_duel.go, battle.s duel
mode), drawn as pixel art: each a row of 32 x 32 frames, at most 15 colours,
clear around, a dark outline so they read on the bright battlefield.

    python3 duel_fx.py OUTDIR     (PIL only)

writes reflect.png, protect.png, shell.png, guard.png, bounce.png (the
server builds its part from them: bsx_duelfx.go).
"""
import math
import os
import sys

from PIL import Image, ImageDraw

OUT = sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(os.path.abspath(__file__)), 'art', 'duel')
CLEAR = (0, 0, 0, 0)


def snes(c):
    return tuple((v >> 3) << 3 | (v >> 5) for v in c[:3]) + (255,)


def strip(frames):
    im = Image.new('RGBA', (32 * len(frames), 32), CLEAR)
    for i, f in enumerate(frames):
        im.paste(f, (32 * i, 0))
    return im


def outline(img, dark):
    """a 1-pixel dark edge outside every shape"""
    out = img.copy()
    px, po = img.load(), out.load()
    for y in range(32):
        for x in range(32):
            if px[x, y][3]:
                continue
            for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1)):
                nx, ny = x + dx, y + dy
                if 0 <= nx < 32 and 0 <= ny < 32 and px[nx, ny][3]:
                    po[x, y] = dark
                    break
    return out


def sparkle(d, x, y, r, c, core):
    d.point((x, y), fill=core)
    for k in range(1, r + 1):
        for dx, dy in ((k, 0), (-k, 0), (0, k), (0, -k)):
            d.point((x + dx, y + dy), fill=c)


def ring_frags(d, cx, cy, r, c, gap_from):
    """a ring broken into arcs (a bubble breaking up)"""
    for a0 in range(gap_from, 360 + gap_from, 60):
        d.arc((cx - r, cy - r, cx + r, cy + r), a0, a0 + 30, fill=c)


def bubble(ramp, dark, pattern):
    """a shield that grows around the hero from its feet: a glint, a small
    bubble low, a larger one, the whole one with its pattern and shine, a
    shimmer, breaking into arcs, sparkles (8 frames); r 13 keeps its dark
    edge inside the frame"""
    hi, mid, lo, core = ramp
    frames = []
    for f in range(8):
        im = Image.new('RGBA', (32, 32), CLEAR)
        d = ImageDraw.Draw(im)
        if f == 0:
            sparkle(d, 16, 27, 2, mid, core)
        elif f in (1, 2):
            r = 6 if f == 1 else 10
            cy = 28 - r
            d.ellipse((16 - r, cy - r, 16 + r, cy + r), outline=hi)
            if f == 2:
                pattern(d, f, 16, cy, r, mid, lo)
            sparkle(d, 16, cy - r, 1, mid, core)
        elif f in (3, 4, 5):
            cx, cy, r = 16, 16, 13
            d.ellipse((cx - r, cy - r, cx + r, cy + r), outline=hi)
            pattern(d, f, cx, cy, r, mid, lo)
            if f == 3:              # the shine, upper left
                d.arc((cx - r + 2, cy - r + 2, cx + r - 2, cy + r - 2), 200, 250, fill=core)
            if f == 4:
                d.arc((cx - r + 1, cy - r + 1, cx + r - 1, cy + r - 1), 190, 265, fill=core)
                d.point((9, 8), fill=core)
        elif f == 6:
            ring_frags(d, 16, 16, 13, mid, 15)
            pattern(d, f, 16, 16, 13, lo, lo)
        else:
            ring_frags(d, 16, 16, 11, lo, 45)
            for (x, y) in ((7, 9), (25, 12), (10, 25), (23, 24)):
                sparkle(d, x, y, 1, mid, core)
        frames.append(outline(im, dark))
    return strip(frames)


def hexes(d, f, cx, cy, r, c, lo):
    """Protect: six-sided plates on the rim, joining up over the frames
    (2: two, 3: four, then all six), the middle open"""
    n = {1: 0, 2: 2, 3: 4}.get(f, 6)
    rr = r - 2                      # (on the rim: the middle and the hero clear)
    for k in range(n):                  # both sides at once: top, bottom, then the corners
        a = math.radians((-90, 90, -30, 150, 30, -150)[k])
        x, y = round(cx + math.cos(a) * rr), round(cy + math.sin(a) * rr)
        pts = [(x - 3, y), (x - 1, y - 3), (x + 1, y - 3), (x + 3, y), (x + 1, y + 3), (x - 1, y + 3)]
        d.polygon(pts, outline=c)
        if (k + f) % 3 == 0:        # a plate catching the light
            d.point((x - 1, y - 1), fill=lo)

def runes(d, f, cx, cy, r, c, lo):
    """Shell: a seal: four different runes turning on the rim (a hook, a
    fork, a ring, a bar), the middle open"""
    rr = r - 3
    shapes = [
        [(0, -2), (0, 2), (2, 2)],              # a hook
        [(-2, -2), (0, 0), (2, -2), (0, 0), (0, 2)],   # a fork
        None,                                   # a ring
        [(-2, 1), (2, -1)],                     # a bar
    ]
    for k in range(4):
        a = math.radians(f * 22 + k * 90)
        gx, gy = round(cx + math.cos(a) * rr), round(cy + math.sin(a) * rr)
        if shapes[k] is None:
            d.ellipse((gx - 2, gy - 2, gx + 2, gy + 2), outline=c)
        else:
            d.line([(gx + x, gy + y) for x, y in shapes[k]], fill=c)
    d.arc((cx - rr + 3, cy - rr + 3, cx + rr - 3, cy + rr - 3), f * 30, f * 30 + 70, fill=lo)

def reflect():
    """a mirror before the hero: a line of light opening into a broad pane,
    a shine sweeping across it and back, holding, fading, sparkles (8)"""
    white, pale, cyan, violet, pink, dark = (snes(c) for c in (
        (248, 248, 255), (200, 236, 255), (112, 200, 248), (168, 128, 248), (248, 152, 216), (40, 24, 72)))
    frames = []
    for f in range(8):
        im = Image.new('RGBA', (32, 32), CLEAR)
        d = ImageDraw.Draw(im)
        if f == 0:
            d.line((16, 7, 16, 25), fill=pale)
            d.point((16, 16), fill=white)
        elif f == 7:
            for (x, y) in ((8, 8), (24, 10), (11, 25), (23, 23), (16, 5)):
                sparkle(d, x, y, 1, cyan, white)
        else:
            w = 4 if f == 1 else (9 if f != 6 else 7)
            top, bot = 5, 27
            pane = [(16 - w, top + 3), (16 - w + 3, top), (16 + w, top), (16 + w, bot - 3), (16 + w - 3, bot), (16 - w, bot)]
            d.polygon(pane, outline=violet if f == 6 else cyan)
            if f in (2, 3, 4, 5):   # its face: a faint edge inside, a diagonal shine moving across
                d.line((16 - w + 1, top + 4, 16 - w + 1, bot - 1), fill=pink)
                sx = {2: -6, 3: -2, 4: 3, 5: 7}[f]
                for k in range(-1, 2):
                    x0 = 16 + sx + k
                    d.line((x0 - 3, bot - 3, x0 + 3, top + 4), fill=white if k == 0 else pale)
                im2 = Image.new('RGBA', (32, 32), CLEAR)   # (the shine only on the pane)
                mask = Image.new('L', (32, 32), 0)
                ImageDraw.Draw(mask).polygon(pane, fill=255)
                im2.paste(im, (0, 0), mask)
                d2 = ImageDraw.Draw(im2)
                d2.polygon(pane, outline=cyan)
                im = im2
                d = d2
            if f == 5:
                sparkle(d, 16 + w, top + 2, 1, cyan, white)
        frames.append(outline(im, dark))
    return strip(frames)


def guard():
    """a shield brought up in front: small and low, raised with a bright
    rim, the blow's glint on its edge, lowered into a glint (4 frames); a
    darker side plane and a stepped bevel for its volume"""
    steel, light, white, blue, shade, dark = (snes(c) for c in (
        (152, 168, 200), (208, 220, 240), (248, 248, 255), (88, 120, 200), (104, 112, 152), (24, 24, 56)))
    frames = []
    shapes = [[(8, 14), (12, 13), (12, 23), (10, 22), (8, 18)],
              [(6, 8), (14, 6), (14, 24), (10, 22), (6, 16)],
              [(6, 8), (14, 6), (14, 24), (10, 22), (6, 16)],
              [(8, 12), (12, 11), (12, 21), (10, 20), (8, 16)]]
    for f in range(4):
        im = Image.new('RGBA', (32, 32), CLEAR)
        d = ImageDraw.Draw(im)
        sh = shapes[f]
        d.polygon(sh, fill=steel, outline=blue)
        x1 = sh[1][0] - 1                       # the side plane, darker
        d.line((x1, sh[1][1] + 2, x1, sh[2][1] - 2), fill=shade)
        d.line((x1 - 1, sh[1][1] + 3, x1 - 1, sh[2][1] - 4), fill=shade)
        x0 = sh[0][0] + 1                       # the lit bevel, stepped
        d.line((x0, sh[0][1] + 1, x0, sh[4][1]), fill=light)
        d.line((x0 + 1, sh[0][1], x0 + 2, sh[0][1] - 1), fill=light)
        if f == 1:
            d.line((sh[1][0], sh[1][1], sh[2][0], sh[2][1]), fill=white)
        if f == 2:
            sparkle(d, 14, 12, 2, light, white)
        if f == 3:
            sparkle(d, 9, 10, 1, light, white)
        frames.append(outline(im, dark))
    return strip(frames)

def bounce():
    """a spell sent back: a flash on the mirror, a streak leaving it to the
    right (the game turns it for the other side), its tail thinning as its
    head leaves the frame (6)"""
    white, cyan, violet, pink, dark = (snes(c) for c in (
        (248, 248, 255), (112, 200, 248), (168, 128, 248), (248, 152, 216), (40, 24, 72)))
    frames = []
    for f in range(6):
        im = Image.new('RGBA', (32, 32), CLEAR)
        d = ImageDraw.Draw(im)
        if f < 2:
            sparkle(d, 12, 16, 2 + f, cyan, white)
            d.arc((6, 10, 18, 22), 300 if f else 320, 60 if f else 40, fill=violet)
        elif f < 5:
            head = 14 + (f - 2) * 6
            tail = max(6, head - 12)
            d.line((tail, 16, head, 16), fill=cyan)
            d.line((tail + 2, 15, head - 1, 15), fill=white)
            d.line((tail + 2, 17, head - 2, 17), fill=pink)
            sparkle(d, min(head, 28), 16, 2, cyan, white)
        else:                       # its head gone: a thin, dim tail
            d.line((24, 16, 31, 16), fill=violet)
            d.point((20, 16), fill=violet)
        frames.append(outline(im, dark))
    return strip(frames)

def main():
    os.makedirs(OUT, exist_ok=True)
    gold = tuple(snes(c) for c in ((248, 216, 96), (232, 168, 48), (176, 112, 32), (255, 248, 200)))
    teal = tuple(snes(c) for c in ((120, 232, 216), (48, 176, 176), (24, 112, 128), (224, 255, 248)))
    pics = {
        'reflect': reflect(),
        'protect': bubble(gold, snes((72, 40, 16)), hexes),
        'shell': bubble(teal, snes((16, 40, 64)), runes),
        'guard': guard(),
        'bounce': bounce(),
    }
    for name, im in pics.items():
        cols = {p[:3] for p in im.getdata() if p[3]}
        if len(cols) > 15:
            sys.exit('%s: %d colours' % (name, len(cols)))
        im.save(os.path.join(OUT, name + '.png'))
        print('%-8s %d frames, %d colours' % (name, im.width // 32, len(cols)))


if __name__ == '__main__':
    main()
