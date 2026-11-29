#!/usr/bin/env python3
"""display.py: Netplay Display, the heading font of netplay-server's pages.

A very condensed, heavy, slanted all-caps face: squared forms, stems heavier
than bars, rounded outer corners and tight counters. It is drawn here, glyph
by glyph, from geometry (rounded rectangles, polygons and strokes, joined and
cut with skia-pathops), slanted 11 degrees and written as a TrueType font
with fontTools. Lowercase letters map to the capitals, so text needs no
text-transform. Coverage: A-Z, 0-9 (tabular), the common punctuation, and
Å Ä Ö Æ Ø Ü É È Ê Á À Ñ Ç.

Licence: GPL-3.0, the same as netplay-server (../../LICENSE).

The server embeds the output (np_display.ttf, committed); run this only to
change the font. Neither package is needed by the server, so run it in a
container, from server/:

    docker run --rm -v "$PWD":/w -w /w python:3.12-slim sh -c \\
      'pip install -q fonttools==4.55.3 skia-pathops==0.8.0.post2 &&
       python3 -I fonts/display.py np_display.ttf'
"""
import math
import sys

import pathops
from fontTools.fontBuilder import FontBuilder
from fontTools.misc.transform import Transform
from fontTools.pens.areaPen import AreaPen
from fontTools.pens.boundsPen import BoundsPen
from fontTools.pens.cu2quPen import Cu2QuPen
from fontTools.pens.ttGlyphPen import TTGlyphPen

# ---------------------------------------------------------------- the grid --

UPM = 1000
H = 700          # cap height (the whole design is capitals)
ASC, DESC = 800, -200
SLANT = 11       # degrees
V = 118          # vertical stems
T = 98           # horizontal bars
DG = 112         # diagonal strokes (measured across)
W = 340          # the usual letter
SB = 30          # side bearing, each side
R = 58           # outer corners
RO = 92          # outer corners of the bowls (O, D, C, ...)
RE = 26          # stem ends (the feet of H, the ends of bars)
RI = 14          # inner corners of the counters
M0, M1 = 301, 301 + T          # the middle bar (E, F, H)
K0, K1 = 304, 304 + T          # the waist of S, 2, 5, 6, 9

KAPPA = 0.5522847498

# ---------------------------------------------------------- the geometry --


def rrect(x0, y0, x1, y1, r=0, tl=None, tr=None, br=None, bl=None):
    """A rectangle whose corners are rounded by r (or each by its own)."""
    def c(v):
        v = r if v is None else v
        return max(0.0, min(v, (x1 - x0) / 2, (y1 - y0) / 2))
    tl, tr, br, bl = c(tl), c(tr), c(br), c(bl)
    k = KAPPA
    p = pathops.Path()
    p.moveTo(x0 + bl, y0)
    p.lineTo(x1 - br, y0)
    if br:
        p.cubicTo(x1 - br + br * k, y0, x1, y0 + br - br * k, x1, y0 + br)
    p.lineTo(x1, y1 - tr)
    if tr:
        p.cubicTo(x1, y1 - tr + tr * k, x1 - tr + tr * k, y1, x1 - tr, y1)
    p.lineTo(x0 + tl, y1)
    if tl:
        p.cubicTo(x0 + tl - tl * k, y1, x0, y1 - tl + tl * k, x0, y1 - tl)
    p.lineTo(x0, y0 + bl)
    if bl:
        p.cubicTo(x0, y0 + bl - bl * k, x0 + bl - bl * k, y0, x0 + bl, y0)
    p.close()
    return p


def rect_open(x0, y0, x1, y1):
    """A plain rectangle (a cut)."""
    return rrect(x0, y0, x1, y1, 0)


def poly(*pts):
    p = pathops.Path()
    p.moveTo(*pts[0])
    for q in pts[1:]:
        p.lineTo(*q)
    p.close()
    return p


def diag(xa, ya, xb, yb, t=DG, edge="left"):
    """A straight stroke t thick (across) between heights ya and yb, its ends
    cut level. xa and xb place the stroke's left edge at ya and at yb
    (edge "left"), its right edge ("right") or its middle ("mid")."""
    dx, dy = xb - xa, yb - ya
    # the stroke's width along a level line: t / sin(its angle)
    hw = t * math.hypot(dx, dy) / abs(dy)
    off = {"left": 0.0, "right": -hw, "mid": -hw / 2}[edge]
    xa, xb = xa + off, xb + off
    return poly((xa, ya), (xa + hw, ya), (xb + hw, yb), (xb, yb))


