#!/usr/bin/env python3
"""battle_sound.py: the boss fight's sounds: samples synthesized here (no
recordings), encoded as BRR, effect scripts for sound_driver.s, all of it as
the part "NPA1" (art/sound.bin) the program uploads into the SPC700 through
its IPL ROM, and art/sfx.inc (the effects' numbers for battle.s).

    python3 battle_sound.py [ARAM_IMAGE]   (ARAM_IMAGE: the whole 64 KB for
                                            a test in an SPC emulator)
"""
import math
import os
import random
import struct
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
from spc_asm import assemble  # noqa: E402

R = random.Random(1987)
TICK = 1 / 200.0


# ---------------------------------------------------------------- synthesis

def secs(n, sr):
    return int(n * sr)


def noise(n):
    return [R.uniform(-1.0, 1.0) for _ in range(n)]


class SVF:
    """a state-variable filter (Simper's, stable at any cutoff)"""

    def __init__(self, sr):
        self.sr, self.ic1, self.ic2 = sr, 0.0, 0.0

    def run(self, x, fc, q=0.707):
        fc = min(max(fc, 10.0), self.sr * 0.49)
        g = math.tan(math.pi * fc / self.sr)
        k = 1.0 / q
        a1 = 1.0 / (1.0 + g * (g + k))
        a2 = g * a1
        a3 = g * a2
        v3 = x - self.ic2
        v1 = a1 * self.ic1 + a2 * v3
        v2 = self.ic2 + a2 * self.ic1 + a3 * v3
        self.ic1 = 2 * v1 - self.ic1
        self.ic2 = 2 * v2 - self.ic2
        return v2, v1, x - k * v1 - v2     # low, band, high


def filt(x, sr, kind, fc, q=0.707):
    """x through a low/band/high pass; fc a number or a function of t"""
    f = SVF(sr)
    i = {'lp': 0, 'bp': 1, 'hp': 2}[kind]
    out = []
    for n, v in enumerate(x):
        c = fc(n / sr) if callable(fc) else fc
        out.append(f.run(v, c, q)[i])
    return out


def osc(n, sr, freq, shape='sin', phase=0.0):
    """an oscillator; freq a number or a function of t"""
    out, ph = [], phase
    for i in range(n):
        f = freq(i / sr) if callable(freq) else freq
        ph += f / sr
        ph -= math.floor(ph)
        if shape == 'sin':
            out.append(math.sin(2 * math.pi * ph))
        elif shape == 'saw':
            out.append(2 * ph - 1)
        elif shape == 'tri':
            out.append(4 * abs(ph - 0.5) - 1)
        else:
            out.append(1.0 if ph < 0.5 else -1.0)
    return out


def env(n, sr, fn):
    return [fn(i / sr) for i in range(n)]


def mul(*xs):
    n = min(len(x) for x in xs)
    out = [1.0] * n
    for x in xs:
        for i in range(n):
            out[i] *= x[i]
    return out


def mix(n, *parts):
    """parts: (signal, gain, offset seconds-as-samples)"""
    out = [0.0] * n
    for p in parts:
        sig, g = p[0], p[1]
        off = p[2] if len(p) > 2 else 0
        for i, v in enumerate(sig):
            j = i + off
            if 0 <= j < n:
                out[j] += v * g
    return out


def sat(x, drive):
    k = math.tanh(drive)
    return [math.tanh(v * drive) / k for v in x]


def norm(x, peak=0.92):
    m = max(abs(v) for v in x) or 1.0
    return [v * peak / m for v in x]


def fade_tail(x, sr, t):
    n = len(x)
    k = int(t * sr)
    for i in range(max(0, n - k), n):
        x[i] *= (n - i) / k
    return x


def expd(tau):
    return lambda t: math.exp(-t / tau)


# ---------------------------------------------------------------- the samples
# each: (signal in -1..1, sample rate, loop start in samples or None)

def s_click():
    sr, n = 32000, 960
    a = env(n, sr, lambda t: math.exp(-t / 0.006))
    x = mix(n, (mul(osc(n, sr, 2600), a), 1.0),
            (mul(osc(n, sr, 5200), env(n, sr, expd(0.003))), 0.45),
            (mul(noise(n), env(n, sr, expd(0.0012))), 0.25))
    return norm(x), sr, None


def s_bell():
    """a bell: FM with a harmonic ratio (its tail one period of 32 samples:
    1000 Hz at 32 kHz, looped), a quickly dying inharmonic strike"""
    sr, n = 32000, 1024 + 32
    x = []
    for i in range(n):
        t = i / sr
        idx = 0.55 + 2.6 * math.exp(-t / 0.010)
        if i >= 1024:
            t0 = (1024 + (i - 1024) % 32) / sr
            t = t0
            idx = 0.55
        v = math.sin(2 * math.pi * 1000 * t + idx * math.sin(2 * math.pi * 3000 * t))
        if i < 1024:
            v += 0.35 * math.sin(2 * math.pi * 7130 * t) * math.exp(-t / 0.005)
        x.append(v)
    # the loop exactly periodic: the last 32 samples one period
    for i in range(1024, n):
        t = (i - 1024) / sr + 1024 / sr
        x[i] = math.sin(2 * math.pi * 1000 * t + 0.55 * math.sin(2 * math.pi * 3000 * t))
    return norm(x, 0.85), sr, 1024


