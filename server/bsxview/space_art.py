#!/usr/bin/env python3
"""space_art.py: the starfield battlefield (the alternative to the drawn
Heavenly Core), drawn as indexed pixel art for battle.s: BG2's battlefield,
BG3's stars and their bands, the pulse. Then space_scene.py makes its part.

Draw the indexed, mode-1 space battlefield and scrolling star field.

BG2 is painted with one palette per tile: the sky uses palette 0, and any tile
containing the seal uses palette 1.  Shared moon colours are mapped to that
palette where a tile straddles the seal.  No resampling or antialiasing is used.
"""
import json
import math
import random
from pathlib import Path

from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parent
OUT = ROOT / 'art' / 'space'      # space_scene.py builds art/scene_space.bin from these
OUT.mkdir(parents=True, exist_ok=True)


def snes(rgb):
    """Quantize to the exact 5-bit display values used by the game."""
    return [((int(v) >> 3) << 3) | (int(v) >> 5) for v in rgb]


# Palette 0 is reserved for the still sky and the small, distant planet.
sky = [
    (0, 0, 0), (8, 16, 33), (16, 25, 41), (24, 33, 49),
    (33, 49, 66), (49, 65, 82), (66, 82, 99), (90, 99, 107),
    (123, 123, 115), (165, 148, 115), (214, 181, 115),
    (115, 132, 140), (49, 66, 74), (82, 74, 66),
    (222, 214, 181), (173, 181, 173),
]
# Palette 1 is dark-blue enamel, bronze, gold, red enamel and four lamp
# channels.  Colours 12-15 have separate phases in the eight-step animation.
ground = [
    (0, 0, 0), (8, 16, 33), (49, 65, 82), (49, 25, 25),
    (82, 41, 29), (123, 65, 32), (165, 99, 40), (206, 140, 54),
    (239, 182, 82), (255, 220, 146), (115, 132, 140), (180, 54, 39),
    (255, 231, 165), (255, 231, 165), (255, 231, 165), (255, 231, 165),
]

# Sky is mostly transparent, letting the independently scrolling BG3 stars
# show through.  Quiet stippled corners give the empty top rows some depth.
sky_im = Image.new('L', (256, 144), 0)
s = ImageDraw.Draw(sky_im)
s.polygon([(0, 0), (63, 0), (52, 7), (34, 9), (22, 16), (0, 21)], fill=1)
s.polygon([(207, 0), (255, 0), (255, 18), (247, 15), (238, 9), (224, 8)], fill=1)
for x, y in [(6, 7), (13, 5), (18, 12), (29, 5), (35, 9), (45, 3),
             (215, 3), (225, 5), (237, 4), (244, 9), (253, 13)]:
    s.point((x, y), fill=3)
# Static stars above line 24; there is no BG3 in these rows.
for x, y, col in [(8, 3, 11), (21, 13, 15), (38, 2, 11), (56, 19, 15),
                  (148, 18, 15), (171, 5, 11), (185, 19, 15), (218, 4, 11),
                  (244, 17, 15), (234, 22, 11), (159, 10, 11)]:
    s.point((x, y), fill=col)
# A small ringed moon fits in the gap between the boss and the party, below
# the top window and above the seal.  Its cool face and warm rim add depth.
s.line([(146, 35), (150, 32), (155, 30), (163, 28), (170, 27)], fill=5)
s.line([(148, 36), (153, 33), (160, 31), (167, 29), (172, 29)], fill=8)
s.ellipse((151, 24, 165, 38), fill=4, outline=7)
s.ellipse((152, 25, 163, 36), fill=5)
s.polygon([(153, 27), (156, 25), (160, 25), (163, 28), (159, 28),
           (157, 30), (153, 31)], fill=6)
s.line([(154, 33), (157, 34), (159, 33)], fill=3)
s.point([(160, 27), (162, 29), (156, 26)], fill=8)
s.arc((151, 24, 165, 38), 285, 55, fill=10)
# Front half of the ring crosses the lower face, leaving the planet legible.
s.line([(146, 35), (149, 35), (154, 34), (161, 32), (168, 30), (172, 29)], fill=9)
s.point([(147, 35), (168, 30)], fill=14)

