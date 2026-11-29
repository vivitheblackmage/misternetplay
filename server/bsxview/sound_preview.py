#!/usr/bin/env python3
"""sound_preview.py: the boss fight's sound effects as WAV files, played by
a model of sound_driver.s and the S-DSP (BRR, pitch, ADSR/GAIN, noise, the
volumes, the echo with its FIR): to listen to them and to see their peaks
without a SNES. Close to the hardware, not exact (cubic interpolation
instead of the DSP's gaussian table, envelope steps on a shared counter).

    python3 sound_preview.py OUTDIR [effect ...]
"""
import math
import os
import struct
import sys
import wave

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import battle_sound as bs  # noqa: E402

PERIOD = [0, 2048, 1536, 1280, 1024, 768, 640, 512, 384, 320, 256, 192, 160, 128, 96, 80,
          64, 48, 40, 32, 24, 20, 16, 12, 10, 8, 6, 5, 4, 3, 2, 1]
NOISE_PERIOD = PERIOD
ATTACK, DECAY, SUSTAIN, RELEASE = range(4)


def s8(v):
    return v - 256 if v & 0x80 else v


class Voice:
    def __init__(self):
        self.reg = [0] * 16
        self.env, self.mode, self.on = 0, RELEASE, False
        self.buf, self.pos, self.addr, self.hdr = [0, 0, 0, 0], 0, 0, 0
        self.p1 = self.p2 = 0
        self.block, self.bi, self.end = [], 16, False