def hw_of(xa, ya, xb, yb, t=DG):
    """The level width of a stroke as diag() draws it."""
    return t * math.hypot(xb - xa, yb - ya) / abs(yb - ya)


def U(*ps):
    out = pathops.Path()
    for p in ps:
        out = pathops.op(out, p, pathops.PathOp.UNION)
    return out


def D(a, *bs):
    for b in bs:
        a = pathops.op(a, b, pathops.PathOp.DIFFERENCE)
    return a


def X(a, b):
    return pathops.op(a, b, pathops.PathOp.INTERSECTION)


def tf(p, t):
    return p.transform(*t)


def move(p, dx, dy=0):
    return tf(p, Transform().translate(dx, dy))


def turn(p, w, h=H):
    """Turned half round inside a box w wide, h high."""
    return tf(p, Transform(-1, 0, 0, -1, w, h))


def flip(p, w):
    """Mirrored left to right inside a box w wide."""
    return tf(p, Transform(-1, 0, 0, 1, w, 0))


def box(p, w, r=R, y0=0, y1=H):
    """Cut to the letter's box with its corners rounded: the outer corners of
    diagonal letters."""
    return X(p, rrect(0, y0, w, y1, r))


def ring(x0, y0, x1, y1, ro=RO, ri=RI * 2, sx=V, sy=T):
    return D(rrect(x0, y0, x1, y1, ro), rrect(x0 + sx, y0 + sy, x1 - sx, y1 - sy, ri))


# ------------------------------------------------------------ the glyphs --

GLYPHS = {}      # name: (draw function, width, (left, right) bearing)
CMAP = {}        # code point: name


def glyph(name, chars, width, sb=(SB, SB)):
    def reg(fn):
        GLYPHS[name] = (fn, width, sb)
        for ch in chars:
            CMAP[ord(ch)] = name
            if ch.isalpha() and ch.lower() != ch:
                CMAP[ord(ch.lower())] = name
        return fn
    return reg


# The capitals.

@glyph("A", "A", W)
def g_A(w=W):
    return D(rrect(0, 0, w, H, tl=RO + 20, tr=RO + 20, bl=RE, br=RE),
             rrect(V, 250 + T, w - V, H - T, tl=RI * 3, tr=RI * 3, bl=RI, br=RI),
             rect_open(V, -10, w - V, 250))


@glyph("B", "B", W)
def g_B(w=W):
    up = rrect(0, 330, w - 34, H, tl=R, tr=RO * 0.8, br=RE)
    lo = rrect(0, 0, w, 330 + T, bl=R, br=RO * 0.8, tr=RE)
    return D(U(up, lo), rrect(V, 330 + T, w - 34 - V, H - T, RI),
             rrect(V, T, w - V, 330, RI))


@glyph("C", "C", W)
def g_C(w=W):
    return D(ring(0, 0, w, H), rect_open(w - V - 1, 238, w + 1, H - 238))


@glyph("D", "D", W)
def g_D(w=W):
    return D(rrect(0, 0, w, H, tl=R, bl=R, tr=RO + 18, br=RO + 18),
             rrect(V, T, w - V, H - T, tl=RI, bl=RI, tr=RI * 3, br=RI * 3))


@glyph("E", "E", 304)
def g_E(w=304):
    return U(rrect(0, 0, V, H, tl=R, bl=R),
             rrect(0, H - T, w, H, tl=R, tr=RE),
             rrect(0, M0, w - 34, M1, tr=RE * 0.6, br=RE * 0.6),
             rrect(0, 0, w, T, bl=R, br=RE))


@glyph("F", "F", 300)
def g_F(w=300):
    return U(rrect(0, 0, V, H, tl=R, bl=RE, br=RE),
             rrect(0, H - T, w, H, tl=R, tr=RE),
             rrect(0, M0 - 20, w - 34, M1 - 20, tr=RE * 0.6, br=RE * 0.6))


@glyph("G", "G", W)
def g_G(w=W):
    shelf = rrect(150, 280, w - V + 1, 280 + T, tl=RE * 0.6, bl=RE * 0.6)
    return U(D(ring(0, 0, w, H), rect_open(w - V - 1, 280 + T, w + 1, H - 232)), shelf)