def s_sparkle():
    sr, n = 32000, 2880
    x = mix(n, (mul(osc(n, sr, 4100), env(n, sr, expd(0.022))), 1.0),
            (mul(osc(n, sr, 6150), env(n, sr, expd(0.015))), 0.6),
            (mul(osc(n, sr, 8900), env(n, sr, expd(0.009))), 0.4),
            (mul(osc(n, sr, 11500), env(n, sr, expd(0.005))), 0.25),
            (mul(noise(n), env(n, sr, expd(0.0015))), 0.15))
    return norm(fade_tail(x, sr, 0.02)), sr, None


def s_slash():
    sr = 16000
    n = secs(0.25, sr)
    hit = int(0.055 * sr)
    swish_env = env(n, sr, lambda t: (min(1, t / 0.045) ** 2) * (1 if t < 0.055 else math.exp(-(t - 0.055) / 0.018)))
    swish = mul(filt(noise(n), sr, 'bp', lambda t: 1300 + 4200 * min(1, t / 0.055), 1.4), swish_env)
    m = n - hit
    ring = [0.0] * m
    for f, a, tau in ((2350, 0.5, 0.10), (3720, 0.35, 0.075), (5130, 0.25, 0.055), (6890, 0.16, 0.04)):
        for i in range(m):
            t = i / sr
            ring[i] += a * math.sin(2 * math.pi * f * t * (1 + 0.002 * math.sin(2 * math.pi * 30 * t))) * math.exp(-t / tau)
    crunch = mul(filt(noise(m), sr, 'lp', 2200), env(m, sr, expd(0.025)))
    thump = mul(osc(m, sr, lambda t: 70 + 90 * math.exp(-t / 0.025)), env(m, sr, expd(0.05)))
    x = mix(n, (swish, 0.9), (ring, 0.55, hit), (crunch, 0.9, hit), (thump, 0.8, hit))
    return norm(fade_tail(sat(x, 1.4), sr, 0.03)), sr, None


def s_swing():
    sr = 12000
    n = secs(0.16, sr)
    e = env(n, sr, lambda t: math.sin(math.pi * min(1, t / 0.16)) ** 2)
    x = mul(filt(noise(n), sr, 'bp', lambda t: 1900 - 1300 * t / 0.16, 0.9), e)
    return norm(x, 0.8), sr, None


def s_hit():
    sr = 12000
    n = secs(0.32, sr)
    click = mul(filt(noise(n), sr, 'hp', 1000), env(n, sr, expd(0.002)))
    crunch = mul(filt(noise(n), sr, 'lp', 2400), env(n, sr, expd(0.035)))
    thump = mul(osc(n, sr, lambda t: 45 + 95 * math.exp(-t / 0.025)), env(n, sr, expd(0.11)))
    x = mix(n, (click, 0.7), (crunch, 0.9), (thump, 1.0))
    return norm(fade_tail(sat(x, 2.0), sr, 0.05)), sr, None


def s_crack():
    sr = 16000
    n = secs(0.2, sr)
    spike = mul(noise(n), env(n, sr, expd(0.003)))
    imp = [0.0] * n
    for i in range(n):
        t = i / sr
        if R.random() < 0.3 * math.exp(-t / 0.05):
            imp[i] = R.choice((-1.0, 1.0)) * R.uniform(0.4, 1.0)
    crackle = filt(imp, sr, 'hp', 1800)
    bed = mul(filt(noise(n), sr, 'lp', 5000), env(n, sr, expd(0.045)))
    x = mix(n, (spike, 1.0), (crackle, 0.9), (bed, 0.6))
    return norm(fade_tail(sat(x, 1.6), sr, 0.04)), sr, None


def s_shatter():
    sr = 16000
    n = secs(0.34, sr)
    crunch = mul(filt(noise(n), sr, 'hp', 2500), env(n, sr, expd(0.016)))
    tinks = [0.0] * n
    for k in range(28):
        t0 = min(0.25, R.expovariate(1 / 0.06))
        f = R.uniform(2700, 7400)
        tau = R.uniform(0.012, 0.04)
        a = R.uniform(0.35, 1.0) * math.exp(-t0 / 0.15)
        s0 = int(t0 * sr)
        for i in range(s0, n):
            t = (i - s0) / sr
            tinks[i] += a * math.sin(2 * math.pi * f * t) * math.exp(-t / tau)
    x = mix(n, (crunch, 0.8), (tinks, 0.7))
    return norm(fade_tail(x, sr, 0.04)), sr, None


def s_fire():
    sr = 12000
    n = secs(0.5, sr)
    lfo, v = [], 0.0
    for i in range(n):
        if i % 60 == 0:
            target = R.uniform(0.45, 1.0)
        v += (target - v) * 0.02
        lfo.append(v)
    whoosh_env = env(n, sr, lambda t: min(1, t / 0.07) * (1 if t < 0.1 else math.exp(-(t - 0.1) / 0.22)))
    body = mul(filt(noise(n), sr, 'lp', lambda t: 500 + 2800 * min(1, t / 0.1) * math.exp(-max(0, t - 0.1) / 0.3), 0.9), whoosh_env, lfo)
    pops = [0.0] * n
    for i in range(n):
        if R.random() < 0.006:
            for j in range(i, min(n, i + 40)):
                pops[j] += R.uniform(-1, 1) * math.exp(-(j - i) / 6)
    pops = filt(pops, sr, 'hp', 1800)
    whomp = mul(osc(n, sr, lambda t: 50 + 50 * math.exp(-t / 0.06)), env(n, sr, lambda t: min(1, t / 0.02) * math.exp(-t / 0.12)))
    x = mix(n, (body, 1.0), (pops, 0.5), (whomp, 0.75))
    return norm(fade_tail(sat(x, 1.3), sr, 0.08)), sr, None


