#!/usr/bin/env python3
"""spc_asm.py: a small SPC700 assembler for the boss fight's sound driver
(battle_sound.py): two passes, labels (`name:`; `@name` local to the last
label), `name = expr`, `.org`, `.db`, `.dw`, expressions with $hex, %bin,
'c', + - * / & | ^ << >>, <lo, >hi.

Operands: #imm, a x y ya sp psw c, (x) (x)+ (y), [dp+x], [dp]+y, dp, dp+x,
dp+y, !abs (absolute; a value that is known in the first pass and below $100
is direct page, anything else absolute), !abs+x, !abs+y, dp.bit.

    assemble(source, org=0x200) -> (bytes, symbols)
"""
import re

BASE = {'or': 0x00, 'and': 0x20, 'eor': 0x40, 'cmp': 0x60, 'adc': 0x80, 'sbc': 0xA0}
BRANCH = {'bra': 0x2F, 'beq': 0xF0, 'bne': 0xD0, 'bcs': 0xB0, 'bcc': 0x90,
          'bvs': 0x70, 'bvc': 0x50, 'bmi': 0x30, 'bpl': 0x10}
IMPLIED = {'clrc': 0x60, 'setc': 0x80, 'notc': 0xED, 'clrv': 0xE0, 'clrp': 0x20,
           'setp': 0x40, 'ei': 0xA0, 'di': 0xC0, 'nop': 0x00, 'sleep': 0xEF,
           'stop': 0xFF, 'ret': 0x6F, 'reti': 0x7F}
# (mnemonic, pattern) -> opcode; operand bytes follow the pattern's order
# (dp,# and dp,dp below swap theirs)
OPS = {
    ('mov', 'a,#'): 0xE8, ('mov', 'a,(x)'): 0xE6, ('mov', 'a,(x)+'): 0xBF,
    ('mov', 'a,dp'): 0xE4, ('mov', 'a,dp+x'): 0xF4, ('mov', 'a,abs'): 0xE5,
    ('mov', 'a,abs+x'): 0xF5, ('mov', 'a,abs+y'): 0xF6, ('mov', 'a,[dp+x]'): 0xE7,
    ('mov', 'a,[dp]+y'): 0xF7,
    ('mov', 'x,#'): 0xCD, ('mov', 'x,dp'): 0xF8, ('mov', 'x,dp+y'): 0xF9, ('mov', 'x,abs'): 0xE9,
    ('mov', 'y,#'): 0x8D, ('mov', 'y,dp'): 0xEB, ('mov', 'y,dp+x'): 0xFB, ('mov', 'y,abs'): 0xEC,
    ('mov', '(x),a'): 0xC6, ('mov', '(x)+,a'): 0xAF, ('mov', 'dp,a'): 0xC4,
    ('mov', 'dp+x,a'): 0xD4, ('mov', 'abs,a'): 0xC5, ('mov', 'abs+x,a'): 0xD5,
    ('mov', 'abs+y,a'): 0xD6, ('mov', '[dp+x],a'): 0xC7, ('mov', '[dp]+y,a'): 0xD7,
    ('mov', 'dp,x'): 0xD8, ('mov', 'dp+y,x'): 0xD9, ('mov', 'abs,x'): 0xC9,
    ('mov', 'dp,y'): 0xCB, ('mov', 'dp+x,y'): 0xDB, ('mov', 'abs,y'): 0xCC,
    ('mov', 'a,x'): 0x7D, ('mov', 'a,y'): 0xDD, ('mov', 'x,a'): 0x5D, ('mov', 'y,a'): 0xFD,
    ('mov', 'x,sp'): 0x9D, ('mov', 'sp,x'): 0xBD,
    ('mov', 'dp,dp'): 0xFA, ('mov', 'dp,#'): 0x8F,
    ('movw', 'ya,dp'): 0xBA, ('movw', 'dp,ya'): 0xDA,
    ('cmp', 'x,#'): 0xC8, ('cmp', 'x,dp'): 0x3E, ('cmp', 'x,abs'): 0x1E,
    ('cmp', 'y,#'): 0xAD, ('cmp', 'y,dp'): 0x7E, ('cmp', 'y,abs'): 0x5E,
    ('inc', 'a'): 0xBC, ('dec', 'a'): 0x9C, ('inc', 'x'): 0x3D, ('dec', 'x'): 0x1D,
    ('inc', 'y'): 0xFC, ('dec', 'y'): 0xDC, ('inc', 'dp'): 0xAB, ('dec', 'dp'): 0x8B,
    ('inc', 'dp+x'): 0xBB, ('dec', 'dp+x'): 0x9B, ('inc', 'abs'): 0xAC, ('dec', 'abs'): 0x8C,
    ('addw', 'ya,dp'): 0x7A, ('subw', 'ya,dp'): 0x9A, ('cmpw', 'ya,dp'): 0x5A,
    ('incw', 'dp'): 0x3A, ('decw', 'dp'): 0x1A,
    ('mul', 'ya'): 0xCF, ('div', 'ya,x'): 0x9E, ('xcn', 'a'): 0x9F, ('daa', 'a'): 0xDF, ('das', 'a'): 0xBE,
    ('cbne', 'dp,rel'): 0x2E, ('cbne', 'dp+x,rel'): 0xDE, ('dbnz', 'dp,rel'): 0x6E, ('dbnz', 'y,rel'): 0xFE,
    ('jmp', 'abs'): 0x5F, ('jmp', '[abs+x]'): 0x1F, ('call', 'abs'): 0x3F,
    ('push', 'a'): 0x2D, ('push', 'x'): 0x4D, ('push', 'y'): 0x6D, ('push', 'psw'): 0x0D,
    ('pop', 'a'): 0xAE, ('pop', 'x'): 0xCE, ('pop', 'y'): 0xEE, ('pop', 'psw'): 0x8E,
    ('tset1', 'abs'): 0x0E, ('tclr1', 'abs'): 0x4E,
}
for m, base in BASE.items():
    for pat, off in (('a,dp', 4), ('a,abs', 5), ('a,(x)', 6), ('a,[dp+x]', 7), ('a,#', 8),
                     ('dp,dp', 9), ('a,dp+x', 0x14), ('a,abs+x', 0x15), ('a,abs+y', 0x16),
                     ('a,[dp]+y', 0x17), ('dp,#', 0x18), ('(x),(y)', 0x19)):
        OPS[(m, pat)] = base + off