@glyph("H", "H", W)
def g_H(w=W):
    return U(rrect(0, 0, V, H, tl=R, bl=R, tr=RE, br=RE),
             rrect(w - V, 0, w, H, tr=R, br=R, tl=RE, bl=RE),
             rect_open(V - 1, M0, w - V + 1, M1))


@glyph("I", "I", V)
def g_I(w=V):
    return rrect(0, 0, V, H, R * 0.55)


@glyph("J", "J", 306)
def g_J(w=306):
    return U(rrect(w - V, T, w, H, tr=R, tl=RE),
             D(rrect(0, 0, w, 250, bl=RO * 0.85, br=RO * 0.85, tl=RE),
               rrect(V, T, w - V, 251, bl=RI, br=RI)))


@glyph("K", "K", W + 6, (SB, SB - 8))
def g_K(w=W + 6):
    stem = rrect(0, 0, V, H, tl=R, bl=R, tr=RE, br=RE)
    arm = diag(V - 26, 210, w, H, DG - 6, edge="right")
    leg = diag(V + 6, 440, w, 0, DG, edge="right")
    return box(U(stem, arm, leg), w)


@glyph("L", "L", 292)
def g_L(w=292):
    return U(rrect(0, 0, V, H, tl=R, tr=RE, bl=R),
             rrect(0, 0, w, T, bl=R, br=RE))


def m_shape(w, t=DG - 10, deep=196):
    st = V - 6
    left = rrect(0, 0, st, H, tl=R, bl=R, tr=RE, br=RE)
    right = rrect(w - st, 0, w, H, tr=R, br=R, tl=RE, bl=RE)
    # the middle: two strokes from the tops of the stems to a point low down
    hw = hw_of(0, H, w / 2, deep, t)
    a = diag(st * 0.2, H, w / 2 - hw / 2 + 2, deep, t)
    b = flip(a, w)
    return box(U(left, right, a, b), w)


@glyph("M", "M", 486)
def g_M(w=486):
    return m_shape(w)


@glyph("N", "N", W)
def g_N(w=W):
    st = V - 8
    # the stroke's left edge starts at the stem's outer edge at the top and its
    # right edge ends at the right stem's outer edge at the bottom
    hw = hw_of(0, H, w, 0, DG + 6)
    d = poly((0, H), (hw, H), (w, 0), (w - hw, 0))
    return box(U(rrect(0, 0, st, H, tl=R, bl=R, br=RE),
                 rrect(w - st, 0, w, H, tr=R, br=R, tl=RE), d), w)


@glyph("O", "O", W + 10)
def g_O(w=W + 10):
    return ring(0, 0, w, H)


@glyph("P", "P", W - 4)
def g_P(w=W - 4):
    return U(rrect(0, 0, V, H, tl=R, bl=R, br=RE),
             D(rrect(0, 290, w, H, tl=R, tr=RO * 0.85, br=RO * 0.85),
               rrect(V, 290 + T, w - V, H - T, RI)))


@glyph("Q", "Q", W + 10, (SB, SB - 6))
def g_Q(w=W + 10):
    tail = diag(w * 0.50, 170, w + 16, -64, T - 8, edge="right")
    tail = X(tail, rrect(0, -64, w + 16, H, br=RE))
    return U(ring(0, 0, w, H), tail)


@glyph("R", "R", W)
def g_R(w=W):
    # P with a leg (B without its bottom): P's stem and bowl as they are, and
    # under the bowl's round lower corner a straight leg down to a foot, its
    # top rounded where it meets the bowl; no diagonal, so not taken for an A
    r = 40
    p = U(rrect(0, 0, V, H, tl=R, bl=R, br=RE),
          D(rrect(0, 290, w, H, tl=R, tr=RO * 0.85, br=RO * 0.85),
            rrect(V, 290 + T, w - V, H - T, RI)))
    leg = rrect(w - V, 0, w, 290, tr=r, bl=RE, br=R)
    return U(p, leg)


@glyph("S", "S", W)
def g_S(w=W):
    a, b = RO * 0.8, RO * 0.62
    return U(rrect(0, H - T, w, H, tl=a, tr=RE * 1.4),
             rrect(0, K0, V, H, tl=a, bl=b),
             rrect(0, K0, w - V + 1, K1, bl=b),
             rrect(w - V, 0, w, K1, tr=b, br=a),
             rrect(w - V - 1, K0, w, K1, tr=b),
             rrect(0, 0, w, T, br=a, bl=RE * 1.4))