# The seal is a 25-degree-ish projected ellipse.  The far rim is at y=45-50
# behind the upper hero, and its near rim is cut by the bottom of the view.
# Its centre falls on a half-tile mirror axis, so matching tiles can be reused.
floor_im = Image.new('L', (256, 144), 0)
f = ImageDraw.Draw(floor_im)
CX, CY, RX, RY = 147.5, 97.5, 125.5, 57.5


def ellipse(bounds, fill, outline=None, width=1):
    f.ellipse(tuple(round(v) for v in bounds),
              fill=None if fill is None else 16 + fill,
              outline=None if outline is None else 16 + outline, width=width)


def line(points, color, width=1):
    f.line([(round(x), round(y)) for x, y in points], fill=16 + color, width=width)


def poly(points, color):
    f.polygon([(round(x), round(y)) for x, y in points], fill=16 + color)


def on_ellipse(rx, ry, a):
    return (CX + rx * math.cos(a), CY + ry * math.sin(a))


# Nested bands form a solid floor, keeping the inner enamel dark under sprites.
ellipse((22, 40, 273, 155), 3)
ellipse((24, 41, 271, 153), 5)
ellipse((27, 43, 268, 151), 7)
ellipse((30, 45, 265, 149), 4)
ellipse((32, 46, 263, 148), 6)
ellipse((36, 49, 259, 145), 1)
ellipse((42, 52, 253, 142), None, 4)
# A fine inner orbit and eight small gold ornaments carry the crest outward
# across the enamel, giving the empty floor a little festive structure.
ellipse((63, 60, 232, 135), None, 4)
for n in range(8):
    a = 2 * math.pi * (n + 0.5) / 8
    x, y = on_ellipse(84, 37, a)
    poly([(x - 4, y), (x, y - 2), (x + 4, y), (x, y + 2)], 3)
    poly([(x - 3, y), (x, y - 1), (x + 3, y), (x, y + 1)], 6)
    f.point((round(x), round(y)), fill=16 + 8)

# Twelve broad petals make a star rosette rather than a thin compass.  Each
# has two bronze facets, and short tips light in four groups around the crest.
rose = []
for n in range(24):
    a = -math.pi / 2 + n * math.pi / 12
    radius = (60 if n % 4 == 0 else 49) if n % 2 == 0 else 34
    rose.append((CX + radius * math.cos(a), CY + radius * 0.455 * math.sin(a)))
poly(rose, 4)
for n in range(12):
    before, tip, after = rose[(n * 2 - 1) % 24], rose[n * 2], rose[(n * 2 + 1) % 24]
    poly([(CX, CY), before, tip], 5 if n % 2 else 6)
    poly([(CX, CY), tip, after], 4 if n % 2 else 5)
    # The tips share the bulbs' four palette phases, so the rosette shimmers
    # without replacing tiles or flashing the entire floor at once.
    dx, dy = tip[0] - CX, tip[1] - CY
    line([(CX + dx * 0.70, CY + dy * 0.70),
          (CX + dx * 0.92, CY + dy * 0.92)], 12 + n % 4, width=2)
# A dark central medallion and pale star leave a recognizable festive crest.
ellipse((129, 89, 166, 106), 3, 7)
ellipse((134, 91, 161, 104), 4, 6)
poly([(CX, 91), (151, 95), (159, 97.5), (151, 100),
      (CX, 104), (144, 100), (136, 97.5), (144, 95)], 9)

# Enamel jewels dot an inner orbit; the outer bulbs chase in four phase groups.
for n in range(12):
    a = 2 * math.pi * (n + 0.5) / 12
    x, y = on_ellipse(103, 43, a)
    poly([(x - 4, y), (x, y - 2), (x + 4, y), (x, y + 2)], 3)
    poly([(x - 3, y), (x, y - 1), (x + 3, y), (x, y + 1)], 11)
for n in range(28):
    a = 2 * math.pi * n / 28
    x, y = on_ellipse(119, 53, a)
    x, y = round(x), round(y)
    # A bronze socket anchors each light to the floor at all pulse steps.
    poly([(x - 4, y), (x, y - 2), (x + 4, y), (x, y + 2)], 3)
    poly([(x - 2, y - 1), (x + 2, y - 1), (x + 3, y),
          (x + 2, y + 1), (x - 2, y + 1), (x - 3, y)], 12 + n % 4)