def s_boom():
    sr = 10000
    n = secs(0.55, sr)
    crack = mul(noise(n), env(n, sr, expd(0.004)))
    body = mul(filt(noise(n), sr, 'lp', lambda t: 180 + 3000 * math.exp(-t / 0.08)),
               env(n, sr, lambda t: (1 - math.exp(-t / 0.004)) * math.exp(-t / 0.16)))
    sub = mul(osc(n, sr, lambda t: 32 + 60 * math.exp(-t / 0.05)), env(n, sr, expd(0.22)))
    x = mix(n, (crack, 0.6), (body, 1.0), (sub, 0.9))
    return norm(fade_tail(sat(x, 2.4), sr, 0.1)), sr, None


def s_roar():
    sr = 10000
    n = secs(0.7, sr)
    src = osc(n, sr, lambda t: 72 * (1 + 0.28 * math.sin(math.pi * min(1, t / 0.7))) * (1 + 0.05 * math.sin(2 * math.pi * 7 * t)), 'saw')
    src = mix(n, (src, 1.0), (noise(n), 0.35))
    f1 = filt(src, sr, 'bp', 620, 3.0)
    f2 = filt(src, sr, 'bp', 1250, 4.0)
    f3 = filt(src, sr, 'bp', 2500, 5.0)
    e = env(n, sr, lambda t: min(1, t / 0.08) * (1 if t < 0.48 else math.exp(-(t - 0.48) / 0.09)))
    x = mul(mix(n, (f1, 1.0), (f2, 0.7), (f3, 0.35)), e)
    return norm(sat(norm(x), 2.2)), sr, None


def s_clang():
    sr = 16000
    n = secs(0.3, sr)
    parts = []
    for f, a, tau in ((612, 1.0, 0.22), (1543, 0.7, 0.15), (2265, 0.55, 0.11), (3197, 0.4, 0.08), (4385, 0.3, 0.06), (5823, 0.2, 0.04)):
        parts.append((mul(osc(n, sr, f, phase=R.random()), env(n, sr, expd(tau))), a))
    parts.append((mul(filt(noise(n), sr, 'hp', 3000), env(n, sr, expd(0.003))), 0.8))
    return norm(fade_tail(mix(n, *parts), sr, 0.05)), sr, None


def s_drum():
    sr = 12000
    n = secs(0.36, sr)
    body = mul(osc(n, sr, lambda t: 58 + 70 * math.exp(-t / 0.03)), env(n, sr, expd(0.15)))
    over = mul(osc(n, sr, lambda t: 1.5 * (58 + 70 * math.exp(-t / 0.03))), env(n, sr, expd(0.05)))
    tap = mul(filt(noise(n), sr, 'lp', 1500), env(n, sr, expd(0.006)))
    return norm(fade_tail(mix(n, (body, 1.0), (over, 0.35), (tap, 0.4)), sr, 0.06)), sr, None


def s_whoom():
    sr = 8000
    n = secs(0.55, sr)
    tone = mul(osc(n, sr, lambda t: 35 + 150 * math.exp(-t / 0.17)), env(n, sr, lambda t: min(1, t / 0.07) * math.exp(-t / 0.2)))
    rum = mul(filt(noise(n), sr, 'lp', 380), env(n, sr, lambda t: min(1, t / 0.05) * math.exp(-t / 0.18)))
    return norm(fade_tail(sat(mix(n, (tone, 1.0), (rum, 0.5)), 1.5), sr, 0.08)), sr, None


def s_glug():
    sr = 12000
    n = secs(0.3, sr)
    x = [0.0] * n
    for t0, f0 in ((0.0, 260), (0.065, 330), (0.13, 290), (0.2, 380)):
        s0 = int(t0 * sr)
        ph = 0.0
        for i in range(s0, n):
            t = (i - s0) / sr
            f = min(1300, f0 * math.exp(t / 0.03))
            ph += f / sr
            x[i] += math.sin(2 * math.pi * ph) * math.exp(-t / 0.022)
    return norm(fade_tail(x, sr, 0.03)), sr, None


def cycle(harm, n=32):
    """one period of n samples from harmonic amplitudes (1000 Hz at 32 kHz)"""
    x = [sum(a * math.sin(2 * math.pi * (k + 1) * i / n) for k, a in enumerate(harm)) for i in range(n)]
    return norm(x, 0.8), 32000, 0