@glyph("T", "T", 316, (SB - 8, SB - 8))
def g_T(w=316):
    return U(rrect(0, H - T, w, H, tl=R, tr=R, bl=RE * 0.6, br=RE * 0.6),
             rrect((w - V) / 2, 0, (w + V) / 2, H, bl=RE, br=RE))


@glyph("U", "U", W)
def g_U(w=W):
    return D(rrect(0, 0, w, H, bl=RO + 10, br=RO + 10, tl=R, tr=R),
             rrect(V, T, w - V, H + 10, bl=RI * 3, br=RI * 3))


@glyph("V", "V", W + 10, (SB - 10, SB - 10))
def g_V(w=W + 10):
    b = 112                                   # the flat bottom
    outer = poly((0, H), (w, H), (w / 2 + b / 2, 0), (w / 2 - b / 2, 0))
    hw = hw_of(0, H, w / 2 - b / 2, 0, DG)
    # the inner edges: parallel to the outer ones, hw further in, meeting low
    slope = (w / 2 - b / 2) / H               # x per unit of y going down
    apex_y = H - (w / 2 - hw) / slope
    inner = poly((hw - 10 * slope, H + 10), (w - hw + 10 * slope, H + 10), (w / 2, apex_y))
    return box(D(outer, inner), w)


@glyph("W", "W", 486)
def g_W(w=486):
    return turn(m_shape(w), w)


@glyph("X", "X", W + 4, (SB - 10, SB - 10))
def g_X(w=W + 4):
    t = DG + 2
    hw = hw_of(0, H, w, 0, t) * 0.92
    a = poly((0, H), (hw, H), (w, 0), (w - hw, 0))
    b = poly((w - hw, H), (w, H), (hw, 0), (0, 0))
    return box(U(a, b), w)


@glyph("Y", "Y", W + 4, (SB - 10, SB - 10))
def g_Y(w=W + 4):
    j = 320                                   # where the arms meet the stem
    hw = hw_of(0, H, w / 2 - V / 2, j, DG)
    a = poly((0, H), (hw, H), (w / 2 + V / 2, j), (w / 2 + V / 2 - hw, j))
    b = flip(a, w)
    stem = rrect((w - V) / 2, 0, (w + V) / 2, j + 40, bl=RE, br=RE)
    return box(U(a, b, stem), w)


@glyph("Z", "Z", W - 10)
def g_Z(w=W - 10):
    hw = hw_of(w, H - T, 0, T, DG + 4)
    d = poly((w - hw, H - T + 2), (w, H - T + 2), (hw, T - 2), (0, T - 2))
    return box(U(rrect(0, H - T, w, H, tl=RE, tr=R),
                 rrect(0, 0, w, T, bl=R, br=RE), d), w)


# The digits: all one width (tabular).

DW = 320


@glyph("zero", "0", DW)
def g_0(w=DW):
    return ring(0, 0, w, H, ro=RO - 6)


@glyph("one", "1", DW)
def g_1(w=DW):
    x1 = w / 2 + V / 2 + 34
    x0 = x1 - V
    return U(rrect(x0, 0, x1, H, tr=R * 0.7, bl=RE, br=RE),
             rrect(x0 - 108, H - T - 30, x0 + 1, H, tl=R * 0.6, bl=RE))


@glyph("two", "2", DW)
def g_2(w=DW):
    a, b = RO * 0.8, RO * 0.62
    return U(rrect(0, H - T, w, H, tl=RE * 1.4, tr=a),
             rrect(w - V, K0, w, H, tr=a, br=b),
             rrect(V - 1, K0, w, K1, br=b),
             rrect(0, K0, V + 1, K1, tl=b),
             rrect(0, 0, V, K1, tl=b, bl=R * 0.6),
             rrect(0, 0, w, T, bl=R * 0.6, br=RE))


@glyph("three", "3", DW)
def g_3(w=DW):
    a = RO * 0.8
    return U(rrect(0, H - T, w, H, tl=RE * 1.4, tr=a),
             rrect(w - V, 0, w, H, tr=a, br=a),
             rrect(84, K0, w, K1, tl=RE, bl=RE),
             rrect(0, 0, w, T, bl=RE * 1.4, br=a))


