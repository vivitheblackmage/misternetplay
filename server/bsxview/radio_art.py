#!/usr/bin/env python3
"""radio_art.py: the radio's look (ROADMAP 6K I9, "Radio"): a player window
and a playlist window in the manner of a classic desktop music player, drawn
here pixel by pixel (no picture or skin of any other program is used), then
cut into 8 x 8 tiles for player.s:

  art/radio_tiles.bin   the tiles (4bpp), from tile FIRST at BG1/BG2's $2000
  art/radio_map.bin     the player's BG1 map (32 x 28 words) in runs: a count
                        (1-255) and the word, a 0 count at the end
  art/radio_layout.inc  the layout's places (equates), for player.s's top
  art/radio_parts.inc   the palettes and the tile words of the parts that
                        change, for player.s's data

    python3 radio_art.py            writes them
    python3 radio_art.py --mock F   also a picture of the whole screen (F, PNG)
                                    with example contents, to judge the look

The screen is drawn as one picture (the windows, their bevels, the LCD
panels, the small labels); its tiles are found and shared. Each part that
changes (the clock's digits, the play state, the spectrum's bars, the
position, the volume, the buttons, the labels lit or not, the playlist's
selected line) is drawn in every state at its own place on that picture and
cut the same way, so a state's tiles fit their surroundings.
"""
import os
import struct
import sys

from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
W, H = 256, 224
FIRST = 288            # the theme's first tile (BG1/BG2 at word $2000: 32-95 the narrow
                       # font, 96-286 the 8 x 8 font in 4bpp for the title)
PAL2, PAL3 = 2 << 10, 3 << 10   # the map's palette bits

# ---------------------------------------------------------------- colours
# palette 2: the windows and the LCD; palette 3: the spectrum (LCD black and
# a ramp from green to red by height, the peaks). (R, G, B) 0-255.
P2 = [
    None,
    (8, 11, 9),        # 1 LCD black (also the backdrop)
    (86, 226, 124),    # 2 LCD green, lit
    (10, 22, 14),      # 3 LCD green, unlit (the segments' ghost: just there)
    (52, 56, 66),      # 4 window face
    (102, 108, 122),   # 5 bevel, light
    (22, 24, 29),      # 6 bevel, dark
    (70, 75, 88),      # 7 title strip
    (226, 228, 232),   # 8 light (icons)
    (34, 62, 136),     # 9 the selected line
    (150, 156, 168),   # 10 small labels on the face
    (40, 43, 51),      # 11 a pressed button's face
    (12, 15, 13),      # 12 LCD black inside a groove
    (66, 168, 96),     # 13 the position's fill (a darker green)
    (178, 184, 194),   # 14 the position's knob
    (0, 0, 0),         # 15 (spare)
]
RAMP_STEPS = 12


def ramp():
    """Green at the bottom, yellow at about 60 %, red at the top."""
    out = []
    stops = [(0.0, (62, 212, 96)), (0.6, (226, 214, 70)), (1.0, (234, 76, 58))]
    for i in range(RAMP_STEPS):
        t = i / (RAMP_STEPS - 1)
        for (t0, c0), (t1, c1) in zip(stops, stops[1:]):
            if t0 <= t <= t1:
                f = (t - t0) / (t1 - t0)
                out.append(tuple(round(a + (b - a) * f) for a, b in zip(c0, c1)))
                break
    return out


P3 = [None, P2[1]] + ramp() + [(214, 220, 216), (0, 0, 0)]   # 14: peak
assert len(P3) == 16

# BG3 (2bpp) text colours, CGRAM 0-31: colour 1 of each palette
TEXT = {
    'strip': (232, 234, 238),   # 0 on the title strips (CGRAM 0 is the backdrop)
    'lcd': P2[2],               # 1 LCD green
    'sel': (255, 255, 255),     # 2 the selected line
    'help': (150, 156, 168),    # 3 the help line, grey on black (6.9:1)
}