SAMPLES = {
    'click': s_click, 'bell': s_bell, 'sparkle': s_sparkle, 'slash': s_slash,
    'swing': s_swing, 'hit': s_hit, 'crack': s_crack, 'shatter': s_shatter,
    'fire': s_fire, 'boom': s_boom, 'roar': s_roar, 'clang': s_clang,
    'drum': s_drum, 'whoom': s_whoom, 'glug': s_glug,
    'sine': lambda: cycle([1.0]),
    'pulse': lambda: cycle([math.sin(math.pi * k / 4) / k for k in range(1, 9)]),
    'saw': lambda: cycle([1.0 / k for k in range(1, 11)]),
    'soft': lambda: cycle([1.0 / (k * k) for k in range(1, 7)]),
    'brass': lambda: cycle([1.0, 0.9, 0.75, 0.68, 0.55, 0.42, 0.32, 0.24, 0.16, 0.1, 0.06]),
}
ORDER = list(SAMPLES)


# ---------------------------------------------------------------- BRR

def clamp16(v):
    return -32768 if v < -32768 else 32767 if v > 32767 else v


def to16(v):
    v &= 0xFFFF
    return v - 0x10000 if v & 0x8000 else v


def brr_decode1(nib, shift, flt, p1, p2):
    """one sample as the S-DSP decodes it (blargg's spc_dsp): p1, p2 the last
    two stored values; returns the stored value"""
    s = (nib << shift) >> 1
    q2 = p2 >> 1
    if flt >= 2:
        s += p1
        s -= q2
        if flt == 2:
            s += q2 >> 4
            s += (p1 * -3) >> 6
        else:
            s += (p1 * -13) >> 7
            s += (q2 * 3) >> 4
    elif flt == 1:
        s += p1 >> 1
        s += (-p1) >> 5
    s = clamp16(s)
    return to16(s * 2)


def brr_encode(x, loop=None):
    """x: values in -1..1 -> BRR bytes (16-sample blocks, the end flag on
    the last; loop: the loop's first sample, a multiple of 16)"""
    t = [int(round(v * 30000)) for v in x]
    t += [0] * ((-len(t)) % 16)
    out = bytearray()
    p1 = p2 = 0
    nb = len(t) // 16
    for b in range(nb):
        blk = t[b * 16:(b + 1) * 16]
        flts = [0] if (b == 0 or (loop is not None and b * 16 == loop)) else [0, 1, 2, 3]
        best = None
        for f in flts:
            for sh in range(0, 13):
                q1, q2, err, nibs = p1, p2, 0, []
                for v in blk:
                    base = brr_decode1(0, sh, f, q1, q2)
                    step = (1 << sh) >> 1 or 1
                    guess = int(round((v - base) / 2 / step))
                    bn, bv = 0, None
                    for n in (guess - 1, guess, guess + 1):
                        n = -8 if n < -8 else 7 if n > 7 else n
                        d = brr_decode1(n, sh, f, q1, q2)
                        if bv is None or abs(d - v) < abs(bv - v):
                            bn, bv = n, d
                    err += (bv - v) ** 2
                    if best is not None and err >= best[0]:
                        break
                    nibs.append(bn)
                    q2, q1 = q1, bv
                else:
                    if best is None or err < best[0]:
                        best = (err, f, sh, nibs, q1, q2)
        err, f, sh, nibs, p1, p2 = best
        hdr = (sh << 4) | (f << 2)
        if loop is not None:
            hdr |= 2
        if b == nb - 1:
            hdr |= 1
        out.append(hdr)
        for i in range(8):
            out.append(((nibs[2 * i] & 15) << 4) | (nibs[2 * i + 1] & 15))
    return bytes(out)


# ---------------------------------------------------------------- scripts

OP = {k: i for i, k in enumerate(['end', 'ins', 'vol', 'keyon', 'keyoff', 'wait', 'slide', 'vslide',
                                  'noise', 'noiseoff', 'adsr', 'gain', 'echo', 'echooff', 'loop', 'endloop',
                                  'jitter', 'pitch', 'retrig', 'nclk', 'fade', 'stop'])}
RATES = {}          # a sample's rate (pitch $1000 = 32 kHz)
LOOPED = set()
INSTR = {}          # name -> (instrument number, adsr1, adsr2)


def ms(t):
    return max(1, int(round(t / 1000.0 / TICK)))


def note(name):
    """'C5' -> Hz"""
    names = {'C': 0, 'D': 2, 'E': 4, 'F': 5, 'G': 7, 'A': 9, 'B': 11}
    k = names[name[0]]
    i = 1
    if name[1] == '#':
        k, i = k + 1, 2
    elif name[1] == 'b':
        k, i = k - 1, 2
    octave = int(name[i:])
    m = 12 * (octave + 1) + k
    return 440.0 * 2 ** ((m - 69) / 12.0)