@glyph("four", "4", DW)
def g_4(w=DW):
    x1 = w - 26
    return U(rrect(0, 214, V, H, tl=R * 0.8, tr=RE, bl=RE),
             rrect(0, 214, w, 214 + T, bl=RE, br=RE, tr=RE),
             rrect(x1 - V, 0, x1, H, tr=R * 0.8, tl=RE, bl=RE, br=RE))


@glyph("five", "5", DW)
def g_5(w=DW):
    a, b = RO * 0.8, RO * 0.62
    return U(rrect(0, H - T, w, H, tl=RE * 0.6, tr=RE),
             rrect(0, K0, V, H, tl=RE * 0.6, bl=RE * 0.6),
             rrect(0, K0, w - V + 1, K1, bl=RE * 0.6),
             rrect(w - V, 0, w, K1, tr=b, br=a),
             rrect(w - V - 1, K0, w, K1, tr=b),
             rrect(0, 0, w, T, br=a, bl=RE * 1.4))


@glyph("six", "6", DW)
def g_6(w=DW):
    return D(rrect(0, 0, w, H, tl=RO * 0.85, bl=RO * 0.85, br=RO * 0.85, tr=RE * 1.4),
             rrect(V, T, w - V, K0, RI),
             rect_open(V, K1, w + 1, H - T))


@glyph("seven", "7", DW)
def g_7(w=DW):
    top = rrect(0, H - T, w, H, tl=RE * 1.4, tr=R)
    hw = hw_of(w, H - T, 54, 0, DG)
    d = poly((w - hw, H - T + 1), (w, H - T + 1), (54 + hw, 0), (54, 0))
    return box(U(top, d), w)


@glyph("eight", "8", DW)
def g_8(w=DW):
    a = RO * 0.8
    up = rrect(14, 330, w - 14, H, a)
    lo = rrect(0, 0, w, 330 + T, a)
    return D(U(up, lo), rrect(14 + V, 330 + T, w - 14 - V, H - T, RI),
             rrect(V, T, w - V, 330, RI))


@glyph("nine", "9", DW)
def g_9(w=DW):
    return turn(g_6(w), w)


# Punctuation.

DOT = 116


def dot(x=0, y=0, s=DOT):
    return rrect(x, y, x + s, y + s - 6, 22)


@glyph("space", "  ", 170, (0, 0))
def g_space(w=170):
    return pathops.Path()


@glyph("period", ".", DOT)
def g_period(w=DOT):
    return dot()


def comma_at(y):
    tail = poly((DOT - 54, y + 4), (DOT, y + 4), (34, y - 150), (-10, y - 150))
    return U(dot(0, y), X(tail, rrect(-20, y - 150, DOT, y + 20, bl=RE)))


@glyph("comma", ",", DOT)
def g_comma(w=DOT):
    return comma_at(0)


@glyph("colon", ":", DOT)
def g_colon(w=DOT):
    return U(dot(), dot(0, 400))


@glyph("semicolon", ";", DOT)
def g_semicolon(w=DOT):
    return U(comma_at(0), dot(0, 400))


@glyph("exclam", "!", V)
def g_exclam(w=V):
    return U(rrect(0, 186, V, H, tl=R * 0.55, tr=R * 0.55, bl=RE * 0.6, br=RE * 0.6), dot(1, 0, V - 2))


@glyph("question", "?", 300)
def g_question(w=300):
    a = RO * 0.8
    sx = (w - V) / 2 + 10
    return U(rrect(0, H - T, w, H, tl=a, tr=a),
             rrect(w - V, 330, w, H, tr=a, br=RE * 1.6),
             rrect(sx, 330, w - V + 1, 330 + T, tl=RE),
             rrect(sx, 186, sx + V, 330 + T, bl=RE * 0.6, br=RE * 0.6),
             dot(sx, 0, V))


@glyph("quotesingle", "'", 84)
def g_quotesingle(w=84):
    return rrect(0, H - 250, 84, H, tl=RE, tr=RE, bl=RE * 0.4, br=RE * 0.4)


@glyph("quotedbl", '"', 84 * 2 + 54)
def g_quotedbl(w=222):
    return U(g_quotesingle(), move(g_quotesingle(), 84 + 54))