# Combine the layers tile by tile.  Where a moon and a floor edge share a
# tile, translate its blue/stone shades into reserved entries in palette 1.
# This preserves the complete disc while honouring one palette per tile.
bg2 = Image.new('L', (256, 144), 0)
moon_in_floor_palette = {
    1: 1, 2: 1, 3: 1, 4: 2, 5: 2, 6: 10, 7: 10, 8: 10,
    9: 7, 10: 8, 11: 10, 12: 2, 13: 4, 14: 9, 15: 10,
}
for ty in range(18):
    for tx in range(32):
        box = (tx * 8, ty * 8, tx * 8 + 8, ty * 8 + 8)
        floor_tile = floor_im.crop(box)
        if floor_tile.getbbox():
            sky_tile = sky_im.crop(box)
            for y in range(8):
                for x in range(8):
                    sky_index = sky_tile.getpixel((x, y))
                    if sky_index and not floor_tile.getpixel((x, y)):
                        floor_tile.putpixel((x, y), 16 + moon_in_floor_palette[sky_index])
            bg2.paste(floor_tile, box[:2])
        else:
            bg2.paste(sky_im.crop(box), box[:2])
bg2.save(OUT / 'space_idx.png')

# One eight-line band per row of tiles.  Keep marks away from band edges,
# and assign the larger/brighter points to the faster, nearer bands.
speeds = [0.125, 0.625, 0.25, 0.875, 0.1875, 0.5, 1.0, 0.125,
          0.75, 0.25, 0.5625, 0.125, 0.875, 0.1875, 0.5]
bands = [[24 + 8 * i, 31 + 8 * i, speed] for i, speed in enumerate(speeds)]
stars = Image.new('L', (256, 120), 0)
st = ImageDraw.Draw(stars)
rng = random.Random(19771218)
for row, speed in enumerate(speeds):
    for col in range(32):
        if rng.random() > (0.46 if speed < 0.4 else 0.35):
            continue
        x = 8 * col + rng.choice((2, 3, 4, 5))
        y = 8 * row + rng.choice((2, 3, 4, 5))
        if speed >= 0.5 and rng.random() < 0.25:
            st.point([(x - 1, y), (x + 1, y), (x, y - 1), (x, y + 1)], fill=3)
            st.point((x, y), fill=1)
        else:
            roll = rng.random()
            st.point((x, y), fill=5 if roll < 0.025 and speed >= 0.5 else (9 if roll < 0.82 else 10))
            if speed >= 0.5 and rng.random() < 0.18 and roll >= 0.025:
                st.point((x + 1, y), fill=11)
stars.save(OUT / 'stars_idx.png')

# Four sinusoidal lamp phases travel around the rim; palette entries are
# shared by every fourth lamp.  The gold and central jewel also breathe.
def lerp(a, b, t):
    return snes(tuple(round(x + (y - x) * t) for x, y in zip(a, b)))


pulse = []
for step in range(8):
    p0 = [snes(c) for c in sky]
    p1 = [snes(c) for c in ground]
    breath = 0.5 + 0.5 * math.cos(2 * math.pi * step / 8)
    # A gentle global gold breath makes each stage legible at game size,
    # while the four travelling phases below give it directional movement.
    for index in (6, 7, 8):
        dark = tuple(round(v * 0.70) for v in ground[index])
        bright = tuple(min(255, round(v * 1.08)) for v in ground[index])
        p1[index] = lerp(dark, bright, breath)
    p1[9] = lerp((166, 105, 53), (255, 235, 169), breath)
    for phase in range(4):
        light = 0.5 + 0.5 * math.cos(2 * math.pi * step / 8 - 2 * math.pi * phase / 4)
        p1[12 + phase] = lerp((90, 51, 30), (255, 239, 181), light)
    pulse.append([p0, p1])

with (OUT / 'space.json').open('w') as handle:
    json.dump({'palettes': pulse[0], 'pulse': pulse, 'bands': bands}, handle, indent=2)
    handle.write('\n')