class Track:
    def __init__(self, voice):
        self.voice, self.b, self.cur = voice, [], None

    def emit(self, op, *args):
        self.b.append(OP[op])
        for a in args:
            self.b.append(a & 0xFF)
        return self

    def ins(self, name):
        self.cur = name
        return self.emit('ins', INSTR[name][0])

    def adsr(self, a1, a2):
        return self.emit('adsr', a1, a2)

    def vol(self, l, r=None):
        """the volume (0-127) as written, times VSCALE: headroom in the
        DSP's sum of the voices (it clamps before the main volume)"""
        r = l if r is None else r
        return self.emit('vol', int(round(l * VSCALE)), int(round(r * VSCALE)))

    def pitch_of(self, ratio=1.0, hz=None):
        if hz is not None:      # a looped one-period instrument: 1000 Hz at $1000
            p = 4096.0 * hz / 1000.0
        else:
            p = 4096.0 * RATES[self.cur] / 32000.0 * ratio
        return max(1, min(0x3FFF, int(round(p))))

    def key(self, t, ratio=1.0, hz=None):
        p = self.pitch_of(ratio, hz)
        self.emit('keyon', p & 0xFF, p >> 8, min(t, 255))
        return self.wait(t - 255) if t > 255 else self

    def n(self, name, t):
        return self.key(t, hz=note(name))

    def setpitch(self, ratio=1.0, hz=None):
        p = self.pitch_of(ratio, hz)
        return self.emit('pitch', p & 0xFF, p >> 8)

    def wait(self, t):
        while t > 255:
            self.emit('wait', 255)
            t -= 255
        return self.emit('wait', t) if t > 0 else self

    def off(self, t=1):
        return self.emit('keyoff', t)

    def slide(self, d):
        return self.emit('slide', d & 0xFF, (d >> 8) & 0xFF)

    def vslide(self, d):
        return self.emit('vslide', d)

    def fade(self, f):
        return self.emit('fade', f)

    def noise(self, clk):
        return self.emit('noise', clk)

    def nclk(self, clk):
        return self.emit('nclk', clk)

    def echo(self):
        return self.emit('echo')

    def jitter(self, m):
        return self.emit('jitter', m)

    def retrig(self, t):
        return self.emit('retrig', t)

    def gain(self, g):
        return self.emit('gain', g)

    def end(self):
        return self.emit('end')

    def stop(self):
        return self.emit('stop')


SFX = []            # (name, [tracks])
VSCALE = 0.58


def sfx(name, *tracks):
    SFX.append((name, list(tracks)))


BOSS_PAN = (118, 84)     # the boss on the left
HERO_PAN = (84, 118)     # the heroes on the right