def quote_r(x=0):
    """’: a comma's shape, smaller, at the top."""
    s = 92
    body = rrect(x, H - s, x + s, H, 18)
    tail = poly((x + s - 44, H - s + 4), (x + s, H - s + 4), (x + 30, H - s - 120), (x - 6, H - s - 120))
    return U(body, X(tail, rrect(x - 20, H - s - 120, x + s, H, bl=RE * 0.6)))


@glyph("quoteright", "’", 92)
def g_quoteright(w=92):
    return quote_r()


@glyph("quoteleft", "‘", 92)
def g_quoteleft(w=92):
    return tf(quote_r(), Transform(-1, 0, 0, -1, 92, 2 * H - 212))


@glyph("quotedblright", "”", 92 * 2 + 40)
def g_quotedblright(w=224):
    return U(quote_r(), quote_r(92 + 40))


@glyph("quotedblleft", "“", 92 * 2 + 40)
def g_quotedblleft(w=224):
    q = g_quoteleft()
    return U(q, move(q, 92 + 40))


@glyph("hyphen", "-", 224)
def g_hyphen(w=224):
    return rrect(0, 262, w, 262 + T, RE * 0.6)


@glyph("endash", "–", 440)
def g_endash(w=440):
    return rrect(0, 262, w, 262 + T, RE * 0.6)


@glyph("emdash", "—", 880)
def g_emdash(w=880):
    return rrect(0, 262, w, 262 + T, RE * 0.6)


@glyph("underscore", "_", 440, (0, 0))
def g_underscore(w=440):
    return rrect(0, -150, w, -150 + 80, RE * 0.4)


@glyph("periodcentered", "·", DOT)
def g_periodcentered(w=DOT):
    return dot(0, 262 + T / 2 - DOT / 2 + 3)


@glyph("slash", "/", 300, (SB - 14, SB - 14))
def g_slash(w=300):
    hw = hw_of(0, -60, w, H + 40, DG - 10)
    d = poly((0, -60), (hw, -60), (w, H + 40), (w - hw, H + 40))
    return X(d, rrect(0, -60, w, H + 40, RE))


def paren(w=200):
    return D(rrect(0, -110, w, H + 60, tl=160, bl=160, tr=RE * 0.6, br=RE * 0.6),
             rrect(V - 10, -110 + T - 12, w + 1, H + 60 - T + 12, tl=70, bl=70))


@glyph("parenleft", "(", 200)
def g_parenleft(w=200):
    return paren(w)


@glyph("parenright", ")", 200)
def g_parenright(w=200):
    return flip(paren(w), w)


@glyph("plus", "+", 380)
def g_plus(w=380):
    c = 312
    return U(rrect(0, c - T / 2, w, c + T / 2, RE * 0.6),
             rrect(w / 2 - V / 2, c - w / 2 + 10, w / 2 + V / 2, c + w / 2 - 10, RE * 0.6))


@glyph("equal", "=", 380)
def g_equal(w=380):
    return U(rrect(0, 186, w, 186 + 92, RE * 0.6), rrect(0, 346, w, 346 + 92, RE * 0.6))


@glyph("numbersign", "#", 480)
def g_numbersign(w=480):
    s = 96
    return U(rrect(0, 196, w, 196 + 90, RE * 0.5), rrect(0, 414, w, 414 + 90, RE * 0.5),
             rrect(98, 0, 98 + s, H, RE * 0.5), rrect(w - 98 - s, 0, w - 98, H, RE * 0.5))


@glyph("percent", "%", 560)
def g_percent(w=560):
    sm = 200
    o1 = ring(0, H - 300, sm, H, ro=48, ri=10, sx=72, sy=74)
    o2 = ring(w - sm, 0, w, 300, ro=48, ri=10, sx=72, sy=74)
    hw = hw_of(w - 140, H, 140, 0, 90)
    d = poly((w - 140 - hw / 2 + 20, H), (w - 140 + hw / 2 + 20, H), (140 + hw / 2 - 20, 0), (140 - hw / 2 - 20, 0))
    return U(o1, o2, X(d, rrect(0, 0, w, H, RE)))


@glyph("asterisk", "*", 360)
def g_asterisk(w=360):
    c = (w / 2, H - 170)
    arm = rrect(-42, -165, 42, 165, RE * 0.8)
    out = pathops.Path()
    for a in (0, 60, 120):
        t = Transform().translate(*c).rotate(math.radians(a))
        out = U(out, tf(arm, t))
    return out