def bgr(c):
    r, g, b = (x >> 3 for x in c)
    return r | g << 5 | b << 10


def snes(c):
    """The colour as the SNES shows it (5 bits a channel)."""
    return tuple((x >> 3) * 255 // 31 for x in c)


# ---------------------------------------------------------------- the 3 x 5 font
# (the same shapes as player.s's narrow font: rows top to bottom, bits 4 2 1)
SMALL = {
    'A': (2, 5, 7, 5, 5), 'B': (6, 5, 6, 5, 6), 'C': (3, 4, 4, 4, 3), 'D': (6, 5, 5, 5, 6),
    'E': (7, 4, 6, 4, 7), 'H': (5, 5, 7, 5, 5), 'K': (5, 5, 6, 5, 5), 'L': (4, 4, 4, 4, 7),
    'M': (5, 7, 7, 5, 5), 'N': (6, 5, 5, 5, 5), 'O': (2, 5, 5, 5, 2), 'P': (6, 5, 6, 4, 4),
    'R': (6, 5, 6, 5, 5), 'S': (3, 4, 2, 1, 6), 'T': (7, 2, 2, 2, 2), 'V': (5, 5, 5, 5, 2),
    'X': (5, 5, 2, 5, 5), 'Y': (5, 5, 2, 2, 2), 'Z': (7, 1, 2, 4, 7), 'I': (7, 2, 2, 2, 7),
    ' ': (0, 0, 0, 0, 0), '<': (1, 2, 4, 2, 1), '>': (4, 2, 1, 2, 4),
}


class Canvas:
    """A picture of palette indices (0: nothing drawn: transparent)."""

    def __init__(self, w=W, h=H, fill=0):
        self.w, self.h = w, h
        self.p = [[fill] * w for _ in range(h)]

    def px(self, x, y, c):
        if 0 <= x < self.w and 0 <= y < self.h:
            self.p[y][x] = c

    def rect(self, x0, y0, x1, y1, c):      # inclusive
        for y in range(y0, y1 + 1):
            for x in range(x0, x1 + 1):
                self.px(x, y, c)

    def hline(self, x0, x1, y, c):
        self.rect(x0, y, x1, y, c)

    def vline(self, x, y0, y1, c):
        self.rect(x, y0, x, y1, c)

    def small(self, x, y, text, c):
        """3 x 5 letters, 4 pixels apart; y is the top row."""
        for ch in text:
            rows = SMALL[ch]
            for r, bits in enumerate(rows):
                for b in range(3):
                    if bits & (4 >> b):
                        self.px(x + b, y + r, c)
            x += 4

    def copy(self):
        c = Canvas(self.w, self.h)
        c.p = [row[:] for row in self.p]
        return c


def raised(cv, x0, y0, x1, y1, face=4, hi=5, lo=6):
    """A raised panel: light top and left, dark bottom and right, 1 pixel."""
    cv.rect(x0, y0, x1, y1, face)
    cv.hline(x0, x1, y0, hi)
    cv.vline(x0, y0, y1, hi)
    cv.hline(x0, x1, y1, lo)
    cv.vline(x1, y0, y1, lo)


def sunken(cv, x0, y0, x1, y1, inside=1):
    """A sunken LCD: dark top and left, light bottom and right."""
    cv.rect(x0, y0, x1, y1, inside)
    cv.hline(x0, x1, y0, 6)
    cv.vline(x0, y0, y1, 6)
    cv.hline(x0, x1, y1, 5)
    cv.vline(x1, y0, y1, 5)


# ---------------------------------------------------------------- the layout
# cells (column, row) of 8 pixels; the screen is 32 x 28
MAIN = (1, 1, 30, 16)          # the player window, inclusive cells
LCD = (2, 2, 29, 12)           # its LCD (the bevel inside these cells)
TIME_ICON = (3, 3)             # the play state, 1 x 2 cells
TIME = [(4, 3), (6, 3), (8, 3), (9, 3), (11, 3)]   # m, m, colon, s, s (digits 2 x 2, the colon 1 x 2)
STATION_ROW = 3                # the station's name, right of the clock (BG3)
INFO_ROW = 4                   # "128 KBPS  44 KHZ  STEREO" (BG3 numbers, small labels here)
INFO_COL = 15
MARQUEE = (3, 6, 28)           # the title: row 6, columns 3-28 (BG2, scrolled)
SPEC = (3, 7, 26, 5)           # first column, first row, bars, rows (40 pixels)
POS = (2, 13, 28)              # the position's groove: column 2, row 13, 28 cells
BUTTONS = [(2, 14), (4, 14), (6, 14), (8, 14)]     # previous, play, stop, next: 2 x 2 cells
VOL = (21, 14, 8)              # 8 blocks from column 21, row 14
LIST = (1, 17, 30, 25)         # the playlist window
LIST_LCD = (2, 18, 29, 25)     # its LCD
LIST_LINES = (19, 6)           # first line's row, lines
HELP_ROW = 26


def cells(c0, r0, c1, r1):
    return c0 * 8, r0 * 8, c1 * 8 + 7, r1 * 8 + 7


def draw_static():
    cv = Canvas(fill=1)
    # the player window: a raised frame, its title strip, its LCD
    x0, y0, x1, y1 = cells(*MAIN)
    raised(cv, x0, y0, x1, y1)
    cv.rect(x0 + 1, y0 + 1, x1 - 1, y0 + 6, 7)          # title strip
    cv.hline(x0 + 1, x1 - 1, y0 + 7, 6)
    lx0, ly0, lx1, ly1 = cells(*LCD)
    sunken(cv, lx0 + 2, ly0 + 2, lx1 - 2, ly1 - 2)
    # the position's groove (sunken, LCD black inside)
    gx0, gy, n = POS
    sunken(cv, gx0 * 8, gy * 8 + 1, (gx0 + n) * 8 - 1, gy * 8 + 6, 12)
    # the buttons' pad names under them, the volume's
    for (c, r), name in zip(BUTTONS, ('<', 'A', 'X', '>')):
        cv.small(c * 8 + 6, (r + 2) * 8 + 1, name, 10)
    vx, vy, vn = VOL                    # the blocks in row vy, their keys under them
    cv.small(vx * 8 - 16, vy * 8 + 2, 'VOL', 10)
    cv.small(vx * 8 + 1, (vy + 1) * 8 + 1, 'L', 10)
    cv.small((vx + vn) * 8 - 6, (vy + 1) * 8 + 1, 'R', 10)
    # the playlist window
    x0, y0, x1, y1 = cells(*LIST)
    raised(cv, x0, y0, x1, y1)
    cv.rect(x0 + 1, y0 + 1, x1 - 1, y0 + 6, 7)
    cv.hline(x0 + 1, x1 - 1, y0 + 7, 6)
    lx0, ly0, lx1, ly1 = cells(*LIST_LCD)
    sunken(cv, lx0 + 2, ly0 + 2, lx1 - 2, ly1 - 2)
    return cv


# ---------------------------------------------------------------- the parts that change
SEG = {  # 7 segments of a 16 x 16 digit: (x0, y0, x1, y1) inclusive
    'a': (4, 1, 11, 2), 'g': (4, 7, 11, 8), 'd': (4, 13, 11, 14),
    'f': (2, 3, 3, 6), 'b': (12, 3, 13, 6), 'e': (2, 9, 3, 12), 'c': (12, 9, 13, 12),
}
DIGITS = {'0': 'abcdef', '1': 'bc', '2': 'abged', '3': 'abgcd', '4': 'fgbc', '5': 'afgcd',
          '6': 'afgedc', '7': 'abc', '8': 'abcdefg', '9': 'abcdfg', '-': 'g', ' ': ''}


def digit(cv, x, y, ch):
    lit = DIGITS[ch]
    for s, (a, b, c, d) in SEG.items():
        cv.rect(x + a, y + b, x + c, y + d, 2 if s in lit else 3)


def colon(cv, x, y, on=True):
    c = 2 if on else 3
    cv.rect(x + 3, y + 4, x + 4, y + 5, c)
    cv.rect(x + 3, y + 10, x + 4, y + 11, c)


def state_icon(cv, x, y, state):
    """play (a triangle), stop (a square), or none, in an 8 x 16 cell."""
    if state == 'play':
        for col in range(6):            # 6 wide, 11 high, pointing right
            cv.vline(x + 1 + col, y + 3 + col, y + 13 - col, 2)
    elif state == 'stop':
        cv.rect(x + 1, y + 5, x + 6, y + 10, 2)


def spectrum_bar(cv, x, ybase, height, peak):
    """A bar of the analyzer: 7 pixels wide from the bottom (ybase) up, each
    row coloured by its height; the peak a line of colour 14 (palette 3)."""
    rows = SPEC[3] * 8
    for k in range(height):
        cv.hline(x, x + 6, ybase - k, 2 + k * RAMP_STEPS // rows)
    if peak > height:
        cv.hline(x, x + 6, ybase - (peak - 1), 14)


def button(cv, x, y, icon, pressed):
    """A 16 x 16 button with a 1-pixel gap at its right and bottom."""
    if pressed:
        cv.rect(x, y, x + 14, y + 14, 11)
        cv.hline(x, x + 14, y, 6)
        cv.vline(x, y, y + 14, 6)
        cv.hline(x, x + 14, y + 14, 5)
        cv.vline(x + 14, y, y + 14, 5)
        ink, dx = 2, 1
    else:
        raised(cv, x, y, x + 14, y + 14, 7, 5, 6)
        ink, dx = 8, 0
    cx, cy = x + 4 + dx, y + 4 + dx
    if icon == 'play':                  # pointing right
        for col in range(4):
            cv.vline(cx + 2 + col, cy + col, cy + 6 - col, ink)
    elif icon == 'stop':
        cv.rect(cx + 1, cy + 1, cx + 5, cy + 5, ink)
    elif icon == 'prev':                # a bar, then pointing left
        cv.vline(cx + 1, cy, cy + 6, ink)
        for col in range(4):
            cv.vline(cx + 2 + col, cy + 3 - col, cy + 3 + col, ink)
    elif icon == 'next':                # pointing right, then a bar
        for col in range(4):
            cv.vline(cx + 1 + col, cy + col, cy + 6 - col, ink)
        cv.vline(cx + 5, cy, cy + 6, ink)


def position(cv, px):
    """The fill of the groove up to px (0-223 pixels), and the knob there."""
    gx0, gy, n = POS
    x0 = gx0 * 8 + 1
    y0, y1 = gy * 8 + 2, gy * 8 + 5
    if px > 0:
        cv.rect(x0, y0, x0 + px - 1, y1, 13)
    k = min(x0 + px, (gx0 + n) * 8 - 4)
    cv.rect(k, gy * 8 + 1, k + 2, gy * 8 + 6, 14)


def volume(cv, level):
    vx, vy, vn = VOL
    for i in range(vn):
        x = (vx + i) * 8 + 1
        cv.rect(x, vy * 8 + 1, x + 5, vy * 8 + 6, 2 if i < level else 3)


LABELS = [('KBPS', INFO_COL + 3), ('KHZ', INFO_COL + 8), ('STEREO', INFO_COL + 11)]   # (text, column)


def labels(cv, lit):
    for text, col in LABELS:
        cv.small(col * 8 + 1, INFO_ROW * 8 + 2, text, 2 if lit else 3)


# ---------------------------------------------------------------- tiles
def tile_of(cv, c, r):
    return tuple(tuple(cv.p[r * 8 + y][c * 8:c * 8 + 8]) for y in range(8))


class Tiles:
    def __init__(self):
        self.list = [tuple(tuple([0] * 8) for _ in range(8))]   # the theme's first: empty
        self.index = {self.list[0]: 0}

    def add(self, t):
        if t not in self.index:
            self.index[t] = len(self.list)
            self.list.append(t)
        return self.index[t]

    def planar(self, t):
        b = bytearray(32)
        for y in range(8):
            for x in range(8):
                v = t[y][x]
                for p in range(4):
                    if v >> p & 1:
                        b[(p >> 1) * 16 + y * 2 + (p & 1)] |= 0x80 >> x
        return bytes(b)


def build():
    T = Tiles()
    base = draw_static()
    # the static map (palette 2 everywhere; the spectrum's cells get palette 3)
    smap = [[T.add(tile_of(base, c, r)) for c in range(32)] for r in range(28)]

    def region(variant, cols, rows):
        """the tiles of a variant's cells"""
        return [T.add(tile_of(variant, c, r)) for r in rows for c in cols]

    out = {}
    # the clock: each digit (and blank, minus) at the first digit's place,
    # 2 x 2 cells; the colon lit and dark; the play state's icon
    dx, dy = TIME[0]
    out['digits'] = []
    for ch in '0123456789 -':
        v = base.copy()
        digit(v, dx * 8, dy * 8, ch)
        out['digits'].append(region(v, (dx, dx + 1), (dy, dy + 1)))
    cx, cy = TIME[2]
    out['colon'] = []
    for on in (True, False):
        v = base.copy()
        colon(v, cx * 8, cy * 8, on)
        out['colon'].append(region(v, (cx,), (cy, cy + 1)))
    ix, iy = TIME_ICON
    out['state'] = []
    for st in ('none', 'play', 'stop'):
        v = base.copy()
        state_icon(v, ix * 8, iy * 8, st)
        out['state'].append(region(v, (ix,), (iy, iy + 1)))
    # the spectrum: per cell row (0 at the bottom) the bar's fill 0-8 and a
    # peak's row 1-8 (palette 3)
    sx, sy, nb, nr = SPEC
    ybase = (sy + nr) * 8 - 1
    out['bar'], out['peak'] = [], []
    for row in range(nr):
        fills, peaks = [], []
        cellrow = sy + nr - 1 - row
        for f in range(9):
            v = Canvas(fill=1)
            spectrum_bar(v, sx * 8, ybase, row * 8 + f, 0)
            fills.append(T.add(tile_of(v, sx, cellrow)))
        for k in range(1, 9):
            v = Canvas(fill=1)
            spectrum_bar(v, sx * 8, ybase, row * 8, row * 8 + k)
            peaks.append(T.add(tile_of(v, sx, cellrow)))
        out['bar'].append(fills)
        out['peak'].append(peaks)
    # the position: the groove's cells at 0-8 pixels filled with the knob
    # (in the cell) or without (the knob elsewhere)
    gx0, gy, n = POS
    out['pos_fill'], out['pos_knob'] = [], []
    for f in range(9):
        v = base.copy()
        x0 = gx0 * 8 + 8 * 5 + 1      # a cell in the middle (the 6th)
        v.rect(x0 - 1, gy * 8 + 2, x0 - 2 + f, gy * 8 + 5, 13) if f else None
        out['pos_fill'].append(T.add(tile_of(v, gx0 + 5, gy)))
    for k in range(8):
        v = base.copy()
        x0 = (gx0 + 5) * 8
        if k:
            v.rect(x0, gy * 8 + 2, x0 + k - 1, gy * 8 + 5, 13)
        v.rect(x0 + k, gy * 8 + 1, min(x0 + k + 2, x0 + 7), gy * 8 + 6, 14)
        out['pos_knob'].append(T.add(tile_of(v, gx0 + 5, gy)))
    # the volume's block dark and lit (one cell)
    vx, vy, vn = VOL
    out['vol'] = []
    for on in (False, True):
        v = base.copy()
        volume(v, vn if on else 0)
        out['vol'].append(region(v, (vx,), (vy,)))
    # the buttons, up and pressed
    out['buttons'] = []
    for (c, r), icon in zip(BUTTONS, ('prev', 'play', 'stop', 'next')):
        states = []
        for pressed in (False, True):
            v = base.copy()
            button(v, c * 8, r * 8, icon, pressed)
            states.append(region(v, (c, c + 1), (r, r + 1)))
        out['buttons'].append(states)
    # the small labels lit and dark
    out['labels'] = []
    for lit in (False, True):
        v = base.copy()
        labels(v, lit)
        out['labels'].append([T.add(tile_of(v, c, INFO_ROW)) for c in range(32)])
    # the playlist's selected line: its LCD cells in the selection colour
    v = base.copy()
    lx0, ly0, lx1, ly1 = cells(*LIST_LCD)
    r0 = LIST_LINES[0]
    v.rect(lx0 + 3, r0 * 8, lx1 - 3, r0 * 8 + 7, 9)
    out['sel'] = [T.add(tile_of(v, c, r0)) for c in range(32)]
    return T, smap, out


# ---------------------------------------------------------------- the mock
def font8():
    f = open(os.path.join(HERE, 'font.bin'), 'rb').read()
    return [f[i * 8:i * 8 + 8] for i in range(len(f) // 8)]


def glyph_index(ch):
    o = ord(ch)
    if 0x20 <= o < 0x7F:
        return o - 0x20
    if 0xA0 <= o <= 0xFF:
        return o - 0x41
    return 0


def put_text(img, F, col, row, text, colour, px=0):
    for i, ch in enumerate(text):
        g = F[glyph_index(ch)]
        for y in range(8):
            for x in range(8):
                if g[y] & (0x80 >> x):
                    xx, yy = col * 8 + i * 8 + x - px, row * 8 + y
                    if 0 <= xx < W:
                        img.putpixel((xx, yy), snes(colour))


def mock(path):
    T, smap, parts = build()
    F = font8()
    cv = draw_static()
    # example contents: playing 1:15 of 6:21, 128 kbps, the bars, volume 6
    digit(cv, TIME[0][0] * 8, TIME[0][1] * 8, '0')
    digit(cv, TIME[1][0] * 8, TIME[1][1] * 8, '1')
    colon(cv, TIME[2][0] * 8, TIME[2][1] * 8)
    digit(cv, TIME[3][0] * 8, TIME[3][1] * 8, '1')
    digit(cv, TIME[4][0] * 8, TIME[4][1] * 8, '5')
    state_icon(cv, TIME_ICON[0] * 8, TIME_ICON[1] * 8, 'play')
    labels(cv, True)
    import math
    sx, sy, nb, nr = SPEC
    ybase = (sy + nr) * 8 - 1
    spec = Canvas(fill=0)
    for b in range(nb):
        h = int(34 * (0.55 + 0.45 * math.sin(b * 0.7)) * (1 - b / (nb * 1.4)))
        spectrum_bar(spec, (sx + b) * 8, ybase, max(2, h), min(nr * 8, h + 5))
    position(cv, 224 * 75 // 381)
    volume(cv, 6)
    for i, (c, r) in enumerate(BUTTONS):
        button(cv, c * 8, r * 8, ('prev', 'play', 'stop', 'next')[i], i == 1)
    lx0, ly0, lx1, ly1 = cells(*LIST_LCD)
    sel_line = 1
    cv.rect(lx0 + 3, (LIST_LINES[0] + sel_line) * 8, lx1 - 3, (LIST_LINES[0] + sel_line) * 8 + 7, 9)
    img = Image.new('RGB', (W, H))
    for y in range(H):
        for x in range(W):
            c = spec.p[y][x]
            img.putpixel((x, y), snes(P3[c]) if c else snes(P2[cv.p[y][x]]))
    # BG3 and BG2 text
    put_text(img, F, 2, 1, 'NETPLAY RADIO', TEXT['strip'])
    put_text(img, F, INFO_COL, STATION_ROW, 'Netplay FM', TEXT['lcd'])
    put_text(img, F, INFO_COL, INFO_ROW, '128', TEXT['lcd'])
    put_text(img, F, INFO_COL + 6, INFO_ROW, '44', TEXT['lcd'])
    # the title, scrolled, only inside its columns (the window's clip)
    mx, my, mx1 = MARQUEE
    strip = Image.new('RGB', (W, 8))
    put_text(strip, F, 0, 0, ('Space Debris - Captain' + '   ***   ') * 2, TEXT['lcd'], px=0)
    for y in range(8):
        for x in range(mx * 8, (mx1 + 1) * 8):
            c = strip.getpixel((x - mx * 8 + 20, y)) if x - mx * 8 + 20 < W else (0, 0, 0)
            if c != (0, 0, 0):
                img.putpixel((x, my * 8 + y), c)
    put_text(img, F, 2, LIST[1], 'PLAYLIST', TEXT['strip'])
    put_text(img, F, 24, LIST[1], ' 2/12', TEXT['strip'])
    songs = [('Sine Song - Test Band', '0:03'), ('Space Debris - Captain', '6:21'),
             ('Stardust Memories - Jester', '4:50'), ('Elysium - Jester', '5:12'),
             ('Aquarium - Firefox', '3:44'), ('Last Ninja 2 - M. Galway', '7:01')]
    for i, (s_, t) in enumerate(songs):
        row = LIST_LINES[0] + i
        col = TEXT['sel'] if i == sel_line else TEXT['lcd']
        put_text(img, F, 3, row, '%2d. %-17.17s' % (i + 1, s_), col)
        put_text(img, F, 29 - len(t), row, t, col)
    put_text(img, F, 2, HELP_ROW, 'SELECT tracker     B town', TEXT['help'])
    # the marquee's clip: only inside its columns
    img.save(path)
    big = img.resize((W * 3, H * 3), Image.NEAREST)
    big.save(path.replace('.png', '_x3.png'))
    print('tiles', len(T.list), '->', path)


def write():
    T, smap, parts = build()
    art = os.path.join(HERE, 'art')
    os.makedirs(art, exist_ok=True)
    open(os.path.join(art, 'radio_tiles.bin'), 'wb').write(b''.join(T.planar(t) for t in T.list))
    words = []
    for r in range(28):
        for c in range(32):
            words.append(FIRST + smap[r][c] | PAL2)
    runs = bytearray()
    i = 0
    while i < len(words):
        n = 1
        while i + n < len(words) and words[i + n] == words[i] and n < 255:
            n += 1
        runs += struct.pack('<BH', n, words[i])
        i += n
    runs.append(0)
    open(os.path.join(art, 'radio_map.bin'), 'wb').write(bytes(runs))

    def table(name, tiles, pal=PAL2):
        rows = [tiles[i:i + 8] for i in range(0, len(tiles), 8)]
        out = [name + ':']
        for r in rows:
            out.append('        .word ' + ', '.join('$%04X' % (FIRST + t | pal) for t in r))
        return '\n'.join(out)

    flat = lambda xs: [t for x in xs for t in x]
    layout = ['; radio_layout.inc: written by radio_art.py (do not edit)', '',
              'RT_FIRST = %d' % FIRST, 'RT_TILES = %d' % len(T.list)]
    eq = {'TIME_ICON_COL': TIME_ICON[0], 'TIME_ROW': TIME[0][1],
          'TIME_M1': TIME[0][0], 'TIME_M2': TIME[1][0], 'TIME_COLON': TIME[2][0],
          'TIME_S1': TIME[3][0], 'TIME_S2': TIME[4][0],
          'STATION_ROW': STATION_ROW, 'INFO_ROW': INFO_ROW, 'INFO_COL': INFO_COL,
          'MARQ_ROW': MARQUEE[1], 'MARQ_COL0': MARQUEE[0], 'MARQ_COL1': MARQUEE[2],
          'SPEC_COL': SPEC[0], 'SPEC_ROW': SPEC[1], 'SPEC_BARS': SPEC[2], 'SPEC_ROWS': SPEC[3],
          'POS_COL': POS[0], 'POS_ROW': POS[1], 'POS_CELLS': POS[2],
          'BTN_ROW': BUTTONS[0][1], 'BTN_PREV': BUTTONS[0][0], 'BTN_PLAY': BUTTONS[1][0],
          'BTN_STOP': BUTTONS[2][0], 'BTN_NEXT': BUTTONS[3][0],
          'VOL_COL': VOL[0], 'VOL_ROW': VOL[1], 'VOL_BLOCKS': VOL[2],
          'LIST_TITLE_ROW': LIST[1], 'LIST_ROW': LIST_LINES[0], 'LIST_LINES': LIST_LINES[1],
          'HELP_ROW': HELP_ROW}
    layout += ['RT_%s = %d' % (k, v) for k, v in eq.items()]
    open(os.path.join(art, 'radio_layout.inc'), 'w').write('\n'.join(layout) + '\n')
    lines = ['; radio_parts.inc: written by radio_art.py (do not edit)', '']
    lines.append('rt_pal2:\n        .word ' + ', '.join('$%04X' % (bgr(c) if c else 0) for c in P2))
    lines.append('rt_pal3:\n        .word ' + ', '.join('$%04X' % (bgr(c) if c else 0) for c in P3))
    lines.append('rt_text:         ; BG3 colour 1 of palettes 0-3: strip, LCD, selected, help; the backdrop\n'
                 '        .word ' + ', '.join('$%04X' % bgr(TEXT[k]) for k in ('strip', 'lcd', 'sel', 'help'))
                 + ', $%04X' % bgr(P2[1]))
    lines.append('; the clock\'s digits 0-9, blank, minus: 4 tiles each (top left, top right, bottom left, bottom right)')
    lines.append(table('rt_digits', flat(parts['digits'])))
    lines.append('; the colon lit, dark: 2 tiles each (top, bottom)')
    lines.append(table('rt_colon', flat(parts['colon'])))
    lines.append('; the play state none, play, stop: 2 tiles each')
    lines.append(table('rt_state', flat(parts['state'])))
    lines.append('; the spectrum per cell row (0 the bottom): the fill 0-8 (9 words), the peak at 1-8 (8 words)')
    lines.append(table('rt_bar', flat(parts['bar']), PAL3))
    lines.append(table('rt_peak', flat(parts['peak']), PAL3))
    lines.append('; the position: a cell filled 0-8 pixels; one with the knob at 0-7')
    lines.append(table('rt_posfill', parts['pos_fill']))
    lines.append(table('rt_posknob', parts['pos_knob']))
    lines.append('; a volume block dark, lit: 1 tile each')
    lines.append(table('rt_vol', flat(parts['vol'])))
    lines.append('; the buttons previous, play, stop, next; each up, pressed; 4 tiles each')
    lines.append(table('rt_buttons', flat(flat(parts['buttons']))))
    lines.append('; the info row (its 32 cells) with the small labels dark, lit')
    lines.append(table('rt_labels', flat(parts['labels'])))
    lines.append("; a playlist line's 32 cells selected")
    lines.append(table('rt_sel', parts['sel']))
    open(os.path.join(art, 'radio_parts.inc'), 'w').write('\n'.join(lines) + '\n')
    print('tiles', len(T.list), 'from', FIRST, 'to', FIRST + len(T.list) - 1)


if __name__ == '__main__':
    if len(sys.argv) == 3 and sys.argv[1] == '--mock':
        mock(sys.argv[2])
    else:
        write()