def define():
    T = Track
    # the menus (voice 7)
    sfx('cursor', T(7).ins('click').vol(46, 46).key(8, 1.0).stop())
    sfx('confirm', T(7).ins('click').vol(58, 58).key(5, 1.26).key(10, 1.68).stop())
    sfx('cancel', T(7).ins('click').vol(52, 52).key(5, 0.84).key(10, 0.6).stop())
    sfx('buzz', T(7).ins('pulse').vol(40, 40).jitter(0x30).n('A2', ms(130)).off(4).end())
    sfx('ready', T(7).ins('bell').adsr(0xFF, 0xE0 | 25).vol(44, 50).n('E6', ms(55)).n('B6', ms(320)).off(10).end())
    # the heroes' deeds (voices 0-2, 6)
    sfx('step', T(6).ins('swing').vol(34, 52).key(ms(170), 0.9).stop())
    sfx('slash',
        T(0).ins('slash').vol(*HERO_PAN[::-1]).key(ms(260)).stop(),
        T(1).ins('drum').vol(70, 60).wait(ms(55)).key(ms(300), 1.3).stop())
    sfx('fire',
        T(0).ins('fire').echo().vol(118, 100).key(ms(500)).stop(),
        T(1).ins('drum').vol(96, 86).key(ms(330), 0.68).stop(),
        T(5).ins('sine').adsr(0xFF, 0xE0).wait(ms(180)).noise(0x15).vol(56, 48).fade(255)
        .retrig(1).vslide(-3).wait(ms(420)).end())
    ice = T(0).ins('bell').echo().adsr(0xFF, 0xE0 | 27).vol(64, 52)
    for k, nm in enumerate(('E7', 'B6', 'G#6', 'D#7', 'A6', 'F#6', 'C#7', 'E6')):
        ice.n(nm, ms(28))
    ice.off(8).end()
    ice2 = T(1).ins('bell').echo().adsr(0xFF, 0xE0 | 27).vol(36, 44).wait(ms(14))
    for nm in ('B6', 'F#6', 'D#6', 'A#6', 'E6', 'C#6', 'G#6', 'B5'):
        ice2.n(nm, ms(28))
    ice2.off(8).end()
    sfx('ice', ice, ice2, T(2).ins('shatter').vol(112, 100).wait(ms(250)).key(ms(340)).stop())
    rumble = T(5).ins('sine').adsr(0xFF, 0xE0).noise(24).vol(86, 86).fade(255).retrig(ms(40)).vslide(-1)
    for clk in (22, 20, 19, 18, 17, 16):
        rumble.nclk(clk).wait(ms(70))
    rumble.wait(ms(420)).end()
    zap = T(1).ins('pulse').vol(40, 46).jitter(0xFF).key(ms(30), hz=1900).key(ms(25), hz=1400).key(ms(30), hz=2300).slide(-24).wait(ms(50)).off(2).end()
    sfx('thunder', T(0).ins('crack').vol(127, 120).key(ms(210)).stop(), rumble, zap)
    heal = T(0).ins('bell').echo().adsr(0xFF, 0xE0 | 23).vol(60, 66)
    for nm in ('C6', 'E6', 'G6', 'C7'):
        heal.n(nm, ms(65))
    heal.n('E7', ms(600)).off(10).end()
    pad = T(1).ins('soft').echo().adsr(0xFF, 0xE0).vol(52, 60).fade(0).vslide(5).n('C5', ms(260)).vslide(-4).wait(ms(330)).end()
    tw = T(6).ins('sparkle').echo().vol(34, 50).wait(ms(60))
    for r in (1.0, 1.26, 1.5, 2.0):
        tw.key(ms(70), r)
    tw.stop()
    sfx('heal', heal, pad, tw)
    sfx('potion',
        T(0).ins('glug').vol(90, 104).key(ms(300)).stop(),
        T(6).ins('sparkle').echo().vol(40, 56).wait(ms(280)).key(ms(80), 1.2).key(ms(120), 1.6).stop())
    sweep = T(0).ins('sine').echo().adsr(0xFF, 0xE0).vol(56, 64).fade(160).slide(18).key(ms(250), hz=600).vslide(-4).wait(ms(250)).end()
    tw2 = T(6).ins('sparkle').echo().vol(34, 50).wait(ms(120))
    for r in (1.0, 1.33, 1.78):
        tw2.key(ms(90), r)
    tw2.stop()
    sfx('tonic', sweep, tw2)
    chord = []
    for v, nm, g in ((0, 'C5', 50), (1, 'E5', 42), (2, 'G5', 42)):
        t = T(v).ins('soft' if v == 0 else 'saw').echo().adsr(0xFF, 0xE0).vol(g, g + 6).fade(0).vslide(4)
        t.slide(2).n(nm, ms(320)).vslide(-3).wait(ms(430)).end()
        chord.append(t)
    rise = T(6).ins('bell').echo().adsr(0xFF, 0xE0 | 22).vol(52, 60).wait(ms(80))
    for nm in ('C6', 'G6', 'C7', 'E7', 'G7'):
        rise.n(nm, ms(80))
    rise.wait(ms(400)).off(10).end()
    sfx('life', *chord, rise, T(5).ins('sine').noise(28).vol(20, 26).fade(0).retrig(1).vslide(3).wait(ms(400)).vslide(-3).wait(ms(420)).end())
    sfx('guard',
        T(0).ins('clang').vol(100, 112).key(ms(300)).stop(),
        T(1).ins('drum').vol(56, 64).key(ms(200), 1.3).stop())
    rev = T(6).ins('bell').echo().adsr(0xFF, 0xE0 | 23).vol(54, 60)
    for nm in ('G5', 'C6', 'E6', 'G6'):
        rev.n(nm, ms(45))
    rev.n('C7', ms(500)).off(10).end()
    sfx('revive', rev, T(0).ins('sparkle').echo().vol(40, 54).wait(ms(160)).key(ms(80), 1.0).key(ms(120), 1.5).stop())
    # the boss (voices 3-5)
    sfx('bosshit',
        T(3).ins('slash').vol(*BOSS_PAN).key(ms(340), 0.72).stop(),
        T(4).ins('hit').vol(108, 98).wait(ms(55)).key(ms(330), 0.9).stop())
    sfx('crush',
        T(3).ins('hit').vol(104, 98).key(ms(400), 0.7).stop(),
        T(4).ins('boom').vol(90, 82).wait(ms(25)).key(ms(550)).stop(),
        T(5).ins('sine').noise(17).vol(56, 52).fade(255).retrig(1).vslide(-4).wait(ms(330)).end())
    sfx('shockwave',
        T(3).ins('whoom').vol(104, 104).key(ms(560)).stop(),
        T(4).ins('boom').vol(78, 84).wait(ms(30)).key(ms(560), 0.6).stop(),
        T(5).ins('sine').noise(16).vol(68, 68).fade(255).retrig(1).vslide(-2).wait(ms(640)).end())
    charge = T(3).ins('saw').echo().adsr(0xFF, 0xE0).vol(60, 48).fade(40).vslide(2).jitter(0x0F).slide(8).n('A2', ms(800)).vslide(-8).wait(ms(160)).end()
    whine = T(2).ins('pulse').adsr(0xFF, 0xE0).vol(30, 24).fade(40).vslide(2).slide(12).key(ms(800), hz=note('E3')).vslide(-8).wait(ms(160)).end()
    sizz = T(5).ins('sine').noise(10).vol(40, 36).fade(30).retrig(1).vslide(2)
    for clk in range(10, 27, 2):
        sizz.nclk(clk).wait(ms(90))
    sizz.vslide(-10).wait(ms(150)).end()
    sfx('charge', charge, whine, sizz)
    sfx('cataclysm',
        T(5).ins('sine').noise(20).vol(72, 72).fade(10).retrig(1).vslide(4).wait(ms(300)).nclk(15).fade(255).vslide(-1).wait(ms(1250)).end(),
        T(4).ins('boom').vol(100, 100).wait(ms(300)).key(ms(560), 0.55).stop(),
        T(3).ins('roar').vol(90, 80).wait(ms(320)).key(ms(700), 0.7).stop(),
        T(2).ins('drum').vol(96, 96).wait(ms(300)).key(ms(360), 0.5).stop())
    sfx('roar',
        T(3).ins('roar').vol(127, 112).key(ms(700)).stop(),
        T(5).ins('sine').noise(21).vol(36, 30).fade(0).retrig(1).vslide(6).wait(ms(200)).vslide(-4).wait(ms(330)).end())
    sfx('ko',
        T(3).ins('soft').adsr(0xFF, 0xE0).vol(70, 84).slide(-6).key(ms(300), hz=400).vslide(-6).wait(ms(200)).end(),
        T(4).ins('drum').vol(84, 96).wait(ms(150)).key(ms(330), 0.9).stop())
    sfx('boomA', T(3).ins('boom').vol(127, 110).key(ms(560), 1.0).stop())
    sfx('boomB', T(4).ins('boom').vol(110, 127).key(ms(560), 0.8).stop())
    dis = T(0).ins('bell').echo().adsr(0xFF, 0xE0 | 24).vol(56, 56)
    for k, nm in enumerate(('C7', 'B6', 'G6', 'E6', 'D6', 'C6', 'B5', 'G5', 'E5', 'D5', 'C5')):
        dis.n(nm, ms(70))
        if k == 5:
            dis.vol(40, 40)
    dis.off(10).end()
    sfx('dissolve', dis,
        T(1).ins('soft').echo().adsr(0xFF, 0xE0).vol(48, 48).fade(255).vslide(-1).n('C4', ms(1100)).end(),
        T(5).ins('sine').noise(28).vol(24, 24).fade(0).retrig(1).vslide(4).wait(ms(300)).vslide(-2).wait(ms(700)).end())
    define_fanfare()
    # the mechanics: a status, a scope, a shield, its breaking, a stagger, a purchase
    sfx('hex',
        T(4).ins('saw').echo().adsr(0xFF, 0xE0).vol(52, 44).jitter(0x18).slide(-10).n('E5', ms(280)).vslide(-12).wait(ms(110)).end(),
        T(3).ins('pulse').adsr(0xFF, 0xE0).vol(30, 26).slide(-10).n('A#4', ms(280)).vslide(-12).wait(ms(110)).end())
    scan = T(6).ins('sine').echo().adsr(0xFF, 0xE0).vol(44, 56).slide(14).jitter(0x06).key(ms(320), hz=700)
    scan.ins('sparkle').key(ms(90), 1.0).key(ms(160), 1.5).stop()
    sfx('scan', scan)
    sfx('coin', T(7).ins('bell').adsr(0xFF, 0xE0 | 24).vol(50, 54).n('B5', ms(60)).n('E6', ms(300)).off(6).end(),
        T(6).ins('sparkle').vol(30, 40).wait(ms(60)).key(ms(120), 1.6).stop())
    bar = T(3).ins('bell').echo().adsr(0xFF, 0xE0 | 21).vol(50, 44)
    for nm in ('C5', 'G5', 'C6', 'E6'):
        bar.n(nm, ms(50))
    bar.wait(ms(300)).off(10).end()
    sfx('barrier', bar, T(4).ins('soft').echo().adsr(0xFF, 0xE0).vol(40, 36).fade(0).vslide(8).n('C4', ms(160)).vslide(-6).wait(ms(260)).end())
    sfx('break', T(3).ins('shatter').vol(110, 100).key(ms(340), 0.85).stop(),
        T(4).ins('boom').vol(80, 74).wait(ms(30)).key(ms(400), 1.2).stop())
    sfx('stagger', T(3).ins('hit').vol(100, 90).key(ms(330), 0.55).stop(),
        T(4).ins('soft').adsr(0xFF, 0xE0).vol(60, 54).jitter(0x20).slide(-12).key(ms(350), hz=300).vslide(-10).wait(ms(120)).end())
    sfx('chest',
        T(2).ins('drum').vol(90, 90).key(ms(340), 1.4).stop(),
        T(6).ins('sparkle').echo().vol(44, 56).wait(ms(60)).key(ms(80), 1.0).key(ms(160), 1.5).stop())
    sfx('twinkle', T(6).ins('sparkle').echo().vol(26, 34).key(ms(160), 1.7).stop())