def amp(w=430):
    """&: a small closed loop on top, a bowl below it open at the upper right
    (its right side rising as the arm), and the leg from the loop down through
    the bowl to the lower right."""
    top = ring(40, 392, 270, H, ro=72, ri=10, sx=94, sy=88)
    lo = D(rrect(0, 0, 330, 480, tl=RO * 0.7, bl=RO * 0.85, br=RO * 0.6, tr=RE),
           rrect(V, T, 330 - V, 480 - T, RI))
    lo = D(lo, rect_open(330 - V - 1, 300, 331, 481))
    leg = diag(176, 440, w, 0, DG - 4, edge="right")
    return box(U(top, lo, leg), w)


@glyph("ampersand", "&", 430)
def g_ampersand(w=430):
    return amp(w)


@glyph("at", "@", 620)
def g_at(w=620):
    """@: an a (a squared bowl with its stem) inside an open squared ring."""
    outer = D(rrect(0, -60, w, H, RO), rrect(86, -60 + 84, w - 86, H - 84, RI * 2))
    outer = D(outer, rect_open(w / 2 - 20, -61, w + 1, -60 + 84 + 1))   # opens at the lower right
    inner = D(rrect(160, 110, w - 160, H - 180, tl=RO * 0.6, bl=RO * 0.6, tr=RE, br=RE),
              rrect(160 + 90, 110 + 84, w - 160 - 90, H - 180 - 84, RI))
    tailb = rrect(w - 160 - 90, 24, w - 86 + 1, 24 + 86, br=RE)
    return U(outer, inner, tailb)


# The accents, centred on x = 0, above the capitals.

AC = H + 46     # their foot


def acc_dieresis():
    s, g = 104, 50
    return U(rrect(-g / 2 - s, AC, -g / 2, AC + s - 8, 20), rrect(g / 2, AC, g / 2 + s, AC + s - 8, 20))


def acc_ring():
    return ring(-80, AC - 10, 80, AC + 136, ro=46, ri=8, sx=58, sy=50)


def acc_acute():
    hw = hw_of(-50, AC, 50, AC + 112, 74)
    return poly((-60 - hw / 2, AC), (-60 + hw / 2, AC), (60 + hw / 2, AC + 112), (60 - hw / 2, AC + 112))


def acc_grave():
    return flip(acc_acute(), 0)


def acc_circumflex():
    hw = hw_of(-110, AC, 0, AC + 112, 74)
    a = poly((-118, AC), (-118 + hw, AC), (hw / 2, AC + 112), (-hw / 2, AC + 112))
    return U(a, flip(a, 0))


def acc_tilde():
    """A squared wave: up at the left, across, down, across, up at the right."""
    e = RE * 0.6
    return U(rrect(-150, AC, -150 + 64, AC + 72, bl=e, tl=e),
             rrect(-150, AC + 44, 10, AC + 110, tl=e, tr=e),
             rrect(-54, AC, 10, AC + 110),
             rrect(-54, AC, 150, AC + 66, bl=e, br=e),
             rrect(150 - 64, AC, 150, AC + 110, tr=e, br=e))


def acc_cedilla():
    return U(rrect(-34, -96, 30, 6),
             D(rrect(-96, -210, 60, -70, tr=RE * 1.6, br=RE * 1.6, bl=RE * 0.4),
               rrect(-97, -210 + 58, 60 - 64, -70 - 54)))


def accented(name, ch, base, acc, w=None):
    fn, bw, sb = GLYPHS[base]
    w = bw if w is None else w

    @glyph(name, ch, w, sb)
    def g(w=w, fn=fn, acc=acc):
        return U(fn(), move(acc(), w / 2))
    return g


accented("Aring", "Å", "A", acc_ring)
accented("Adieresis", "Ä", "A", acc_dieresis)
accented("Odieresis", "Ö", "O", acc_dieresis)
accented("Udieresis", "Ü", "U", acc_dieresis)
accented("Eacute", "É", "E", acc_acute)
accented("Egrave", "È", "E", acc_grave)
accented("Ecircumflex", "Ê", "E", acc_circumflex)
accented("Aacute", "Á", "A", acc_acute)
accented("Agrave", "À", "A", acc_grave)
accented("Ntilde", "Ñ", "N", acc_tilde)


@glyph("Ccedilla", "Ç", W)
def g_Ccedilla(w=W):
    return U(g_C(w), move(acc_cedilla(), w / 2))


AEW = W - V + 296