for m, codes in (('asl', (0x1C, 0x0B, 0x1B, 0x0C)), ('lsr', (0x5C, 0x4B, 0x5B, 0x4C)),
                 ('rol', (0x3C, 0x2B, 0x3B, 0x2C)), ('ror', (0x7C, 0x6B, 0x7B, 0x6C))):
    for pat, c in zip(('a', 'dp', 'dp+x', 'abs'), codes):
        OPS[(m, pat)] = c
REGS = {'a', 'x', 'y', 'ya', 'sp', 'psw', 'c', '(x)', '(x)+', '(y)'}


class AsmError(Exception):
    pass


def split_operands(s):
    out, depth, cur = [], 0, ''
    for ch in s:
        if ch in '([':
            depth += 1
        elif ch in ')]':
            depth -= 1
        if ch == ',' and depth == 0:
            out.append(cur.strip())
            cur = ''
        else:
            cur += ch
    if cur.strip():
        out.append(cur.strip())
    return out


def assemble(src, org=0x200):
    lines = src.split('\n')
    syms = {}
    for rnd in range(2):
        pc, out, glob = org, bytearray(), ''

        def ev(expr, need=True):
            e = expr.strip()
            e = re.sub(r"'(.)'", lambda m: str(ord(m.group(1))), e)
            e = re.sub(r'\$([0-9a-fA-F]+)', lambda m: str(int(m.group(1), 16)), e)
            e = re.sub(r'%([01]+)', lambda m: str(int(m.group(1), 2)), e)
            e = re.sub(r'@(\w+)', lambda m: '_L_' + glob + '_' + m.group(1), e)
            e = re.sub(r'(^|[^<>])<\s*(\w+|\([^)]*\))', r'\1(\2 & 255)', e)
            e = re.sub(r'(^|[^<>])>\s*(\w+|\([^)]*\))', r'\1((\2 >> 8) & 255)', e)
            names = {k.replace('@', '_L_'): v for k, v in syms.items()}
            try:
                return int(eval(e, {'__builtins__': {}}, names))
            except NameError:
                if rnd == 0 and not need:
                    return None
                if rnd == 0:
                    return 0
                raise AsmError('unknown symbol in %r' % expr)

        for no, raw in enumerate(lines, 1):
            line = raw.split(';')[0].rstrip()
            if not line.strip():
                continue
            try:
                m = re.match(r'^\s*([@A-Za-z_]\w*)\s*:(.*)$', line)
                if m:
                    name = m.group(1)
                    if name.startswith('@'):
                        name = '_L_' + glob + '_' + name[1:]
                    else:
                        glob = name
                    syms[name] = pc
                    line = m.group(2)
                    if not line.strip():
                        continue
                m = re.match(r'^\s*([A-Za-z_]\w*)\s*=\s*(.+)$', line)
                if m:
                    syms[m.group(1)] = ev(m.group(2))
                    continue
                parts = line.strip().split(None, 1)
                op = parts[0].lower()
                arg = parts[1] if len(parts) > 1 else ''
                if op == '.org':
                    pc = ev(arg)
                    continue
                if op in ('.db', '.byte'):
                    for a in split_operands(arg):
                        if a.startswith('"'):
                            for ch in a.strip('"'):
                                out.append(ord(ch))
                                pc += 1
                        else:
                            out.append(ev(a) & 0xFF)
                            pc += 1
                    continue
                if op in ('.dw', '.word'):
                    for a in split_operands(arg):
                        v = ev(a)
                        out += bytes((v & 0xFF, (v >> 8) & 0xFF))
                        pc += 2
                    continue
                if op in IMPLIED:
                    out.append(IMPLIED[op])
                    pc += 1
                    continue
                ops = split_operands(arg)
                if op in BRANCH:
                    t = ev(ops[0])
                    d = t - (pc + 2)
                    if rnd == 1 and not -128 <= d <= 127:
                        raise AsmError('branch out of range (%d)' % d)
                    out += bytes((BRANCH[op], d & 0xFF))
                    pc += 2
                    continue
                if op in ('set1', 'clr1', 'bbs', 'bbc'):
                    dp, bit = ops[0].rsplit('.', 1)
                    dpv, b = ev(dp) & 0xFF, int(bit)
                    code = {'set1': 0x02, 'clr1': 0x12, 'bbs': 0x03, 'bbc': 0x13}[op] | (b << 5)
                    if op in ('set1', 'clr1'):
                        out += bytes((code, dpv))
                        pc += 2
                    else:
                        t = ev(ops[1])
                        d = t - (pc + 3)
                        if rnd == 1 and not -128 <= d <= 127:
                            raise AsmError('branch out of range (%d)' % d)
                        out += bytes((code, dpv, d & 0xFF))
                        pc += 3
                    continue
                pats, vals = [], []
                for o in ops:
                    lo = o.lower().replace(' ', '')
                    if lo in REGS:
                        pats.append(lo)
                    elif lo.startswith('#'):
                        pats.append('#')
                        vals.append(ev(o.strip()[1:]))
                    elif lo.startswith('[') and lo.endswith(']+y'):
                        pats.append('[dp]+y')
                        vals.append(ev(o.strip()[1:-3]))
                    elif lo.startswith('[') and lo.endswith('+x]'):
                        inner = o.strip()[1:-3]
                        if inner.strip().startswith('!'):
                            pats.append('[abs+x]')
                            vals.append(ev(inner.strip()[1:]))
                        else:
                            v = ev(inner, need=False)
                            pats.append('[dp+x]' if op != 'jmp' else '[abs+x]')
                            vals.append(v if v is not None else 0)
                    else:
                        idx = ''
                        if lo.endswith('+x') or lo.endswith('+y'):
                            idx, o = lo[-2:], o.strip()[:-2]
                        force = o.strip().startswith('!')
                        e = o.strip()[1:] if force else o
                        v = ev(e, need=False)
                        key = (no, len(pats))
                        if rnd == 0:     # the size is chosen once: dp when known now and small
                            dpkind[key] = not (op in ('jmp', 'call') or force or v is None or v > 0xFF)
                        pats.append(('dp' if dpkind[key] else 'abs') + idx)
                        vals.append(v if v is not None else 0)
                if op in ('cbne', 'dbnz'):
                    pats[-1] = 'rel'
                pat = ','.join(pats)
                key = (op, pat)
                if key not in OPS:
                    raise AsmError('no %s %s' % (op, pat))
                code = OPS[key]
                enc = bytearray((code,))
                if pat in ('dp,dp',):
                    enc += bytes((vals[1] & 0xFF, vals[0] & 0xFF))     # source, destination
                elif pat.startswith('dp') and pat.endswith(',#'):
                    enc += bytes((vals[1] & 0xFF, vals[0] & 0xFF))     # immediate, then dp
                elif pat.endswith('rel'):
                    if pat == 'y,rel':
                        d = vals[-1] - (pc + 2)
                    else:
                        d = vals[-1] - (pc + 3)
                        enc.append(vals[0] & 0xFF)
                    if rnd == 1 and not -128 <= d <= 127:
                        raise AsmError('branch out of range (%d)' % d)
                    enc.append(d & 0xFF)
                else:
                    for p, v in zip([q for q in pats if q not in REGS], vals):
                        if p.startswith('abs') or p == '[abs+x]':
                            enc += bytes((v & 0xFF, (v >> 8) & 0xFF))
                        else:
                            enc.append(v & 0xFF)
                out += enc
                pc += len(enc)
            except AsmError as e:
                raise AsmError('line %d: %s: %s' % (no, raw.strip(), e))
            except Exception as e:
                raise AsmError('line %d: %s: %r' % (no, raw.strip(), e))
    return bytes(out), {k: v for k, v in syms.items() if not k.startswith('_L_')}


dpkind = {}


if __name__ == '__main__':
    test = '''
v = $20
start:  mov a,#$12
        mov $F2,#$6C
        mov a,v+x
        mov v+x,a
        mov a,[v]+y
        mov !table+x,a
        mov a,!table+y
        movw ya,v
        cmp a,#3
        bne start
        call sub
        jmp [!table+x]
        set1 v.3
        bbc v.7,start
        cbne v,start
        dbnz y,start
        mov v,v+1
        and a,#$0F
        or v,#$80
        mul ya
        xcn a
sub:    ret
table:  .dw start, sub
'''
    b, s = assemble(test, 0x200)
    print(b.hex(' '))
    print(s)