def define_fanfare():
    """the victory: an original jingle in C, two bars at 168 bpm"""
    T = Track
    q = ms(60000 / 168)             # a quarter
    e = q // 2
    lead = T(0).ins('brass').echo().adsr(0xFC, 0xC0 | 14).vol(74, 70)
    for nm, d in (('G4', e), ('C5', e), ('E5', e), ('G5', e), ('A5', q), ('G5', e), ('E5', e),
                  ('F5', e), ('A5', e), ('G5', e), ('E5', e)):
        lead.n(nm, d - 2).off(2)
    lead.adsr(0xFC, 0xE0 | 20).n('C6', 2 * q + e).off(16).end()
    harm = T(1).ins('brass').echo().adsr(0xFC, 0xC0 | 14).vol(44, 50)
    for nm, d in (('E4', e), ('G4', e), ('C5', e), ('E5', e), ('F5', q), ('E5', e), ('C5', e),
                  ('D5', e), ('F5', e), ('D5', e), ('B4', e)):
        harm.n(nm, d - 2).off(2)
    harm.adsr(0xFC, 0xE0 | 20).n('E5', 2 * q + e).off(16).end()
    third = T(4).ins('brass').echo().adsr(0xFC, 0xE0 | 20).vol(34, 40).wait(8 * e).n('G4', 2 * q + e).off(16).end()
    bass = T(2).ins('soft').adsr(0xFE, 0xE0 | 16).vol(84, 84)
    for nm, d in (('C3', 2 * q), ('F2', q), ('C3', q), ('D3', q), ('G2', q)):
        bass.n(nm, d - 3).off(3)
    bass.n('C3', 2 * q + e).off(12).end()
    drum = T(3).ins('drum').vol(96, 96)
    for r, d in ((1.0, 2 * q), (0.85, q), (1.0, q), (0.9, q), (0.75, q), (1.0, e), (1.0, e)):
        drum.key(d, r)
    drum.key(ms(500), 1.0).stop()
    spark = T(6).ins('sparkle').echo().vol(30, 44).wait(8 * e + e)
    for r in (1.0, 1.26, 1.5, 2.0):
        spark.key(ms(70), r)
    spark.stop()
    sfx('fanfare', lead, harm, third, bass, drum, spark)