class DSP:
    def __init__(self, aram, regs):
        self.ram = aram
        self.r = regs
        self.v = [Voice() for _ in range(8)]
        self.noise = 0x4000
        self.counter = 0
        self.echo_pos = 0
        self.hist = [[0] * 8, [0] * 8]
        self.hp = 0

    def kon(self, mask):
        for i in range(8):
            if mask >> i & 1:
                v = self.v[i]
                d = self.r[0x5D] * 256 + v.reg[4] * 4
                v.addr = self.ram[d] | self.ram[d + 1] << 8
                v.loop = self.ram[d + 2] | self.ram[d + 3] << 8
                v.env, v.mode, v.on, v.end = 0, ATTACK, True, False
                v.pos, v.p1, v.p2, v.bi, v.block = 0, 0, 0, 16, []
                v.buf = [0, 0, 0, 0]

    def kof(self, mask):
        for i in range(8):
            if mask >> i & 1:
                self.v[i].mode = RELEASE

    def decode(self, v):
        """the next 16 samples of voice v's BRR"""
        if v.end:
            if v.hdr & 2:
                v.addr, v.end = v.loop, False
            else:
                v.on, v.env = False, 0
                v.block = [0] * 16
                return
        hdr = self.ram[v.addr]
        v.hdr = hdr
        sh, f = hdr >> 4, (hdr >> 2) & 3
        out = []
        for i in range(8):
            b = self.ram[(v.addr + 1 + i) & 0xFFFF]
            for nib in (b >> 4, b & 15):
                n = nib - 16 if nib & 8 else nib
                if sh <= 12:
                    s = bs.brr_decode1(n, sh, f, v.p1, v.p2)
                else:
                    s = bs.brr_decode1(-8 if n < 0 else 0, 12, f, v.p1, v.p2)
                v.p2, v.p1 = v.p1, s
                out.append(s)
        v.addr = (v.addr + 9) & 0xFFFF
        if hdr & 1:
            v.end = True
        v.block, v.bi = out, 0

    def envelope(self, v):
        a1, a2, gain = v.reg[5], v.reg[6], v.reg[7]
        if v.mode == RELEASE:
            v.env = max(0, v.env - 8)
            return
        if a1 & 0x80:
            if v.mode >= DECAY:
                rate = a2 & 0x1F if v.mode == SUSTAIN else ((a1 >> 3) & 0x0E) + 0x10
                if rate and self.counter % PERIOD[rate] == 0:
                    v.env -= 1
                    v.env -= v.env >> 8
            else:
                rate = (a1 & 0x0F) * 2 + 1
                if self.counter % PERIOD[rate] == 0:
                    v.env += 0x400 if rate == 31 else 0x20
            if v.mode == DECAY and (v.env >> 8) == (a2 >> 5):
                v.mode = SUSTAIN
        else:
            if gain & 0x80 == 0:
                v.env = (gain & 0x7F) * 16
            else:
                rate, m = gain & 0x1F, (gain >> 5) & 3
                if rate and self.counter % PERIOD[rate] == 0:
                    if m == 0:
                        v.env -= 0x20
                    elif m == 1:
                        v.env -= 1
                        v.env -= v.env >> 8
                    elif m == 2:
                        v.env += 0x20
                    else:
                        v.env += 0x20 if v.env < 0x600 else 0x08
        if v.env < 0:
            v.env = 0
        if v.env > 0x7FF:
            v.env = 0x7FF
            if v.mode == ATTACK:
                v.mode = DECAY

    def sample(self):
        r = self.r
        self.counter += 1
        flg = r[0x6C]
        nrate = flg & 0x1F
        if nrate and self.counter % NOISE_PERIOD[nrate] == 0:
            fb = (self.noise << 13) ^ (self.noise << 14)
            self.noise = (fb & 0x4000) ^ (self.noise >> 1)
        nout = (self.noise << 1) & 0xFFFF
        nout = nout - 0x10000 if nout & 0x8000 else nout
        ml = mr = el = er = 0
        non, eon = r[0x3D], r[0x4D]
        for i, v in enumerate(self.v):
            if not v.on and v.env == 0:
                continue
            pitch = v.reg[2] | (v.reg[3] & 0x3F) << 8
            v.pos += pitch
            while v.pos >= 0x1000:
                v.pos -= 0x1000
                if v.bi >= 16:
                    self.decode(v)
                v.buf = v.buf[1:] + [v.block[v.bi] if v.bi < len(v.block) else 0]
                v.bi += 1
            if non >> i & 1:
                s = nout
            else:
                t = v.pos / 4096.0
                y0, y1, y2, y3 = v.buf
                s = y1 + 0.5 * t * (y2 - y0 + t * (2 * y0 - 5 * y1 + 4 * y2 - y3 + t * (3 * (y1 - y2) + y3 - y0)))
                s = max(-32768, min(32767, int(s)))
            self.envelope(v)
            o = (s * v.env) >> 11
            vl, vr = (o * s8(v.reg[0])) >> 7, (o * s8(v.reg[1])) >> 7
            ml = max(-32768, min(32767, ml + vl))
            mr = max(-32768, min(32767, mr + vr))
            if eon >> i & 1:
                el = max(-32768, min(32767, el + vl))
                er = max(-32768, min(32767, er + vr))
        # echo
        size = r[0x7D] * 512 or 1
        ebase = r[0x6D] * 256
        a = (ebase + self.echo_pos * 4) & 0xFFFF
        old = []
        for c in range(2):
            v = self.ram[(a + 2 * c) & 0xFFFF] | self.ram[(a + 2 * c + 1) & 0xFFFF] << 8
            v = v - 0x10000 if v & 0x8000 else v
            old.append(v >> 1)
        fir = [s8(r[0x0F + 16 * k]) for k in range(8)]
        out = []
        for c in range(2):
            h = self.hist[c]
            h.pop(0)
            h.append(old[c])
            acc = 0
            for k in range(8):
                acc += (h[k] * fir[k]) >> 6
            out.append(max(-32768, min(32767, acc)))
        if not flg & 0x20:
            efb = s8(r[0x0D])
            for c, src in enumerate((el, er)):
                v = max(-32768, min(32767, src + ((out[c] * efb) >> 7))) & ~1
                self.ram[(a + 2 * c) & 0xFFFF] = v & 0xFF
                self.ram[(a + 2 * c + 1) & 0xFFFF] = (v >> 8) & 0xFF
        self.echo_pos = (self.echo_pos + 1) % size
        mvl, mvr, evl, evr = s8(r[0x0C]), s8(r[0x1C]), s8(r[0x2C]), s8(r[0x3C])
        L = ((ml * mvl) >> 7) + ((out[0] * evl) >> 7)
        Rr = ((mr * mvr) >> 7) + ((out[1] * evr) >> 7)
        if flg & 0x40:
            L = Rr = 0
        return max(-32768, min(32767, L)), max(-32768, min(32767, Rr))