@glyph("AE", "Æ", AEW)
def g_AE(w=AEW):
    a = W
    left = D(rrect(0, 0, a, H, tl=RO + 20, bl=RE, br=RE),
             rrect(V, 250 + T, a - V, H - T, tl=RI * 3, tr=RI, bl=RI, br=RI),
             rect_open(V, -10, a - V, 250))
    x = a - V
    return U(left, rrect(x, H - T, w, H, tr=RE),
             rrect(x, M0, w - 34, M1, tr=RE * 0.6, br=RE * 0.6),
             rrect(x, 0, w, T, br=RE))


@glyph("Oslash", "Ø", W + 10)
def g_Oslash(w=W + 10):
    hw = hw_of(-24, -40, w + 24, H + 40, T - 10)
    d = poly((-24, -40), (-24 + hw, -40), (w + 24, H + 40), (w + 24 - hw, H + 40))
    return U(g_O(w), X(d, rrect(-24, -40, w + 24, H + 40, RE)))


@glyph(".notdef", "", 420)
def g_notdef(w=420):
    return D(rect_open(0, 0, w, H), rect_open(60, 60, w - 60, H - 60))


# ----------------------------------------------------------- the font --


def build(out):
    tan = math.tan(math.radians(SLANT))
    order = [".notdef"] + sorted(n for n in GLYPHS if n != ".notdef")
    glyf, metrics = {}, {}
    ymax, ymin = ASC, DESC
    for name in order:
        fn, width, (lsb, rsb) = GLYPHS[name]
        path = pathops.simplify(fn(), fix_winding=True)
        # the slant, about the middle of the cap height, and the bearing
        path = path.transform(*Transform(1, 0, tan, 1, lsb - tan * H / 2, 0))
        ap = AreaPen()
        path.draw(ap)
        pen = TTGlyphPen(None)
        # TrueType wants the outer contours clockwise (a negative area)
        path.draw(Cu2QuPen(pen, 1.0, reverse_direction=ap.value > 0))
        glyf[name] = pen.glyph()
        bp = BoundsPen(None)
        path.draw(bp)
        if bp.bounds:
            ymin, ymax = min(ymin, bp.bounds[1]), max(ymax, bp.bounds[3])
        metrics[name] = lsb + width + rsb
    fb = FontBuilder(UPM, isTTF=True)
    fb.setupGlyphOrder(order)
    fb.setupCharacterMap(CMAP)
    fb.setupGlyf(glyf)
    gt = fb.font["glyf"]
    hmtx = {}
    for name in order:
        g = gt[name]
        g.recalcBounds(gt)
        hmtx[name] = (round(metrics[name]), getattr(g, "xMin", 0) if g.numberOfContours else 0)
    fb.setupHorizontalMetrics(hmtx)
    fb.setupHorizontalHeader(ascent=ASC, descent=DESC, caretSlopeRise=1000,
                             caretSlopeRun=round(1000 * tan))
    copy = "Netplay Display, drawn for netplay-server."
    fb.setupNameTable({
        "copyright": copy,
        "familyName": "Netplay Display",
        "styleName": "Bold Italic",
        "uniqueFontIdentifier": "Netplay Display Bold Italic 1.000",
        "fullName": "Netplay Display Bold Italic",
        "psName": "NetplayDisplay-BoldItalic",
        "version": "Version 1.000",
        "description": "A condensed, heavy, slanted all-caps face for headings, drawn from geometry by display.py.",
        "licenseDescription": "Licensed under the GNU General Public License, version 3, the same licence as netplay-server.",
        "licenseInfoURL": "https://www.gnu.org/licenses/gpl-3.0.html",
    })
    fb.setupOS2(sTypoAscender=ASC, sTypoDescender=DESC, sTypoLineGap=0,
                usWinAscent=math.ceil(ymax), usWinDescent=math.ceil(-ymin),
                usWeightClass=800, usWidthClass=3, fsSelection=0x21, achVendID="NONE",
                sxHeight=H, sCapHeight=H, fsType=0)
    fb.setupPost(italicAngle=-SLANT, underlinePosition=-130, underlineThickness=70)
    fb.font["head"].macStyle = 0x03
    fb.setupMaxp()
    fb.save(out)
    print(out, len(order), "glyphs")


if __name__ == "__main__":
    build(sys.argv[1] if len(sys.argv) > 1 else "np_display.ttf")