# ---------------------------------------------------------------- build

INSTR_ADSR = {'bell': (0xFF, 0xE0 | 22)}


def build():
    data = {}
    for name in ORDER:
        x, sr, loop = SAMPLES[name]()
        RATES[name] = sr
        if loop is not None:
            LOOPED.add(name)
        data[name] = brr_encode(x, loop)
        if loop is not None:
            data[name] = (data[name], loop // 16 * 9)
        else:
            data[name] = (data[name], None)
    for i, name in enumerate(ORDER):
        a1, a2 = INSTR_ADSR.get(name, (0xFF, 0xE0))
        INSTR[name] = (i, a1, a2)
    define()
    # the driver with its tables, assembled twice: the sample directory on
    # the page after the code
    names = [n for n, _ in SFX]

    def source(dirpage):
        src = open(os.path.join(HERE, 'sound_driver.s')).read()
        lines = ['', 'MVOL = $7F', 'ECHOFB = $40', 'DIRPAGE = $%02X' % dirpage, 'NSFX = %d' % (len(SFX) + 1),
                 'instab:']
        for name in ORDER:
            i, a1, a2 = INSTR[name]
            lines.append('        .db %d, $%02X, $%02X' % (i, a1, a2))
        lines.append('sfxtab: .dw 0' + ''.join(', sfx_%s' % n for n in names))
        for name, tracks in SFX:
            lines.append('sfx_%s: .db %d' % (name, len(tracks)) + ''.join(', %d, <scr_%s_%d, >scr_%s_%d' % (t.voice, name, k, name, k) for k, t in enumerate(tracks)))
            for k, t in enumerate(tracks):
                lines.append('scr_%s_%d: .db ' % (name, k) + ', '.join(str(v) for v in t.b + [0]))
        lines.append('codeend:')
        return src + '\n'.join(lines) + '\n'
    code, syms = assemble(source(0x10), 0x200)
    dirpage = (0x200 + len(code) + 255) // 256
    code, syms = assemble(source(dirpage), 0x200)
    assert (0x200 + len(code) + 255) // 256 == dirpage
    aram = bytearray(0x10000)
    aram[0x200:0x200 + len(code)] = code
    d = dirpage * 256
    at = d + 4 * len(ORDER)
    for i, name in enumerate(ORDER):
        b, loopoff = data[name]
        aram[at:at + len(b)] = b
        start = at
        lp = at + (loopoff if loopoff is not None else 0)
        struct.pack_into('<HH', aram, d + 4 * i, start, lp)
        at += len(b)
    end = at
    if end > 0xD800:
        raise SystemExit('the sounds reach $%04X (the echo buffer is at $D800)' % end)
    stub, _ = assemble('''
        .org $0200
        mov $F2,#$6C
        mov $F3,#$E0
        mov $F2,#$5C
        mov $F3,#$FF
        mov $F2,#$2C
        mov $F3,#0
        mov $F2,#$3C
        mov $F3,#0
        mov $F2,#$4D
        mov $F3,#0
        mov $F2,#$7D
        mov $F3,#0
        mov $F1,#$B0
        jmp !$FFC0
''', 0x200)
    img = bytes(aram[0x200:end])
    head = bytearray(32)
    head[0:4] = b'NPA1'
    struct.pack_into('<HHHH', head, 4, 32, 0x200, len(stub), 0x200)
    struct.pack_into('<HHHH', head, 12, 32 + len(stub), 0x200, len(img), syms['init'])
    part = bytes(head) + stub + img
    return part, aram, names, syms, end, len(code)


def main():
    part, aram, names, syms, end, ncode = build()
    out = os.path.join(HERE, 'art')
    os.makedirs(out, exist_ok=True)
    with open(os.path.join(out, 'sound.bin'), 'wb') as f:
        f.write(part)
    with open(os.path.join(out, 'sfx.inc'), 'w') as f:
        f.write('; the sound effects (battle_sound.py)\n')
        for i, n in enumerate(names):
            f.write('SFX_%s = %d\n' % (n.upper(), i + 1))
    print('sound.bin %d bytes (driver %d, ARAM to $%04X), %d effects' % (len(part), ncode, end, len(names)))
    if len(part) > 0xFFE0:
        raise SystemExit('too big for the double buffer (%d bytes)' % len(part))
    if len(sys.argv) > 1:
        with open(sys.argv[1], 'wb') as f:
            f.write(aram)
        print('ARAM image %s, entry $%04X' % (sys.argv[1], syms['init']))


if __name__ == '__main__':
    main()