class Driver:
    """sound_driver.s's scripts (the same bytecode) driving the DSP"""

    def __init__(self, aram, syms, dsp):
        self.ram, self.s, self.d = aram, syms, dsp
        self.t = [None] * 8
        self.kon = self.kof = 0
        self.non = self.eon = 0

    def word(self, a):
        return self.ram[a] | self.ram[a + 1] << 8

    def start(self, n):
        h = self.word(self.s['sfxtab'] + 2 * n)
        cnt = self.ram[h]
        for k in range(cnt):
            v = self.ram[h + 1 + 3 * k]
            ptr = self.word(h + 2 + 3 * k)
            self.t[v] = dict(ptr=ptr, wait=0, sl=0, vsl=0, jit=0, lc=0, lp=0, vl=64, vr=64, fade=255, pit=0)
            self.kof |= 1 << v
            self.non &= ~(1 << v)
            self.eon &= ~(1 << v)
        self.d.r[0x3D], self.d.r[0x4D] = self.non, self.eon

    def tick(self):
        for v in range(8):
            t = self.t[v]
            if t is None:
                continue
            if t['wait']:
                t['wait'] -= 1
            else:
                self.run(v, t)
                if self.t[v] is None:
                    continue
            self.modulate(v, t)
        self.d.kof(self.kof)
        if self.kon:
            self.d.kon(self.kon)
        self.kon = self.kof = 0

    def run(self, v, t):
        ram, p = self.ram, t['ptr']
        vr = self.d.v[v].reg
        while True:
            op = ram[p]
            p += 1
            if op == 0 or op >= 22:
                self.t[v] = None
                self.kof |= 1 << v
                return
            if op == 21:
                self.t[v] = None
                return
            if op == 1:
                n = ram[p]
                p += 1
                ins = self.s['instab'] + 3 * n
                vr[4], vr[5], vr[6] = ram[ins], ram[ins + 1], ram[ins + 2]
            elif op == 2:
                t['vl'], t['vr'] = ram[p], ram[p + 1]
                p += 2
            elif op in (3, 18):
                if op == 3:
                    t['pit'] = ram[p] | ram[p + 1] << 8
                    p += 2
                self.kon |= 1 << v
                t['wait'] = ram[p] - 1
                p += 1
                t['ptr'] = p
                return
            elif op in (4, 5):
                if op == 4:
                    self.kof |= 1 << v
                t['wait'] = ram[p] - 1
                p += 1
                t['ptr'] = p
                return
            elif op == 6:
                d = ram[p] | ram[p + 1] << 8
                t['sl'] = d - 0x10000 if d & 0x8000 else d
                p += 2
            elif op == 7:
                t['vsl'] = s8(ram[p])
                p += 1
            elif op in (8, 19):
                if op == 8:
                    self.non |= 1 << v
                    self.d.r[0x3D] = self.non
                self.d.r[0x6C] = ram[p] & 0x1F
                p += 1
            elif op == 9:
                self.non &= ~(1 << v)
                self.d.r[0x3D] = self.non
            elif op == 10:
                vr[5], vr[6] = ram[p], ram[p + 1]
                p += 2
            elif op == 11:
                vr[5], vr[7] = 0, ram[p]
                p += 1
            elif op == 12:
                self.eon |= 1 << v
                self.d.r[0x4D] = self.eon
            elif op == 13:
                self.eon &= ~(1 << v)
                self.d.r[0x4D] = self.eon
            elif op == 14:
                t['lc'], t['lp'] = ram[p], p + 1
                p += 1
            elif op == 15:
                if t['lc']:
                    t['lc'] -= 1
                    if t['lc']:
                        p = t['lp']
            elif op == 16:
                t['jit'] = ram[p]
                p += 1
            elif op == 17:
                t['pit'] = ram[p] | ram[p + 1] << 8
                p += 2
            elif op == 20:
                t['fade'] = ram[p]
                p += 1

    def modulate(self, v, t):
        t['pit'] = max(0, min(0x3FFF, t['pit'] + t['sl']))
        p = t['pit']
        if t['jit']:
            p += (int.from_bytes(os.urandom(1), 'little') & t['jit'])
        vr = self.d.v[v].reg
        vr[2], vr[3] = p & 0xFF, (p >> 8) & 0x3F
        if t['vsl']:
            t['fade'] = max(0, min(255, t['fade'] + t['vsl']))
        vr[0], vr[1] = (t['vl'] * t['fade']) >> 8, (t['vr'] * t['fade']) >> 8


def render(n, secs, part):
    _, aram0, names, syms, end, _ = part
    aram = bytearray(aram0)
    regs = [0] * 128
    for i in range(0, 200, 2):
        a = syms['dsptab'] + i
        if aram[a] == 0xFF:
            break
        regs[aram[a]] = aram[a + 1]
    regs[0x6C] = 0x00
    regs[0x2C] = regs[0x3C] = 0x22
    dsp = DSP(aram, regs)
    drv = Driver(aram, syms, dsp)
    drv.start(n)
    out = []
    peak = 0
    for i in range(int(secs * 32000)):
        if i % 160 == 0:
            drv.tick()
        l, r = dsp.sample()
        out.append((l, r))
        peak = max(peak, abs(l), abs(r))
    return out, peak


def main():
    outdir = sys.argv[1]
    os.makedirs(outdir, exist_ok=True)
    part = bs.build()
    names = part[2]
    want = sys.argv[2:] or names
    for name in want:
        n = names.index(name) + 1
        secs = 3.6 if name == 'fanfare' else 2.2 if name in ('cataclysm', 'dissolve', 'life', 'thunder') else 1.4
        out, peak = render(n, secs, part)
        with wave.open(os.path.join(outdir, 'sfx_%02d_%s.wav' % (n, name)), 'wb') as w:
            w.setnchannels(2)
            w.setsampwidth(2)
            w.setframerate(32000)
            w.writeframes(b''.join(struct.pack('<hh', l, r) for l, r in out))
        print('%-10s peak %5d (%.1f dB)%s' % (name, peak, 20 * math.log10(max(1, peak) / 32768), '  CLIPS' if peak >= 32767 else ''))


if __name__ == '__main__':
    main()
